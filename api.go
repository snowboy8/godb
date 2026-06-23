package godb

import (
	"godb/internal/core"
	"godb/internal/query"
	istorage "godb/internal/storage"
)

type (
	Document         = core.Document
	DocID            = core.DocID
	Record           = core.Record
	Set              = core.Set
	Option           = core.Option
	DB               = core.DB
	Table            = core.Table
	Batch            = core.Batch
	BatchResult      = core.BatchResult
	BatchStepResult  = core.BatchStepResult
	ConstraintError  = core.ConstraintError
	ConstraintIssue  = core.ConstraintIssue
	ConstraintReport = core.ConstraintReport
	DBStats          = core.DBStats
	FieldRule        = core.FieldRule
	AggregateField   = core.AggregateField
	AggregateValue   = core.AggregateValue
	GroupByOptions   = core.GroupByOptions
	GroupResult      = core.GroupResult
	GroupStats       = core.GroupStats
	Projection       = core.Projection
	SearchOptions    = core.SearchOptions
	Schema           = core.Schema
	SortField        = core.SortField
	TableStats       = core.TableStats
	QueryStats       = core.QueryStats
	ValidationIssue  = core.ValidationIssue
	ValidationReport = core.ValidationReport
	ValueType        = core.ValueType
	Query            = query.Query
	Field            = query.Field
	Storage          = istorage.Storage
	Snapshot         = istorage.Snapshot
	TableSnapshot    = istorage.TableSnapshot
	MemoryStorage    = istorage.MemoryStorage
	JSONFileStorage  = istorage.JSONFileStorage
	JSONFileOptions  = istorage.JSONFileOptions
)

const DefaultTableName = core.DefaultTableName

const (
	TypeAny    = core.TypeAny
	TypeNull   = core.TypeNull
	TypeBool   = core.TypeBool
	TypeNumber = core.TypeNumber
	TypeString = core.TypeString
	TypeObject = core.TypeObject
	TypeArray  = core.TypeArray
)

const (
	AggregateCount = core.AggregateCount
	AggregateSum   = core.AggregateSum
	AggregateMin   = core.AggregateMin
	AggregateMax   = core.AggregateMax
)

var (
	DeleteField = core.DeleteField

	ErrClosed       = core.ErrClosed
	ErrInvalidTable = core.ErrInvalidTable
	ErrNotFound     = core.ErrNotFound
	ErrDuplicateID  = core.ErrDuplicateID
	ErrBadDocument  = core.ErrBadDocument
	ErrBadQuery     = core.ErrBadQuery
	ErrConstraint   = core.ErrConstraint
	ErrStorage      = core.ErrStorage
)

func Open(store Storage, options ...Option) (*DB, error) {
	return core.Open(store, options...)
}

func OpenFile(path string, options ...Option) (*DB, error) {
	return core.Open(istorage.NewJSONFileStorage(path), options...)
}

func OpenMemory(options ...Option) *DB {
	db, err := core.Open(istorage.NewMemoryStorage(), options...)
	if err != nil {
		panic(err)
	}
	return db
}

func NewMemoryStorage() *MemoryStorage {
	return istorage.NewMemoryStorage()
}

func NewJSONFileStorage(path string) *JSONFileStorage {
	return istorage.NewJSONFileStorage(path)
}

func NewBatch() *Batch {
	return core.NewBatch()
}

func NewJSONFileStorageWithOptions(path string, options JSONFileOptions) *JSONFileStorage {
	return istorage.NewJSONFileStorageWithOptions(path, options)
}

func DefaultJSONFileOptions() JSONFileOptions {
	return istorage.DefaultJSONFileOptions()
}

func ValidateSnapshot(snapshot *Snapshot) ValidationReport {
	return core.ValidateSnapshot(snapshot)
}

func WithDefaultTable(name string) Option {
	return core.WithDefaultTable(name)
}

func WithQueryCache(enabled bool) Option {
	return core.WithQueryCache(enabled)
}

func WithSchemaEnforcement(enabled bool) Option {
	return core.WithSchemaEnforcement(enabled)
}

func Where(path string) Field {
	return query.Where(path)
}

func And(queries ...Query) Query {
	return query.And(queries...)
}

func Or(queries ...Query) Query {
	return query.Or(queries...)
}

func Not(q Query) Query {
	return query.Not(q)
}
