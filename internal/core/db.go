package core

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"godb/internal/query"
	"godb/internal/storage"
)

type Storage = storage.Storage

type DB struct {
	mu           sync.RWMutex
	storage      storage.Storage
	tables       map[string]*tableData
	schemas      map[string]*compiledSchema
	schemaDefs   map[string]Schema
	defaultTable string
	cache        *queryCache
	enforceSchema bool
	dirty        bool
	closed       bool
}

type Table struct {
	db   *DB
	name string
	err  error
}

type tableData struct {
	NextID  DocID
	Records map[DocID]Document
}

func Open(store storage.Storage, options ...Option) (*DB, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: nil storage", ErrStorage)
	}

	cfg := applyOptions(options)
	if err := validateTableName(cfg.defaultTable); err != nil {
		return nil, err
	}

	snapshot, err := store.Load()
	if err != nil {
		return nil, wrapStorage(err)
	}

	tables, err := loadTables(snapshot)
	if err != nil {
		return nil, wrapStorage(err)
	}

	return &DB{
		storage:        store,
		tables:         tables,
		schemas:        make(map[string]*compiledSchema),
		schemaDefs:     make(map[string]Schema),
		defaultTable:   cfg.defaultTable,
		cache:          newQueryCache(cfg.queryCache),
		enforceSchema: cfg.schemaEnforcement,
	}, nil
}

func (db *DB) Table(name string) *Table {
	if err := validateTableName(name); err != nil {
		return &Table{db: db, name: name, err: err}
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return &Table{db: db, name: name, err: ErrClosed}
	}

	db.ensureTableLocked(name)
	return &Table{db: db, name: name}
}

func (db *DB) Tables() []string {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil
	}

	names := make([]string, 0, len(db.tables))
	for name := range db.tables {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (db *DB) DropTable(name string) error {
	if err := validateTableName(name); err != nil {
		return err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	if _, ok := db.tables[name]; !ok {
		return nil
	}

	delete(db.tables, name)
	delete(db.schemas, name)
	delete(db.schemaDefs, name)
	db.cache.Clear()
	db.dirty = true
	return nil
}

func (db *DB) Flush() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}
	if !db.dirty {
		return nil
	}

	if err := db.storage.Save(db.snapshotLocked()); err != nil {
		return wrapStorage(err)
	}

	db.cache.Clear()
	db.dirty = false
	return nil
}

func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return nil
	}

	if db.dirty {
		if err := db.storage.Save(db.snapshotLocked()); err != nil {
			return wrapStorage(err)
		}
		db.dirty = false
	}

	db.closed = true
	if err := db.storage.Close(); err != nil {
		return wrapStorage(err)
	}
	return nil
}

func (db *DB) Insert(doc Document) (DocID, error) {
	return db.defaultTableHandle().Insert(doc)
}

func (db *DB) InsertMany(docs []Document) ([]DocID, error) {
	return db.defaultTableHandle().InsertMany(docs)
}

func (db *DB) All() []Record {
	return db.defaultTableHandle().All()
}

func (db *DB) Get(q query.Query) (Record, bool) {
	return db.defaultTableHandle().Get(q)
}

func (db *DB) GetByID(id DocID) (Record, bool) {
	return db.defaultTableHandle().GetByID(id)
}

func (db *DB) Search(q query.Query) []Record {
	return db.defaultTableHandle().Search(q)
}

func (db *DB) Count(q query.Query) int {
	return db.defaultTableHandle().Count(q)
}

func (db *DB) Contains(q query.Query) bool {
	return db.defaultTableHandle().Contains(q)
}

func (db *DB) Update(set Set, q query.Query) ([]DocID, error) {
	return db.defaultTableHandle().Update(set, q)
}

func (db *DB) UpdateByID(id DocID, set Set) error {
	return db.defaultTableHandle().UpdateByID(id, set)
}

func (db *DB) Patch(patch Patch, q query.Query) ([]DocID, error) {
	return db.defaultTableHandle().Patch(patch, q)
}

func (db *DB) PatchByID(id DocID, patch Patch) error {
	return db.defaultTableHandle().PatchByID(id, patch)
}

func (db *DB) Upsert(doc Document, q query.Query) (DocID, bool, error) {
	return db.defaultTableHandle().Upsert(doc, q)
}

func (db *DB) Remove(q query.Query) ([]DocID, error) {
	return db.defaultTableHandle().Remove(q)
}

func (db *DB) RemoveByID(id DocID) error {
	return db.defaultTableHandle().RemoveByID(id)
}

func (db *DB) Truncate() error {
	return db.defaultTableHandle().Truncate()
}

func (db *DB) defaultTableHandle() *Table {
	return db.Table(db.defaultTable)
}

func (db *DB) snapshotLocked() *storage.Snapshot {
	snapshot := &storage.Snapshot{
		Tables: make(map[string]storage.TableSnapshot, len(db.tables)),
	}

	for name, table := range db.tables {
		records := make(map[string]map[string]any, len(table.Records))
		for id, doc := range table.Records {
			records[strconv.FormatInt(int64(id), 10)] = map[string]any(cloneDocument(doc))
		}

		snapshot.Tables[name] = storage.TableSnapshot{
			NextID:  int64(table.NextID),
			Records: records,
		}
	}

	return snapshot
}

func loadTables(snapshot *storage.Snapshot) (map[string]*tableData, error) {
	out := make(map[string]*tableData)
	if snapshot == nil {
		return out, nil
	}

	for name, table := range snapshot.Tables {
		if err := validateTableName(name); err != nil {
			return nil, err
		}

		data := newTableData()
		var maxID DocID
		for rawID, rawDoc := range table.Records {
			parsed, err := strconv.ParseInt(rawID, 10, 64)
			if err != nil || parsed <= 0 {
				return nil, fmt.Errorf("invalid document id %q", rawID)
			}

			id := DocID(parsed)
			if _, exists := data.Records[id]; exists {
				return nil, ErrDuplicateID
			}

			data.Records[id] = cloneDocument(Document(rawDoc))
			if id > maxID {
				maxID = id
			}
		}

		nextID := DocID(table.NextID)
		if nextID <= 0 {
			nextID = 1
		}
		if nextID <= maxID {
			nextID = maxID + 1
		}
		data.NextID = nextID
		out[name] = data
	}

	return out, nil
}

func newTableData() *tableData {
	return &tableData{
		NextID:  1,
		Records: make(map[DocID]Document),
	}
}

func (db *DB) ensureTableLocked(name string) *tableData {
	if table, ok := db.tables[name]; ok {
		return table
	}

	table := newTableData()
	db.tables[name] = table
	return table
}

func (db *DB) tableForReadLocked(name string) *tableData {
	table, ok := db.tables[name]
	if ok {
		return table
	}
	return nil
}

func (db *DB) tableForWriteLocked(name string) (*tableData, error) {
	if db.closed {
		return nil, ErrClosed
	}
	return db.ensureTableLocked(name), nil
}

func validateTableName(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return ErrInvalidTable
	}
	return nil
}

func wrapStorage(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrStorage, err)
}
