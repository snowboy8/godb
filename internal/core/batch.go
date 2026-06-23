package core

import (
	"sort"

	"godb/internal/query"
)

type Batch struct {
	ops []batchOperation
}

type BatchStepResult struct {
	Index    int
	Kind     string
	Table    string
	IDs      []DocID
	Affected int
	Inserted bool
}

type BatchResult struct {
	Steps         []BatchStepResult
	ChangedTables []string
	Affected      int
}

type batchOperation struct {
	kind  batchKind
	table string
	doc   Document
	docs  []Document
	set   Set
	patch Patch
	query query.Query
	id    DocID
}

type batchKind string

const (
	batchInsert     batchKind = "insert"
	batchInsertMany batchKind = "insert_many"
	batchUpdate     batchKind = "update"
	batchUpdateByID batchKind = "update_by_id"
	batchPatch      batchKind = "patch"
	batchPatchByID  batchKind = "patch_by_id"
	batchUpsert     batchKind = "upsert"
	batchRemove     batchKind = "remove"
	batchRemoveByID batchKind = "remove_by_id"
	batchTruncate   batchKind = "truncate"
)

func NewBatch() *Batch {
	return &Batch{}
}

func (b *Batch) Len() int {
	if b == nil {
		return 0
	}
	return len(b.ops)
}

func (b *Batch) Insert(doc Document) *Batch {
	return b.InsertInto(DefaultTableName, doc)
}

func (b *Batch) InsertInto(table string, doc Document) *Batch {
	return b.append(batchOperation{kind: batchInsert, table: table, doc: doc})
}

func (b *Batch) InsertMany(docs []Document) *Batch {
	return b.InsertManyInto(DefaultTableName, docs)
}

func (b *Batch) InsertManyInto(table string, docs []Document) *Batch {
	return b.append(batchOperation{kind: batchInsertMany, table: table, docs: docs})
}

func (b *Batch) Update(set Set, q query.Query) *Batch {
	return b.UpdateIn(DefaultTableName, set, q)
}

func (b *Batch) UpdateIn(table string, set Set, q query.Query) *Batch {
	return b.append(batchOperation{kind: batchUpdate, table: table, set: set, query: q})
}

func (b *Batch) UpdateByID(id DocID, set Set) *Batch {
	return b.UpdateByIDIn(DefaultTableName, id, set)
}

func (b *Batch) UpdateByIDIn(table string, id DocID, set Set) *Batch {
	return b.append(batchOperation{kind: batchUpdateByID, table: table, id: id, set: set})
}

func (b *Batch) Patch(patch Patch, q query.Query) *Batch {
	return b.PatchIn(DefaultTableName, patch, q)
}

func (b *Batch) PatchIn(table string, patch Patch, q query.Query) *Batch {
	return b.append(batchOperation{kind: batchPatch, table: table, patch: append(Patch(nil), patch...), query: q})
}

func (b *Batch) PatchByID(id DocID, patch Patch) *Batch {
	return b.PatchByIDIn(DefaultTableName, id, patch)
}

func (b *Batch) PatchByIDIn(table string, id DocID, patch Patch) *Batch {
	return b.append(batchOperation{kind: batchPatchByID, table: table, id: id, patch: append(Patch(nil), patch...)})
}

func (b *Batch) Upsert(doc Document, q query.Query) *Batch {
	return b.UpsertIn(DefaultTableName, doc, q)
}

func (b *Batch) UpsertIn(table string, doc Document, q query.Query) *Batch {
	return b.append(batchOperation{kind: batchUpsert, table: table, doc: doc, query: q})
}

func (b *Batch) Remove(q query.Query) *Batch {
	return b.RemoveFrom(DefaultTableName, q)
}

func (b *Batch) RemoveFrom(table string, q query.Query) *Batch {
	return b.append(batchOperation{kind: batchRemove, table: table, query: q})
}

func (b *Batch) RemoveByID(id DocID) *Batch {
	return b.RemoveByIDFrom(DefaultTableName, id)
}

func (b *Batch) RemoveByIDFrom(table string, id DocID) *Batch {
	return b.append(batchOperation{kind: batchRemoveByID, table: table, id: id})
}

func (b *Batch) Truncate() *Batch {
	return b.TruncateTable(DefaultTableName)
}

func (b *Batch) TruncateTable(table string) *Batch {
	return b.append(batchOperation{kind: batchTruncate, table: table})
}

func (b *Batch) append(op batchOperation) *Batch {
	if b == nil {
		b = &Batch{}
	}
	b.ops = append(b.ops, op)
	return b
}

func (b *Batch) normalize() ([]batchOperation, error) {
	if b == nil || len(b.ops) == 0 {
		return nil, nil
	}

	normalized := make([]batchOperation, 0, len(b.ops))
	for _, op := range b.ops {
		if err := validateTableName(op.table); err != nil {
			return nil, err
		}

		next := batchOperation{
			kind:  op.kind,
			table: op.table,
			query: op.query,
			id:    op.id,
		}

		switch op.kind {
		case batchInsert, batchUpsert:
			if err := validateDocument(op.doc); err != nil {
				return nil, err
			}
			next.doc = cloneDocument(op.doc)
		case batchInsertMany:
			next.docs = make([]Document, len(op.docs))
			for index, doc := range op.docs {
				if err := validateDocument(doc); err != nil {
					return nil, err
				}
				next.docs[index] = cloneDocument(doc)
			}
		case batchUpdate, batchUpdateByID:
			next.set = cloneSet(op.set)
		case batchPatch, batchPatchByID:
			next.patch = append(Patch(nil), op.patch...)
		}

		if op.kind == batchUpdate || op.kind == batchUpsert || op.kind == batchRemove || op.kind == batchPatch {
			if op.query.Err() != nil {
				return nil, badQueryError(op.query.Err())
			}
		}
		if op.kind == batchPatch || op.kind == batchPatchByID {
			if _, err := compilePatch(op.patch); err != nil {
				return nil, err
			}
		}

		normalized = append(normalized, next)
	}

	return normalized, nil
}

func (db *DB) ApplyBatch(batch *Batch) (BatchResult, error) {
	ops, err := batch.normalize()
	if err != nil {
		return BatchResult{}, err
	}
	if len(ops) == 0 {
		return BatchResult{}, nil
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return BatchResult{}, ErrClosed
	}

	working := cloneTables(db.tables)
	result := BatchResult{
		Steps: make([]BatchStepResult, 0, len(ops)),
	}
	changed := false
	changedTables := make(map[string]struct{})

	for index, op := range ops {
		step, mutated, err := db.applyBatchOperationLocked(working, index, op)
		if err != nil {
			return BatchResult{}, err
		}
		result.Steps = append(result.Steps, step)
		result.Affected += step.Affected
		if mutated {
			changed = true
			changedTables[op.table] = struct{}{}
		}
	}

	if changed {
		db.tables = working
		db.cache.Clear()
		db.dirty = true
	}
	result.ChangedTables = sortedTableNames(changedTables)
	return result, nil
}

func (db *DB) applyBatchOperationLocked(tables map[string]*tableData, index int, op batchOperation) (BatchStepResult, bool, error) {
	table := ensureWorkingTable(tables, op.table)
	step := BatchStepResult{
		Index: index,
		Kind:  string(op.kind),
		Table: op.table,
	}

	switch op.kind {
	case batchInsert:
		prepared, _, err := db.prepareDocumentLocked(op.table, op.doc, nil, false)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		id := table.NextID
		table.NextID++
		table.Records[id] = prepared
		step.IDs = []DocID{id}
		step.Affected = 1
		step.Inserted = true
		return step, true, nil

	case batchInsertMany:
		ids := make([]DocID, len(op.docs))
		for index, doc := range op.docs {
			prepared, _, err := db.prepareDocumentLocked(op.table, doc, nil, false)
			if err != nil {
				return BatchStepResult{}, false, err
			}
			id := table.NextID
			table.NextID++
			table.Records[id] = prepared
			ids[index] = id
		}
		step.IDs = ids
		step.Affected = len(ids)
		step.Inserted = len(ids) > 0
		return step, len(ids) > 0, nil

	case batchUpdate:
		mutated := false
		for _, id := range sortedIDs(table.Records) {
			doc := table.Records[id]
			if !op.query.Match(map[string]any(doc)) {
				continue
			}
			next, _, err := db.prepareUpdatedDocumentLocked(op.table, doc, op.set)
			if err != nil {
				return BatchStepResult{}, false, err
			}
			step.IDs = append(step.IDs, id)
			if !documentsEqual(doc, next) {
				table.Records[id] = next
				mutated = true
			}
		}
		step.Affected = len(step.IDs)
		return step, mutated, nil

	case batchUpdateByID:
		doc, ok := table.Records[op.id]
		if !ok {
			return BatchStepResult{}, false, ErrNotFound
		}
		next, _, err := db.prepareUpdatedDocumentLocked(op.table, doc, op.set)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		step.IDs = []DocID{op.id}
		step.Affected = 1
		if documentsEqual(doc, next) {
			return step, false, nil
		}
		table.Records[op.id] = next
		return step, true, nil

	case batchPatch:
		compiled, err := compilePatch(op.patch)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		mutated := false
		for _, id := range sortedIDs(table.Records) {
			doc := table.Records[id]
			if !op.query.Match(map[string]any(doc)) {
				continue
			}
			next, changed, err := applyCompiledPatch(doc, compiled)
			if err != nil {
				return BatchStepResult{}, false, err
			}
			step.IDs = append(step.IDs, id)
			if !changed {
				continue
			}
			next, _, err = db.prepareDocumentLocked(op.table, next, doc, true)
			if err != nil {
				return BatchStepResult{}, false, err
			}
			table.Records[id] = next
			mutated = true
		}
		step.Affected = len(step.IDs)
		return step, mutated, nil

	case batchPatchByID:
		compiled, err := compilePatch(op.patch)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		doc, ok := table.Records[op.id]
		if !ok {
			return BatchStepResult{}, false, ErrNotFound
		}
		next, changed, err := applyCompiledPatch(doc, compiled)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		step.IDs = []DocID{op.id}
		step.Affected = 1
		if !changed {
			return step, false, nil
		}
		next, _, err = db.prepareDocumentLocked(op.table, next, doc, true)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		table.Records[op.id] = next
		return step, true, nil

	case batchUpsert:
		for _, id := range sortedIDs(table.Records) {
			if op.query.Match(map[string]any(table.Records[id])) {
				prepared, _, err := db.prepareDocumentLocked(op.table, op.doc, table.Records[id], true)
				if err != nil {
					return BatchStepResult{}, false, err
				}
				table.Records[id] = prepared
				step.IDs = []DocID{id}
				step.Affected = 1
				return step, true, nil
			}
		}
		prepared, _, err := db.prepareDocumentLocked(op.table, op.doc, nil, false)
		if err != nil {
			return BatchStepResult{}, false, err
		}
		id := table.NextID
		table.NextID++
		table.Records[id] = prepared
		step.IDs = []DocID{id}
		step.Affected = 1
		step.Inserted = true
		return step, true, nil

	case batchRemove:
		for _, id := range sortedIDs(table.Records) {
			if op.query.Match(map[string]any(table.Records[id])) {
				delete(table.Records, id)
				step.IDs = append(step.IDs, id)
			}
		}
		step.Affected = len(step.IDs)
		return step, len(step.IDs) > 0, nil

	case batchRemoveByID:
		if _, ok := table.Records[op.id]; !ok {
			return BatchStepResult{}, false, ErrNotFound
		}
		delete(table.Records, op.id)
		step.IDs = []DocID{op.id}
		step.Affected = 1
		return step, true, nil

	case batchTruncate:
		count := len(table.Records)
		step.Affected = count
		if count == 0 {
			return step, false, nil
		}
		table.Records = make(map[DocID]Document)
		return step, true, nil

	default:
		return BatchStepResult{}, false, ErrBadQuery
	}
}

func ensureWorkingTable(tables map[string]*tableData, name string) *tableData {
	table, ok := tables[name]
	if ok {
		return table
	}
	table = newTableData()
	tables[name] = table
	return table
}

func sortedTableNames(names map[string]struct{}) []string {
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
