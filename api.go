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
	ChangeKind       = core.ChangeKind
	ConstraintError  = core.ConstraintError
	ConstraintIssue  = core.ConstraintIssue
	ConstraintReport = core.ConstraintReport
	DBStats          = core.DBStats
	DiffOptions      = core.DiffOptions
	FieldRule        = core.FieldRule
	DocumentDiff     = core.DocumentDiff
	Patch            = core.Patch
	PatchOp          = core.PatchOp
	PatchOpKind      = core.PatchOpKind
	PredicateKind    = core.PredicateKind
	PredicateSummary = core.PredicateSummary
	PlanIssue        = core.PlanIssue
	PlanIssueLevel   = core.PlanIssueLevel
	PlanReport       = core.PlanReport
	QueryExplain     = core.QueryExplain
	QueryPlan        = core.QueryPlan
	RecordChange     = core.RecordChange
	SchemaDiff       = core.SchemaDiff
	SchemaFieldChange = core.SchemaFieldChange
	SnapshotDiff     = core.SnapshotDiff
	TableDiff        = core.TableDiff
	ValueChange      = core.ValueChange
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
	ChangeAdded    = core.ChangeAdded
	ChangeRemoved  = core.ChangeRemoved
	ChangeModified = core.ChangeModified
)

const (
	PredicateUnknown  = core.PredicateUnknown
	PredicateEq       = core.PredicateEq
	PredicateNe       = core.PredicateNe
	PredicateGt       = core.PredicateGt
	PredicateGte      = core.PredicateGte
	PredicateLt       = core.PredicateLt
	PredicateLte      = core.PredicateLte
	PredicateExists   = core.PredicateExists
	PredicateContains = core.PredicateContains
	PredicateMatches  = core.PredicateMatches
	PredicateAny      = core.PredicateAny
)

const (
	PlanInfo    = core.PlanInfo
	PlanWarning = core.PlanWarning
)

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

const (
	PatchSet       = core.PatchSet
	PatchDelete    = core.PatchDelete
	PatchIncrement = core.PatchIncrement
	PatchAppend    = core.PatchAppend
	PatchMerge     = core.PatchMerge
)

var (
	DeleteField = core.DeleteField

	ErrClosed       = core.ErrClosed
	ErrInvalidTable = core.ErrInvalidTable
	ErrNotFound     = core.ErrNotFound
	ErrDuplicateID  = core.ErrDuplicateID
	ErrBadDocument  = core.ErrBadDocument
	ErrBadQuery     = core.ErrBadQuery
	ErrPathConflict = core.ErrPathConflict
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

func NewPatch() Patch {
	return core.NewPatch()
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

func DiffDocuments(left, right Document, opts DiffOptions) DocumentDiff {
	return core.DiffDocuments(left, right, opts)
}

func DiffTableSnapshots(name string, left, right TableSnapshot, opts DiffOptions) (TableDiff, error) {
	return core.DiffTableSnapshots(name, left, right, opts)
}

func DiffSnapshots(left, right *Snapshot, opts DiffOptions) (SnapshotDiff, error) {
	return core.DiffSnapshots(left, right, opts)
}

func FormatSnapshotDiff(diff SnapshotDiff) string {
	return core.FormatSnapshotDiff(diff)
}

func DiffSchemas(left, right Schema) SchemaDiff {
	return core.DiffSchemas(left, right)
}

func FormatSchemaDiff(diff SchemaDiff) string {
	return core.FormatSchemaDiff(diff)
}

func BuildPlanReport(plan QueryPlan) PlanReport {
	return core.BuildPlanReport(plan)
}

func FormatPlan(plan QueryPlan) string {
	return core.FormatPlan(plan)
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
