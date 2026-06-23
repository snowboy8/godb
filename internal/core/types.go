package core

type Document map[string]any

type Set map[string]any

type DocID int64

type Record struct {
	ID  DocID
	Doc Document
}

type deleteFieldMarker struct{}

var DeleteField = deleteFieldMarker{}

const DefaultTableName = "_default"
