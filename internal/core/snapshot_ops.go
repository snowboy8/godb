package core

import (
	"fmt"
	"strconv"

	"godb/internal/storage"
)

func (db *DB) Snapshot() (*storage.Snapshot, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, ErrClosed
	}
	return db.snapshotLocked(), nil
}

func (db *DB) ReplaceSnapshot(snapshot *storage.Snapshot) error {
	tables, err := loadTables(snapshot)
	if err != nil {
		return wrapStorage(err)
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	for name, schema := range db.schemas {
		if table := tables[name]; table != nil {
			report := db.validateTableWithCompiledSchemaDataLocked(name, table, schema)
			if !report.Valid {
				return report.Err()
			}
		}
	}

	db.tables = tables
	db.cache.Clear()
	db.dirty = true
	return nil
}

func (db *DB) ExportTable(name string) (*storage.TableSnapshot, error) {
	if err := validateTableName(name); err != nil {
		return nil, err
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, ErrClosed
	}

	table := db.tableForReadLocked(name)
	if table == nil {
		return &storage.TableSnapshot{
			NextID:  1,
			Records: map[string]map[string]any{},
		}, nil
	}

	exported := exportTableSnapshot(table)
	return &exported, nil
}

func (db *DB) ImportTable(name string, snapshot storage.TableSnapshot, replace bool) error {
	if err := validateTableName(name); err != nil {
		return err
	}

	table, err := importTableSnapshot(snapshot)
	if err != nil {
		return err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	if !replace {
		current := db.ensureTableLocked(name)
		merged, err := mergeTables(current, table)
		if err != nil {
			return err
		}
		table = merged
	}

	if schema := db.schemas[name]; schema != nil {
		report := db.validateTableWithCompiledSchemaDataLocked(name, table, schema)
		if !report.Valid {
			return report.Err()
		}
	}

	db.tables[name] = table
	db.cache.Clear()
	db.dirty = true
	return nil
}

func exportTableSnapshot(table *tableData) storage.TableSnapshot {
	records := make(map[string]map[string]any, len(table.Records))
	for id, doc := range table.Records {
		records[strconv.FormatInt(int64(id), 10)] = map[string]any(cloneDocument(doc))
	}
	return storage.TableSnapshot{
		NextID:  int64(table.NextID),
		Records: records,
	}
}

func importTableSnapshot(snapshot storage.TableSnapshot) (*tableData, error) {
	table := newTableData()
	var maxID DocID
	for rawID, rawDoc := range snapshot.Records {
		parsed, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || parsed <= 0 {
			return nil, fmt.Errorf("invalid document id %q", rawID)
		}

		id := DocID(parsed)
		if _, exists := table.Records[id]; exists {
			return nil, ErrDuplicateID
		}
		table.Records[id] = cloneDocument(Document(rawDoc))
		if id > maxID {
			maxID = id
		}
	}

	table.NextID = DocID(snapshot.NextID)
	if table.NextID <= 0 {
		table.NextID = 1
	}
	if table.NextID <= maxID {
		table.NextID = maxID + 1
	}
	return table, nil
}

func mergeTables(current *tableData, imported *tableData) (*tableData, error) {
	merged := cloneTableData(current)
	for id, doc := range imported.Records {
		if _, exists := merged.Records[id]; exists {
			return nil, ErrDuplicateID
		}
		merged.Records[id] = cloneDocument(doc)
		if id >= merged.NextID {
			merged.NextID = id + 1
		}
	}
	if imported.NextID > merged.NextID {
		merged.NextID = imported.NextID
	}
	return merged, nil
}
