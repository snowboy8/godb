package core

import (
	"fmt"
	"sort"

	"godb/internal/query"
)

func (t *Table) SearchWithOptions(q query.Query, opts SearchOptions) []Record {
	records, _ := t.SearchWithStats(q, opts)
	return records
}

func (t *Table) SearchWithStats(q query.Query, opts SearchOptions) ([]Record, QueryStats) {
	if t.err != nil || q.Err() != nil {
		return nil, QueryStats{}
	}
	if err := opts.validate(); err != nil {
		return nil, QueryStats{}
	}
	if !t.ensureReadableTable() {
		return nil, QueryStats{}
	}

	normalized := opts.normalize()
	key := t.queryCacheKey(q, normalized)
	if normalized.UseCache {
		if records, stats, ok := t.db.cache.Get(key); ok {
			stats.FromCache = true
			return records, stats
		}
	}

	t.db.mu.RLock()
	table := t.db.tableForReadLocked(t.name)
	if table == nil {
		t.db.mu.RUnlock()
		return nil, QueryStats{}
	}
	records, stats := executeQuery(table, q, normalized)
	t.db.mu.RUnlock()

	if normalized.UseCache {
		t.db.cache.Put(key, records, stats)
	}
	return records, stats
}

func (t *Table) First(q query.Query, opts SearchOptions) (Record, bool) {
	records := t.SearchWithOptions(q, withSingleResult(opts))
	if len(records) == 0 {
		return Record{}, false
	}
	return records[0], true
}

func (db *DB) SearchWithOptions(q query.Query, opts SearchOptions) []Record {
	return db.defaultTableHandle().SearchWithOptions(q, opts)
}

func (db *DB) SearchWithStats(q query.Query, opts SearchOptions) ([]Record, QueryStats) {
	return db.defaultTableHandle().SearchWithStats(q, opts)
}

func (db *DB) First(q query.Query, opts SearchOptions) (Record, bool) {
	return db.defaultTableHandle().First(q, opts)
}

func (db *DB) EnableQueryCache(enabled bool) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return ErrClosed
	}
	db.cache.SetEnabled(enabled)
	return nil
}

func (db *DB) ClearQueryCache() {
	db.cache.Clear()
}

func executeQuery(table *tableData, q query.Query, opts SearchOptions) ([]Record, QueryStats) {
	ids := sortedIDs(table.Records)
	records := make([]Record, 0, len(ids))
	stats := QueryStats{
		Query:   q.String(),
		Options: opts.Signature(),
	}

	for _, id := range ids {
		stats.Scanned++
		doc := table.Records[id]
		if q.Match(map[string]any(doc)) {
			stats.Matched++
			records = append(records, makeRecord(id, doc))
		}
	}

	if len(opts.OrderBy) > 0 {
		sortRecords(records, opts.OrderBy)
	}

	records = applyWindow(records, opts.Offset, opts.Limit)
	stats.Returned = len(records)

	if opts.SkipCopy {
		return records, stats
	}
	return cloneRecords(records), stats
}

func sortRecords(records []Record, order []SortField) {
	type compiledField struct {
		path query.Path
		desc bool
	}

	compiled := make([]compiledField, 0, len(order))
	for _, field := range order {
		path, err := query.CompilePath(field.Path)
		if err != nil {
			continue
		}
		compiled = append(compiled, compiledField{path: path, desc: field.Desc})
	}
	if len(compiled) == 0 {
		return
	}

	sort.SliceStable(records, func(i, j int) bool {
		left := records[i].Doc
		right := records[j].Doc
		for _, field := range compiled {
			lv, lok := field.path.Lookup(map[string]any(left))
			rv, rok := field.path.Lookup(map[string]any(right))
			order := compareSortableValues(lv, lok, rv, rok)
			if order == 0 {
				continue
			}
			if field.desc {
				return order > 0
			}
			return order < 0
		}
		return records[i].ID < records[j].ID
	})
}

func compareSortableValues(left any, leftOK bool, right any, rightOK bool) int {
	switch {
	case !leftOK && !rightOK:
		return 0
	case !leftOK:
		return -1
	case !rightOK:
		return 1
	default:
		return query.CompareForSort(left, right)
	}
}

func applyWindow(records []Record, offset, limit int) []Record {
	if offset >= len(records) {
		return nil
	}
	if offset > 0 {
		records = records[offset:]
	}
	if limit > 0 && limit < len(records) {
		records = records[:limit]
	}
	return records
}

func cloneRecords(records []Record) []Record {
	if records == nil {
		return nil
	}
	out := make([]Record, len(records))
	for index, record := range records {
		out[index] = Record{
			ID:  record.ID,
			Doc: cloneDocument(record.Doc),
		}
	}
	return out
}

func withSingleResult(opts SearchOptions) SearchOptions {
	normalized := opts.normalize()
	if normalized.Limit == 0 || normalized.Limit > 1 {
		normalized.Limit = 1
	}
	return normalized
}

func (t *Table) queryCacheKey(q query.Query, opts SearchOptions) string {
	return fmt.Sprintf("%s|%s|%s", t.name, q.String(), opts.Signature())
}
