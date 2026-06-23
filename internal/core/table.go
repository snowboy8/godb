package core

import (
	"fmt"
	"reflect"
	"sort"

	"godb/internal/query"
)

func (t *Table) Insert(doc Document) (DocID, error) {
	if t.err != nil {
		return 0, t.err
	}
	if err := validateDocument(doc); err != nil {
		return 0, err
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return 0, err
	}

	prepared, _, err := t.db.prepareDocumentLocked(t.name, doc, nil, false)
	if err != nil {
		return 0, err
	}

	id := table.NextID
	table.NextID++
	table.Records[id] = prepared
	t.db.cache.Clear()
	t.db.dirty = true
	return id, nil
}

func (t *Table) InsertMany(docs []Document) ([]DocID, error) {
	if t.err != nil {
		return nil, t.err
	}
	cloned := make([]Document, len(docs))
	for index, doc := range docs {
		if err := validateDocument(doc); err != nil {
			return nil, err
		}
		cloned[index] = cloneDocument(doc)
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return nil, err
	}

	ids := make([]DocID, len(cloned))
	prepared := make([]Document, len(cloned))
	for index, doc := range cloned {
		next, _, err := t.db.prepareDocumentLocked(t.name, doc, nil, false)
		if err != nil {
			return nil, err
		}
		prepared[index] = next
	}

	for index, doc := range prepared {
		id := table.NextID
		table.NextID++
		table.Records[id] = doc
		ids[index] = id
	}
	if len(ids) > 0 {
		t.db.cache.Clear()
		t.db.dirty = true
	}
	return ids, nil
}

func (t *Table) All() []Record {
	if t.err != nil {
		return nil
	}
	if !t.ensureReadableTable() {
		return nil
	}

	t.db.mu.RLock()
	defer t.db.mu.RUnlock()

	table := t.db.tableForReadLocked(t.name)
	if table == nil {
		return nil
	}
	return recordsFromTable(table, query.Query{})
}

func (t *Table) Get(q query.Query) (Record, bool) {
	if t.err != nil || q.Err() != nil {
		return Record{}, false
	}
	if !t.ensureReadableTable() {
		return Record{}, false
	}

	t.db.mu.RLock()
	defer t.db.mu.RUnlock()

	table := t.db.tableForReadLocked(t.name)
	if table == nil {
		return Record{}, false
	}

	for _, id := range sortedIDs(table.Records) {
		doc := table.Records[id]
		if q.Match(map[string]any(doc)) {
			return makeRecord(id, doc), true
		}
	}

	return Record{}, false
}

func (t *Table) GetByID(id DocID) (Record, bool) {
	if t.err != nil {
		return Record{}, false
	}
	if !t.ensureReadableTable() {
		return Record{}, false
	}

	t.db.mu.RLock()
	defer t.db.mu.RUnlock()

	table := t.db.tableForReadLocked(t.name)
	if table == nil {
		return Record{}, false
	}

	doc, ok := table.Records[id]
	if !ok {
		return Record{}, false
	}
	return makeRecord(id, doc), true
}

func (t *Table) Search(q query.Query) []Record {
	if t.err != nil || q.Err() != nil {
		return nil
	}
	if !t.ensureReadableTable() {
		return nil
	}

	t.db.mu.RLock()
	defer t.db.mu.RUnlock()

	table := t.db.tableForReadLocked(t.name)
	if table == nil {
		return nil
	}

	return recordsFromTable(table, q)
}

func (t *Table) Count(q query.Query) int {
	return len(t.Search(q))
}

func (t *Table) Contains(q query.Query) bool {
	_, ok := t.Get(q)
	return ok
}

func (t *Table) Update(set Set, q query.Query) ([]DocID, error) {
	if t.err != nil {
		return nil, t.err
	}
	if q.Err() != nil {
		return nil, badQueryError(q.Err())
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return nil, err
	}

	ids := make([]DocID, 0)
	changed := false
	for _, id := range sortedIDs(table.Records) {
		doc := table.Records[id]
		if !q.Match(map[string]any(doc)) {
			continue
		}
		next, _, err := t.db.prepareUpdatedDocumentLocked(t.name, doc, set)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		if !documentsEqual(doc, next) {
			table.Records[id] = next
			changed = true
		}
	}

	if changed {
		t.db.cache.Clear()
		t.db.dirty = true
	}
	return ids, nil
}

func (t *Table) Patch(patch Patch, q query.Query) ([]DocID, error) {
	if t.err != nil {
		return nil, t.err
	}
	if q.Err() != nil {
		return nil, badQueryError(q.Err())
	}

	compiled, err := compilePatch(patch)
	if err != nil {
		return nil, err
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return nil, err
	}

	ids := make([]DocID, 0)
	changed := false
	for _, id := range sortedIDs(table.Records) {
		doc := table.Records[id]
		if !q.Match(map[string]any(doc)) {
			continue
		}
		next, mutated, err := applyCompiledPatch(doc, compiled)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		if !mutated {
			continue
		}
		next, _, err = t.db.prepareDocumentLocked(t.name, next, doc, true)
		if err != nil {
			return nil, err
		}
		table.Records[id] = next
		changed = true
	}

	if changed {
		t.db.cache.Clear()
		t.db.dirty = true
	}
	return ids, nil
}

func (t *Table) UpdateByID(id DocID, set Set) error {
	if t.err != nil {
		return t.err
	}
	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return err
	}

	doc, ok := table.Records[id]
	if !ok {
		return ErrNotFound
	}

	next, _, err := t.db.prepareUpdatedDocumentLocked(t.name, doc, set)
	if err != nil {
		return err
	}

	if !documentsEqual(doc, next) {
		table.Records[id] = next
		t.db.cache.Clear()
		t.db.dirty = true
	}
	return nil
}

func (t *Table) PatchByID(id DocID, patch Patch) error {
	if t.err != nil {
		return t.err
	}

	compiled, err := compilePatch(patch)
	if err != nil {
		return err
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return err
	}

	doc, ok := table.Records[id]
	if !ok {
		return ErrNotFound
	}

	next, mutated, err := applyCompiledPatch(doc, compiled)
	if err != nil {
		return err
	}
	if !mutated {
		return nil
	}

	next, _, err = t.db.prepareDocumentLocked(t.name, next, doc, true)
	if err != nil {
		return err
	}

	table.Records[id] = next
	t.db.cache.Clear()
	t.db.dirty = true
	return nil
}

func (t *Table) Upsert(doc Document, q query.Query) (DocID, bool, error) {
	if t.err != nil {
		return 0, false, t.err
	}
	if err := validateDocument(doc); err != nil {
		return 0, false, err
	}
	if q.Err() != nil {
		return 0, false, badQueryError(q.Err())
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return 0, false, err
	}

	for _, id := range sortedIDs(table.Records) {
		if q.Match(map[string]any(table.Records[id])) {
			prepared, _, err := t.db.prepareDocumentLocked(t.name, doc, table.Records[id], true)
			if err != nil {
				return 0, false, err
			}
			table.Records[id] = prepared
			t.db.cache.Clear()
			t.db.dirty = true
			return id, false, nil
		}
	}

	prepared, _, err := t.db.prepareDocumentLocked(t.name, doc, nil, false)
	if err != nil {
		return 0, false, err
	}

	id := table.NextID
	table.NextID++
	table.Records[id] = prepared
	t.db.cache.Clear()
	t.db.dirty = true
	return id, true, nil
}

func (t *Table) Remove(q query.Query) ([]DocID, error) {
	if t.err != nil {
		return nil, t.err
	}
	if q.Err() != nil {
		return nil, badQueryError(q.Err())
	}

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return nil, err
	}

	ids := make([]DocID, 0)
	for _, id := range sortedIDs(table.Records) {
		if q.Match(map[string]any(table.Records[id])) {
			delete(table.Records, id)
			ids = append(ids, id)
		}
	}

	if len(ids) > 0 {
		t.db.cache.Clear()
		t.db.dirty = true
	}
	return ids, nil
}

func (t *Table) RemoveByID(id DocID) error {
	if t.err != nil {
		return t.err
	}
	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return err
	}

	if _, ok := table.Records[id]; !ok {
		return ErrNotFound
	}

	delete(table.Records, id)
	t.db.cache.Clear()
	t.db.dirty = true
	return nil
}

func (t *Table) Truncate() error {
	if t.err != nil {
		return t.err
	}
	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	table, err := t.db.tableForWriteLocked(t.name)
	if err != nil {
		return err
	}

	if len(table.Records) == 0 {
		return nil
	}

	table.Records = make(map[DocID]Document)
	t.db.cache.Clear()
	t.db.dirty = true
	return nil
}

func validateDocument(doc Document) error {
	if doc == nil {
		return ErrBadDocument
	}
	return nil
}

func (t *Table) Err() error {
	return t.err
}

func (t *Table) ensureReadableTable() bool {
	t.db.mu.RLock()
	if t.db.closed {
		t.db.mu.RUnlock()
		return false
	}
	if _, ok := t.db.tables[t.name]; ok {
		t.db.mu.RUnlock()
		return true
	}
	t.db.mu.RUnlock()

	t.db.mu.Lock()
	defer t.db.mu.Unlock()

	if t.db.closed {
		return false
	}
	t.db.ensureTableLocked(t.name)
	return true
}

func recordsFromTable(table *tableData, q query.Query) []Record {
	ids := sortedIDs(table.Records)
	out := make([]Record, 0, len(ids))
	for _, id := range ids {
		doc := table.Records[id]
		if q.Match(map[string]any(doc)) {
			out = append(out, makeRecord(id, doc))
		}
	}
	return out
}

func sortedIDs(records map[DocID]Document) []DocID {
	ids := make([]DocID, 0, len(records))
	for id := range records {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(left, right int) bool {
		return ids[left] < ids[right]
	})
	return ids
}

func makeRecord(id DocID, doc Document) Record {
	return Record{
		ID:  id,
		Doc: cloneDocument(doc),
	}
}

func applySet(doc Document, set Set) bool {
	if len(set) == 0 {
		return false
	}

	changed := false
	for key, value := range set {
		if _, ok := value.(deleteFieldMarker); ok {
			if _, exists := doc[key]; exists {
				delete(doc, key)
				changed = true
			}
			continue
		}

		cloned := cloneValue(value)
		if current, exists := doc[key]; exists && deepEqual(current, cloned) {
			continue
		}
		doc[key] = cloned
		changed = true
	}
	return changed
}

func deepEqual(left, right any) bool {
	return reflect.DeepEqual(left, right)
}

func documentsEqual(left, right Document) bool {
	return deepEqual(left, right)
}

func badQueryError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrBadQuery, err)
}
