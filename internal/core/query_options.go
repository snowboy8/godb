package core

import (
	"fmt"
	"strings"

	"godb/internal/query"
)

type SearchOptions struct {
	Limit    int
	Offset   int
	OrderBy  []SortField
	UseCache bool
	SkipCopy bool
}

type SortField struct {
	Path string
	Desc bool
}

func (o SearchOptions) normalize() SearchOptions {
	if o.Limit < 0 {
		o.Limit = 0
	}
	if o.Offset < 0 {
		o.Offset = 0
	}
	if len(o.OrderBy) > 0 {
		o.OrderBy = append([]SortField(nil), o.OrderBy...)
	}
	return o
}

func (o SearchOptions) Signature() string {
	normalized := o.normalize()
	parts := make([]string, 0, 3+len(normalized.OrderBy))
	parts = append(parts, fmt.Sprintf("limit=%d", normalized.Limit))
	parts = append(parts, fmt.Sprintf("offset=%d", normalized.Offset))
	parts = append(parts, fmt.Sprintf("cache=%t", normalized.UseCache))
	for _, field := range normalized.OrderBy {
		direction := "asc"
		if field.Desc {
			direction = "desc"
		}
		parts = append(parts, "sort="+field.Path+":"+direction)
	}
	return strings.Join(parts, ";")
}

func (o SearchOptions) validate() error {
	for _, field := range o.OrderBy {
		if _, err := query.CompilePath(field.Path); err != nil {
			return fmt.Errorf("%w: invalid sort path %q", ErrBadQuery, field.Path)
		}
	}
	return nil
}

type QueryStats struct {
	Matched   int
	Scanned   int
	Returned  int
	FromCache bool
	Query     string
	Options   string
}
