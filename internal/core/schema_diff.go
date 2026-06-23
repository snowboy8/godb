package core

import (
	"fmt"
	"sort"
)

type SchemaFieldChange struct {
	Kind  ChangeKind
	Path  string
	Left  *FieldRule
	Right *FieldRule
}

type SchemaDiff struct {
	Equal             bool
	AllowUnknownEqual bool
	LeftAllowUnknown  bool
	RightAllowUnknown bool
	Added             []string
	Removed           []string
	Modified          []SchemaFieldChange
}

func DiffSchemas(left, right Schema) SchemaDiff {
	diff := SchemaDiff{
		AllowUnknownEqual: left.AllowUnknown == right.AllowUnknown,
		LeftAllowUnknown:  left.AllowUnknown,
		RightAllowUnknown: right.AllowUnknown,
	}

	leftFields := cloneSchema(left).Fields
	rightFields := cloneSchema(right).Fields

	paths := make(map[string]struct{}, len(leftFields)+len(rightFields))
	for name := range leftFields {
		paths[name] = struct{}{}
	}
	for name := range rightFields {
		paths[name] = struct{}{}
	}

	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		leftRule, leftOK := leftFields[name]
		rightRule, rightOK := rightFields[name]
		switch {
		case !leftOK && rightOK:
			diff.Added = append(diff.Added, name)
		case leftOK && !rightOK:
			diff.Removed = append(diff.Removed, name)
		default:
			changes := diffFieldRule(name, leftRule, rightRule)
			diff.Modified = append(diff.Modified, changes...)
		}
	}

	diff.Equal = diff.AllowUnknownEqual &&
		len(diff.Added) == 0 &&
		len(diff.Removed) == 0 &&
		len(diff.Modified) == 0
	return diff
}

func diffFieldRule(path string, left, right FieldRule) []SchemaFieldChange {
	if fieldRulesEqual(left, right) {
		return nil
	}

	changes := []SchemaFieldChange{{
		Kind:  ChangeModified,
		Path:  path,
		Left:  ptrFieldRule(left),
		Right: ptrFieldRule(right),
	}}

	leftObjectNil := left.Object == nil
	rightObjectNil := right.Object == nil
	if !leftObjectNil && !rightObjectNil {
		nested := DiffSchemas(*left.Object, *right.Object)
		for _, name := range nested.Added {
			changes = append(changes, SchemaFieldChange{Kind: ChangeAdded, Path: path + "." + name, Right: ptrFieldRule((*right.Object).Fields[name])})
		}
		for _, name := range nested.Removed {
			changes = append(changes, SchemaFieldChange{Kind: ChangeRemoved, Path: path + "." + name, Left: ptrFieldRule((*left.Object).Fields[name])})
		}
		for _, change := range nested.Modified {
			changes = append(changes, SchemaFieldChange{
				Kind:  change.Kind,
				Path:  path + "." + change.Path,
				Left:  change.Left,
				Right: change.Right,
			})
		}
	}

	if left.Items != nil && right.Items != nil && !fieldRulesEqual(*left.Items, *right.Items) {
		changes = append(changes, SchemaFieldChange{
			Kind:  ChangeModified,
			Path:  path + "[]",
			Left:  ptrFieldRule(*left.Items),
			Right: ptrFieldRule(*right.Items),
		})
	}

	return changes
}

func fieldRulesEqual(left, right FieldRule) bool {
	return deepEqual(cloneFieldRule(left), cloneFieldRule(right))
}

func ptrFieldRule(rule FieldRule) *FieldRule {
	cloned := cloneFieldRule(rule)
	return &cloned
}

func FormatSchemaDiff(diff SchemaDiff) string {
	if diff.Equal {
		return "no schema changes"
	}

	lines := make([]string, 0)
	if !diff.AllowUnknownEqual {
		lines = append(lines, fmt.Sprintf("~ allow_unknown: %t -> %t", diff.LeftAllowUnknown, diff.RightAllowUnknown))
	}
	for _, name := range diff.Added {
		lines = append(lines, "+ field "+name)
	}
	for _, name := range diff.Removed {
		lines = append(lines, "- field "+name)
	}
	for _, change := range diff.Modified {
		lines = append(lines, "~ field "+change.Path)
	}
	return joinLines(lines)
}
