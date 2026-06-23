package core

import (
	"fmt"
	"sort"
)

func (db *DB) SetSchema(table string, schema Schema) error {
	if err := validateTableName(table); err != nil {
		return err
	}

	definition := cloneSchema(schema)
	compiled, err := compileSchema(definition)
	if err != nil {
		return err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	report := db.validateTableWithCompiledSchemaLocked(table, compiled)
	if !report.Valid {
		return report.Err()
	}

	db.schemas[table] = compiled
	db.schemaDefs[table] = definition
	return nil
}

func (db *DB) GetSchema(table string) (Schema, bool) {
	if err := validateTableName(table); err != nil {
		return Schema{}, false
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	schema, ok := db.schemaDefs[table]
	if !ok {
		return Schema{}, false
	}
	return cloneSchema(schema), true
}

func (db *DB) DropSchema(table string) error {
	if err := validateTableName(table); err != nil {
		return err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}

	delete(db.schemas, table)
	delete(db.schemaDefs, table)
	return nil
}

func (db *DB) TablesWithSchema() []string {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil
	}
	return sortedSchemaNames(db.schemas)
}

func (db *DB) EnableSchemaEnforcement(enabled bool) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return ErrClosed
	}
	db.enforceSchema = enabled
	return nil
}

func (db *DB) SchemaEnforcementEnabled() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.enforceSchema
}

func (db *DB) ValidateTableSchema(table string) ConstraintReport {
	if err := validateTableName(table); err != nil {
		report := newConstraintReport(table)
		report.add(table, "invalid_table", "表名不合法")
		return report
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		report := newConstraintReport(table)
		report.add(table, "closed", "数据库已关闭")
		return report
	}

	schema := db.schemas[table]
	if schema == nil {
		return newConstraintReport(table)
	}
	return db.validateTableWithCompiledSchemaLocked(table, schema)
}

func (db *DB) ValidateDocument(table string, doc Document) ConstraintReport {
	report := newConstraintReport(table)
	if err := validateTableName(table); err != nil {
		report.add(table, "invalid_table", "表名不合法")
		return report
	}
	if doc == nil {
		report.add(table, "nil_document", "文档不能为空")
		return report
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		report.add(table, "closed", "数据库已关闭")
		return report
	}

	working := cloneDocument(doc)
	if schema := db.schemas[table]; schema != nil {
		schema.validateDocument("", working, nil, false, &report)
	}
	return report
}

func (db *DB) validateTableWithCompiledSchemaLocked(table string, schema *compiledSchema) ConstraintReport {
	report := newConstraintReport(table)
	if schema == nil {
		return report
	}

	tableData := db.tables[table]
	if tableData == nil {
		return report
	}
	return db.validateTableWithCompiledSchemaDataLocked(table, tableData, schema)
}

func (db *DB) validateTableWithCompiledSchemaDataLocked(table string, tableData *tableData, schema *compiledSchema) ConstraintReport {
	report := newConstraintReport(table)
	if schema == nil || tableData == nil {
		return report
	}

	for _, id := range sortedIDs(tableData.Records) {
		prefix := fmt.Sprintf("#%d", id)
		doc := cloneDocument(tableData.Records[id])
		schema.validateDocument(prefix, doc, nil, false, &report)
	}
	return report
}

func (db *DB) prepareDocumentLocked(table string, doc Document, previous Document, update bool) (Document, ConstraintReport, error) {
	if doc == nil {
		return nil, newConstraintReport(table), ErrBadDocument
	}

	working := cloneDocument(doc)
	report := newConstraintReport(table)

	schema := db.schemas[table]
	if schema != nil {
		schema.validateDocument("", working, previous, update, &report)
		if db.enforceSchema && !report.Valid {
			return nil, report, report.Err()
		}
	}

	return working, report, nil
}

func (db *DB) prepareUpdatedDocumentLocked(table string, current Document, set Set) (Document, ConstraintReport, error) {
	if current == nil {
		return nil, newConstraintReport(table), ErrBadDocument
	}

	next := cloneDocument(current)
	applySet(next, set)
	report := newConstraintReport(table)

	schema := db.schemas[table]
	if schema != nil {
		schema.validateDocument("", next, current, true, &report)
		if db.enforceSchema && !report.Valid {
			return nil, report, report.Err()
		}
	}

	return next, report, nil
}

func sortedSchemaNames(schemas map[string]*compiledSchema) []string {
	names := make([]string, 0, len(schemas))
	for name := range schemas {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
