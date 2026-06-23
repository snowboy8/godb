package query

import "strings"

type Path struct {
	raw   string
	parts []string
}

func CompilePath(raw string) (Path, error) {
	if raw == "" {
		return Path{}, errString("empty field path")
	}

	parts := strings.Split(raw, ".")
	for _, part := range parts {
		if part == "" {
			return Path{}, errString("invalid field path")
		}
	}

	return Path{
		raw:   raw,
		parts: append([]string(nil), parts...),
	}, nil
}

func LookupPath(doc map[string]any, raw string) (any, bool, error) {
	path, err := CompilePath(raw)
	if err != nil {
		return nil, false, err
	}
	value, ok := path.Lookup(doc)
	return value, ok, nil
}

func (p Path) Lookup(doc map[string]any) (any, bool) {
	current := any(doc)
	for _, part := range p.parts {
		mapped, ok := ToStringMap(current)
		if !ok {
			return nil, false
		}
		next, exists := mapped[part]
		if !exists {
			return nil, false
		}
		current = next
	}
	return current, true
}

func (p Path) Parts() []string {
	return append([]string(nil), p.parts...)
}

func (p Path) String() string {
	return p.raw
}
