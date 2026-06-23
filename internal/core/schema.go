package core

import (
	"fmt"
	"sort"
	"strings"
)

type ValueType string

const (
	TypeAny    ValueType = "any"
	TypeNull   ValueType = "null"
	TypeBool   ValueType = "bool"
	TypeNumber ValueType = "number"
	TypeString ValueType = "string"
	TypeObject ValueType = "object"
	TypeArray  ValueType = "array"
)

type Schema struct {
	AllowUnknown bool
	Fields       map[string]FieldRule
}

type FieldRule struct {
	Required  bool
	Immutable bool
	Nullable  bool

	Types []ValueType

	HasDefault bool
	Default    any

	Enum []any

	Pattern string

	HasMin bool
	Min    float64

	HasMax bool
	Max    float64

	HasMinLen bool
	MinLen    int

	HasMaxLen bool
	MaxLen    int

	Object *Schema
	Items  *FieldRule
}

type ConstraintIssue struct {
	Path    string
	Code    string
	Message string
}

type ConstraintReport struct {
	Valid           bool
	Table           string
	AppliedDefaults int
	Issues          []ConstraintIssue
}

type ConstraintError struct {
	Table  string
	Issues []ConstraintIssue
}

func (e *ConstraintError) Error() string {
	if e == nil {
		return ""
	}
	if len(e.Issues) == 0 {
		if e.Table == "" {
			return ErrConstraint.Error()
		}
		return fmt.Sprintf("%s: table %s", ErrConstraint, e.Table)
	}

	parts := make([]string, 0, minInt(len(e.Issues), 3))
	for index, issue := range e.Issues {
		if index >= 3 {
			break
		}
		parts = append(parts, issueSummary(issue))
	}

	message := strings.Join(parts, "; ")
	if extra := len(e.Issues) - len(parts); extra > 0 {
		message += fmt.Sprintf(" (+%d more)", extra)
	}
	if e.Table != "" {
		return fmt.Sprintf("%s: table %s: %s", ErrConstraint, e.Table, message)
	}
	return fmt.Sprintf("%s: %s", ErrConstraint, message)
}

func (e *ConstraintError) Unwrap() error {
	return ErrConstraint
}

func (r ConstraintReport) Err() error {
	if r.Valid {
		return nil
	}
	return &ConstraintError{
		Table:  r.Table,
		Issues: append([]ConstraintIssue(nil), r.Issues...),
	}
}

func newConstraintReport(table string) ConstraintReport {
	return ConstraintReport{
		Valid: true,
		Table: table,
	}
}

func (r *ConstraintReport) add(path, code, message string) {
	r.Issues = append(r.Issues, ConstraintIssue{
		Path:    path,
		Code:    code,
		Message: message,
	})
	r.Valid = false
}

func (r *ConstraintReport) addDefault() {
	r.AppliedDefaults++
}

func issueSummary(issue ConstraintIssue) string {
	if issue.Path == "" {
		return issue.Message
	}
	return issue.Path + ": " + issue.Message
}

func cloneSchema(schema Schema) Schema {
	out := Schema{
		AllowUnknown: schema.AllowUnknown,
	}
	if len(schema.Fields) == 0 {
		return out
	}

	out.Fields = make(map[string]FieldRule, len(schema.Fields))
	for name, rule := range schema.Fields {
		out.Fields[name] = cloneFieldRule(rule)
	}
	return out
}

func cloneFieldRule(rule FieldRule) FieldRule {
	out := FieldRule{
		Required:    rule.Required,
		Immutable:   rule.Immutable,
		Nullable:    rule.Nullable,
		HasDefault:  rule.HasDefault,
		Default:     cloneValue(rule.Default),
		Pattern:     rule.Pattern,
		HasMin:      rule.HasMin,
		Min:         rule.Min,
		HasMax:      rule.HasMax,
		Max:         rule.Max,
		HasMinLen:   rule.HasMinLen,
		MinLen:      rule.MinLen,
		HasMaxLen:   rule.HasMaxLen,
		MaxLen:      rule.MaxLen,
	}
	if len(rule.Types) > 0 {
		out.Types = append([]ValueType(nil), rule.Types...)
	}
	if len(rule.Enum) > 0 {
		out.Enum = make([]any, len(rule.Enum))
		for index, value := range rule.Enum {
			out.Enum[index] = cloneValue(value)
		}
	}
	if rule.Object != nil {
		cloned := cloneSchema(*rule.Object)
		out.Object = &cloned
	}
	if rule.Items != nil {
		cloned := cloneFieldRule(*rule.Items)
		out.Items = &cloned
	}
	return out
}

func sortedFieldNames(fields map[string]FieldRule) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
