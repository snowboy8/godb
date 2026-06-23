package core

type Document map[string]any

type Set map[string]any

type PatchOpKind string

const (
	PatchSet       PatchOpKind = "set"
	PatchDelete    PatchOpKind = "delete"
	PatchIncrement PatchOpKind = "increment"
	PatchAppend    PatchOpKind = "append"
	PatchMerge     PatchOpKind = "merge"
)

type PatchOp struct {
	Kind  PatchOpKind
	Path  string
	Value any
}

type Patch []PatchOp

type DocID int64

type Record struct {
	ID  DocID
	Doc Document
}

type deleteFieldMarker struct{}

var DeleteField = deleteFieldMarker{}

const DefaultTableName = "_default"
