package core

import (
	"fmt"
	"sort"

	"godb/internal/storage"
)

type DBStats struct {
	TableCount      int
	RecordCount     int
	DefaultTable    string
	Dirty           bool
	Closed          bool
	CacheEnabled    bool
	SchemaCount     int
	SchemaEnforced  bool
	Tables          []TableStats
}

type TableStats struct {
	Name             string
	RecordCount      int
	NextID           DocID
	HasSchema        bool
	SchemaViolations int
}

type ValidationIssue struct {
	Level   string
	Table   string
	Message string
}

type ValidationReport struct {
	Valid  bool
	Issues []ValidationIssue
}

func (db *DB) RenameTable(oldName, newName string) error {
	if err := validateTableName(oldName); err != nil {
		return err
	}
	if err := validateTableName(newName); err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	table, ok := db.tables[oldName]
	if !ok {
		return ErrNotFound
	}
	if _, exists := db.tables[newName]; exists {
		return ErrDuplicateID
	}

	delete(db.tables, oldName)
	db.tables[newName] = table
	if schema, ok := db.schemas[oldName]; ok {
		delete(db.schemas, oldName)
		db.schemas[newName] = schema
	}
	if schema, ok := db.schemaDefs[oldName]; ok {
		delete(db.schemaDefs, oldName)
		db.schemaDefs[newName] = cloneSchema(schema)
	}
	if db.defaultTable == oldName {
		db.defaultTable = newName
	}
	db.cache.Clear()
	db.dirty = true
	return nil
}

func (db *DB) CopyTable(source, target string, replace bool) error {
	if err := validateTableName(source); err != nil {
		return err
	}
	if err := validateTableName(target); err != nil {
		return err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	original, ok := db.tables[source]
	if !ok {
		return ErrNotFound
	}
	if _, exists := db.tables[target]; exists && !replace {
		return ErrDuplicateID
	}

	cloned := cloneTableData(original)
	if schema := db.schemas[source]; schema != nil {
		report := db.validateTableWithCompiledSchemaDataLocked(target, cloned, schema)
		if !report.Valid {
			return report.Err()
		}
		db.schemas[target] = schema
	} else {
		delete(db.schemas, target)
	}
	if schema, ok := db.schemaDefs[source]; ok {
		db.schemaDefs[target] = cloneSchema(schema)
	} else {
		delete(db.schemaDefs, target)
	}
	db.tables[target] = cloned
	db.cache.Clear()
	db.dirty = true
	return nil
}

func (db *DB) Stats() DBStats {
	db.mu.RLock()
	defer db.mu.RUnlock()

	stats := DBStats{
		TableCount:   len(db.tables),
		DefaultTable: db.defaultTable,
		Dirty:        db.dirty,
		Closed:       db.closed,
		SchemaCount:  len(db.schemas),
		SchemaEnforced: db.enforceSchema,
	}
	if db.cache != nil {
		stats.CacheEnabled = db.cache.Enabled()
	}

	names := make([]string, 0, len(db.tables))
	for name := range db.tables {
		names = append(names, name)
	}
	sort.Strings(names)

	stats.Tables = make([]TableStats, 0, len(names))
	for _, name := range names {
		table := db.tables[name]
		count := len(table.Records)
		stats.RecordCount += count
		tableStats := TableStats{
			Name:        name,
			RecordCount: count,
			NextID:      table.NextID,
			HasSchema:   db.schemas[name] != nil,
		}
		if schema := db.schemas[name]; schema != nil {
			report := db.validateTableWithCompiledSchemaDataLocked(name, table, schema)
			tableStats.SchemaViolations = len(report.Issues)
		}
		stats.Tables = append(stats.Tables, tableStats)
	}
	return stats
}

func (db *DB) Validate() ValidationReport {
	db.mu.RLock()
	defer db.mu.RUnlock()

	report := ValidationReport{Valid: true}

	if err := validateTableName(db.defaultTable); err != nil {
		report.add("error", "", "default table name is invalid")
	}

	for name, table := range db.tables {
		if err := validateTableName(name); err != nil {
			report.add("error", name, "table name is invalid")
		}
		if table.NextID <= 0 {
			report.add("error", name, "next id must be positive")
		}

		var maxID DocID
		for id, doc := range table.Records {
			if id <= 0 {
				report.add("error", name, fmt.Sprintf("record id %d is invalid", id))
			}
			if doc == nil {
				report.add("warning", name, fmt.Sprintf("record %d contains a nil document", id))
			}
			if id > maxID {
				maxID = id
			}
		}

		if table.NextID <= maxID {
			report.add("warning", name, "next id is not ahead of the maximum existing id")
		}
		if schema := db.schemas[name]; schema != nil {
			constraints := db.validateTableWithCompiledSchemaDataLocked(name, table, schema)
			for _, issue := range constraints.Issues {
				report.add("error", name, issueSummary(issue))
			}
		}
	}

	return report
}

func ValidateSnapshot(snapshot *storage.Snapshot) ValidationReport {
	report := ValidationReport{Valid: true}
	if snapshot == nil {
		report.add("warning", "", "snapshot is nil")
		return report
	}
	if snapshot.Tables == nil {
		report.add("warning", "", "snapshot table map is nil")
		return report
	}

	for name, table := range snapshot.Tables {
		if err := validateTableName(name); err != nil {
			report.add("error", name, "snapshot contains an invalid table name")
		}
		if table.NextID <= 0 {
			report.add("warning", name, "snapshot next id is not positive")
		}
		if table.Records == nil {
			report.add("warning", name, "snapshot records map is nil")
		}
	}
	return report
}

func (r *ValidationReport) add(level, table, message string) {
	r.Issues = append(r.Issues, ValidationIssue{
		Level:   level,
		Table:   table,
		Message: message,
	})
	if level == "error" {
		r.Valid = false
	}
}
