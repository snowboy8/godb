package core

import "errors"

var (
	ErrClosed       = errors.New("database closed")
	ErrInvalidTable = errors.New("invalid table name")
	ErrNotFound     = errors.New("document not found")
	ErrDuplicateID  = errors.New("duplicate document id")
	ErrBadDocument  = errors.New("invalid document")
	ErrBadQuery     = errors.New("invalid query")
	ErrPathConflict = errors.New("path conflict")
	ErrConstraint   = errors.New("constraint violation")
	ErrStorage      = errors.New("storage error")
)
