package core

import (
	"fmt"

	"godb/internal/query"
)

type compiledPatchOp struct {
	kind  PatchOpKind
	path  compiledDocumentPath
	value any
}

type compiledPatch struct {
	ops []compiledPatchOp
}

func NewPatch() Patch {
	return Patch{}
}

func (p Patch) Len() int {
	return len(p)
}

func (p Patch) Set(path string, value any) Patch {
	return append(p, PatchOp{Kind: PatchSet, Path: path, Value: value})
}

func (p Patch) Delete(path string) Patch {
	return append(p, PatchOp{Kind: PatchDelete, Path: path})
}

func (p Patch) Increment(path string, delta any) Patch {
	return append(p, PatchOp{Kind: PatchIncrement, Path: path, Value: delta})
}

func (p Patch) Append(path string, value any) Patch {
	return append(p, PatchOp{Kind: PatchAppend, Path: path, Value: value})
}

func (p Patch) Merge(path string, value any) Patch {
	return append(p, PatchOp{Kind: PatchMerge, Path: path, Value: value})
}

func compilePatch(patch Patch) (compiledPatch, error) {
	if len(patch) == 0 {
		return compiledPatch{}, nil
	}

	out := compiledPatch{
		ops: make([]compiledPatchOp, len(patch)),
	}
	for index, op := range patch {
		if err := validatePatchOp(op); err != nil {
			return compiledPatch{}, err
		}
		path, err := compileDocumentPath(op.Path)
		if err != nil {
			return compiledPatch{}, err
		}
		out.ops[index] = compiledPatchOp{
			kind:  op.Kind,
			path:  path,
			value: cloneValue(op.Value),
		}
	}
	return out, nil
}

func validatePatchOp(op PatchOp) error {
	switch op.Kind {
	case PatchSet, PatchDelete, PatchIncrement, PatchAppend, PatchMerge:
	default:
		return fmt.Errorf("%w: unsupported patch op %q", ErrBadQuery, op.Kind)
	}
	if _, err := query.CompilePath(op.Path); err != nil {
		return fmt.Errorf("%w: invalid patch path %q", ErrBadQuery, op.Path)
	}
	if op.Kind == PatchDelete {
		return nil
	}
	if op.Kind == PatchIncrement {
		if _, ok := queryValueToFloat(op.Value); !ok {
			return fmt.Errorf("%w: increment value for %q must be numeric", ErrBadQuery, op.Path)
		}
	}
	if op.Kind == PatchMerge {
		if _, ok := query.ToStringMap(op.Value); !ok {
			return fmt.Errorf("%w: merge value for %q must be an object", ErrBadQuery, op.Path)
		}
	}
	return nil
}

func applyCompiledPatch(doc Document, patch compiledPatch) (Document, bool, error) {
	if len(patch.ops) == 0 {
		return cloneDocument(doc), false, nil
	}

	next := cloneDocument(doc)
	changed := false
	for _, op := range patch.ops {
		mutated, err := applyCompiledPatchOp(next, op)
		if err != nil {
			return nil, false, err
		}
		if mutated {
			changed = true
		}
	}
	return next, changed, nil
}

func applyCompiledPatchOp(doc Document, op compiledPatchOp) (bool, error) {
	switch op.kind {
	case PatchSet:
		return setPathValue(doc, op.path, op.value)
	case PatchDelete:
		return deletePathValue(doc, op.path)
	case PatchIncrement:
		return incrementPathValue(doc, op.path, op.value)
	case PatchAppend:
		return appendPathValue(doc, op.path, op.value)
	case PatchMerge:
		return mergePathValue(doc, op.path, op.value)
	default:
		return false, fmt.Errorf("%w: unsupported patch op %q", ErrBadQuery, op.kind)
	}
}

func setPathValue(doc Document, path compiledDocumentPath, value any) (bool, error) {
	container, key, err := ensureParentObject(doc, path, true)
	if err != nil {
		return false, err
	}
	cloned := cloneValue(value)
	current, exists := container[key]
	if exists && deepEqual(current, cloned) {
		return false, nil
	}
	container[key] = cloned
	return true, nil
}

func deletePathValue(doc Document, path compiledDocumentPath) (bool, error) {
	container, key, err := ensureParentObject(doc, path, false)
	if err != nil {
		if err == errMissingPath {
			return false, nil
		}
		return false, err
	}
	if _, exists := container[key]; !exists {
		return false, nil
	}
	delete(container, key)
	return true, nil
}

func incrementPathValue(doc Document, path compiledDocumentPath, delta any) (bool, error) {
	container, key, err := ensureParentObject(doc, path, true)
	if err != nil {
		return false, err
	}

	dv, _ := queryValueToFloat(delta)
	current, exists := container[key]
	if !exists {
		container[key] = dv
		return true, nil
	}

	cv, ok := queryValueToFloat(current)
	if !ok {
		return false, fmt.Errorf("%w: path %q does not contain a numeric value", ErrPathConflict, path.raw)
	}
	next := cv + dv
	if cv == next {
		return false, nil
	}
	container[key] = next
	return true, nil
}

func appendPathValue(doc Document, path compiledDocumentPath, value any) (bool, error) {
	container, key, err := ensureParentObject(doc, path, true)
	if err != nil {
		return false, err
	}
	item := cloneValue(value)
	current, exists := container[key]
	if !exists {
		container[key] = []any{item}
		return true, nil
	}

	items, ok := query.ToSlice(current)
	if !ok {
		return false, fmt.Errorf("%w: path %q does not contain an array", ErrPathConflict, path.raw)
	}
	next := make([]any, len(items)+1)
	for index, existing := range items {
		next[index] = cloneValue(existing)
	}
	next[len(items)] = item
	container[key] = next
	return true, nil
}

func mergePathValue(doc Document, path compiledDocumentPath, value any) (bool, error) {
	container, key, err := ensureParentObject(doc, path, true)
	if err != nil {
		return false, err
	}

	source, _ := query.ToStringMap(value)
	current, exists := container[key]
	if !exists {
		container[key] = cloneDocument(Document(source))
		return true, nil
	}

	target, ok := query.ToStringMap(current)
	if !ok {
		return false, fmt.Errorf("%w: path %q does not contain an object", ErrPathConflict, path.raw)
	}

	next := cloneDocument(Document(target))
	changed := false
	for field, fieldValue := range source {
		cloned := cloneValue(fieldValue)
		if existing, ok := next[field]; ok && deepEqual(existing, cloned) {
			continue
		}
		next[field] = cloned
		changed = true
	}
	if !changed {
		return false, nil
	}
	container[key] = next
	return true, nil
}

var errMissingPath = fmt.Errorf("missing path")

func ensureParentObject(doc Document, path compiledDocumentPath, create bool) (map[string]any, string, error) {
	parts := path.path.Parts()
	if len(parts) == 0 {
		return nil, "", fmt.Errorf("%w: empty path", ErrBadQuery)
	}

	current := map[string]any(doc)
	for index := 0; index < len(parts)-1; index++ {
		part := parts[index]
		next, exists := current[part]
		if !exists {
			if !create {
				return nil, "", errMissingPath
			}
			child := map[string]any{}
			current[part] = child
			current = child
			continue
		}

		child, ok := query.ToStringMap(next)
		if !ok {
			return nil, "", fmt.Errorf("%w: path %q conflicts at %q", ErrPathConflict, path.raw, part)
		}
		if typed, ok := next.(map[string]any); ok {
			current = typed
			continue
		}
		cloned := cloneDocument(Document(child))
		current[part] = map[string]any(cloned)
		current = current[part].(map[string]any)
	}
	return current, parts[len(parts)-1], nil
}
