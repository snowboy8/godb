package core

import (
	"encoding/json"
	"fmt"
	"reflect"

	"godb/internal/query"
)

type compiledDocumentPath struct {
	raw  string
	path query.Path
}

func compileDocumentPath(raw string) (compiledDocumentPath, error) {
	path, err := query.CompilePath(raw)
	if err != nil {
		return compiledDocumentPath{}, fmt.Errorf("%w: invalid path %q", ErrBadQuery, raw)
	}
	return compiledDocumentPath{
		raw:  raw,
		path: path,
	}, nil
}

func lookupCompiledPath(doc Document, path compiledDocumentPath) (any, bool) {
	return path.path.Lookup(map[string]any(doc))
}

func assignProjectedValue(doc Document, path compiledDocumentPath, value any) {
	assignValueByParts(doc, path.path.Parts(), value)
}

func assignValueByParts(target map[string]any, parts []string, value any) {
	if len(parts) == 0 {
		return
	}

	current := target
	for index, part := range parts {
		if index == len(parts)-1 {
			current[part] = cloneValue(value)
			return
		}

		next, ok := current[part]
		if !ok {
			child := map[string]any{}
			current[part] = child
			current = child
			continue
		}

		child, ok := next.(map[string]any)
		if !ok {
			child = map[string]any{}
			current[part] = child
		}
		current = child
	}
}

func canonicalValueKey(value any) string {
	normalized := cloneValue(value)
	data, err := json.Marshal(normalized)
	if err == nil {
		return string(data)
	}
	if normalized == nil {
		return "null"
	}
	return reflect.TypeOf(normalized).String()
}
