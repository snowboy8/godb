package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"godb/internal/query"
)

type compiledSchema struct {
	allowUnknown bool
	fields       map[string]compiledFieldRule
}

type compiledFieldRule struct {
	required    bool
	immutable   bool
	nullable    bool
	hasDefault  bool
	defaultValue any

	types map[ValueType]struct{}
	enum  []any

	pattern *regexp.Regexp

	hasMin bool
	min    float64

	hasMax bool
	max    float64

	hasMinLen bool
	minLen    int

	hasMaxLen bool
	maxLen    int

	object *compiledSchema
	items  *compiledFieldRule
}

func compileSchema(schema Schema) (*compiledSchema, error) {
	compiled := &compiledSchema{
		allowUnknown: schema.AllowUnknown,
		fields:       make(map[string]compiledFieldRule, len(schema.Fields)),
	}

	for _, name := range sortedFieldNames(schema.Fields) {
		rule, err := compileFieldRule(name, schema.Fields[name])
		if err != nil {
			return nil, err
		}
		compiled.fields[name] = rule
	}

	return compiled, nil
}

func compileFieldRule(path string, rule FieldRule) (compiledFieldRule, error) {
	compiled := compiledFieldRule{
		required:     rule.Required,
		immutable:    rule.Immutable,
		nullable:     rule.Nullable,
		hasDefault:   rule.HasDefault,
		defaultValue: cloneValue(rule.Default),
		hasMin:       rule.HasMin,
		min:          rule.Min,
		hasMax:       rule.HasMax,
		max:          rule.Max,
		hasMinLen:    rule.HasMinLen,
		minLen:       rule.MinLen,
		hasMaxLen:    rule.HasMaxLen,
		maxLen:       rule.MaxLen,
	}

	if len(rule.Types) > 0 {
		compiled.types = make(map[ValueType]struct{}, len(rule.Types))
		for _, typ := range rule.Types {
			if !isSupportedType(typ) {
				return compiledFieldRule{}, fmt.Errorf("%w: unsupported value type %q at %s", ErrBadDocument, typ, path)
			}
			compiled.types[typ] = struct{}{}
		}
	}

	if len(rule.Enum) > 0 {
		compiled.enum = make([]any, len(rule.Enum))
		for index, value := range rule.Enum {
			compiled.enum[index] = cloneValue(value)
		}
	}

	if rule.Pattern != "" {
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			return compiledFieldRule{}, fmt.Errorf("%w: invalid schema pattern at %s: %v", ErrBadDocument, path, err)
		}
		compiled.pattern = re
	}

	if rule.Object != nil {
		nested, err := compileSchema(*rule.Object)
		if err != nil {
			return compiledFieldRule{}, err
		}
		compiled.object = nested
	}

	if rule.Items != nil {
		nested, err := compileFieldRule(path+"[]", *rule.Items)
		if err != nil {
			return compiledFieldRule{}, err
		}
		compiled.items = &nested
	}

	if err := compiled.validate(path); err != nil {
		return compiledFieldRule{}, err
	}
	return compiled, nil
}

func (r compiledFieldRule) validate(path string) error {
	if r.hasMin && r.hasMax && r.min > r.max {
		return fmt.Errorf("%w: min greater than max at %s", ErrBadDocument, path)
	}
	if r.hasMinLen && r.hasMaxLen && r.minLen > r.maxLen {
		return fmt.Errorf("%w: min length greater than max length at %s", ErrBadDocument, path)
	}
	if r.object != nil && !r.allowsType(TypeObject) {
		return fmt.Errorf("%w: object schema requires object type at %s", ErrBadDocument, path)
	}
	if r.items != nil && !r.allowsType(TypeArray) {
		return fmt.Errorf("%w: item schema requires array type at %s", ErrBadDocument, path)
	}
	if r.pattern != nil && !r.allowsType(TypeString) {
		return fmt.Errorf("%w: pattern requires string type at %s", ErrBadDocument, path)
	}
	return nil
}

func isSupportedType(typ ValueType) bool {
	switch typ {
	case TypeAny, TypeNull, TypeBool, TypeNumber, TypeString, TypeObject, TypeArray:
		return true
	default:
		return false
	}
}

func (r compiledFieldRule) allowsType(typ ValueType) bool {
	if len(r.types) == 0 {
		return true
	}
	if _, ok := r.types[TypeAny]; ok {
		return true
	}
	_, ok := r.types[typ]
	return ok
}

func (r compiledFieldRule) validateValue(path string, value any, report *ConstraintReport) {
	if value == nil {
		if r.allowsType(TypeNull) || r.nullable || len(r.types) == 0 {
			return
		}
		report.add(path, "null_not_allowed", "字段不允许为 null")
		return
	}

	valueType := detectValueType(value)
	if !r.allowsType(valueType) {
		report.add(path, "type_mismatch", fmt.Sprintf("期望类型 %s，实际为 %s", formatTypeSet(r.types), valueType))
		return
	}

	if len(r.enum) > 0 && !containsEnumValue(r.enum, value) {
		report.add(path, "enum_mismatch", "字段值不在允许列表中")
	}

	if r.pattern != nil {
		text, ok := value.(string)
		if !ok || !r.pattern.MatchString(text) {
			report.add(path, "pattern_mismatch", "字段值不满足格式要求")
		}
	}

	if r.hasMin || r.hasMax {
		number, ok := asNumber(value)
		if !ok {
			report.add(path, "number_expected", "字段值不是数值")
		} else {
			if r.hasMin && number < r.min {
				report.add(path, "min_violation", fmt.Sprintf("字段值不能小于 %v", r.min))
			}
			if r.hasMax && number > r.max {
				report.add(path, "max_violation", fmt.Sprintf("字段值不能大于 %v", r.max))
			}
		}
	}

	if r.hasMinLen || r.hasMaxLen {
		length, ok := measureLength(value)
		if !ok {
			report.add(path, "length_unsupported", "字段值不支持长度约束")
		} else {
			if r.hasMinLen && length < r.minLen {
				report.add(path, "min_length_violation", fmt.Sprintf("字段长度不能小于 %d", r.minLen))
			}
			if r.hasMaxLen && length > r.maxLen {
				report.add(path, "max_length_violation", fmt.Sprintf("字段长度不能大于 %d", r.maxLen))
			}
		}
	}

	if r.object != nil {
		child, ok := query.ToStringMap(value)
		if !ok {
			report.add(path, "object_expected", "字段值不是对象")
		} else {
			r.object.validateDocument(path, Document(child), nil, false, report)
		}
	}

	if r.items != nil {
		items, ok := query.ToSlice(value)
		if !ok {
			report.add(path, "array_expected", "字段值不是数组")
		} else {
			for index, item := range items {
				r.items.validateValue(fmt.Sprintf("%s[%d]", path, index), item, report)
			}
		}
	}
}

func (s *compiledSchema) validateDocument(prefix string, doc Document, previous Document, update bool, report *ConstraintReport) {
	if s == nil {
		return
	}

	for _, name := range sortedCompiledFieldNames(s.fields) {
		rule := s.fields[name]
		path := joinPath(prefix, name)
		value, exists := doc[name]
		var prevValue any
		var prevExists bool
		if previous != nil {
			prevValue, prevExists = previous[name]
		}

		if !exists {
			if rule.hasDefault && !update {
				doc[name] = cloneValue(rule.defaultValue)
				report.addDefault()
				value = doc[name]
				exists = true
			}
		}

		if rule.required && !exists {
			report.add(path, "required_missing", "缺少必填字段")
			continue
		}
		if !exists {
			continue
		}

		if update && rule.immutable && prevExists && !deepEqual(prevValue, value) {
			report.add(path, "immutable_field", "字段不允许被修改")
		}

		rule.validateValue(path, value, report)
	}

	if s.allowUnknown {
		return
	}

	for name := range doc {
		if _, ok := s.fields[name]; ok {
			continue
		}
		report.add(joinPath(prefix, name), "unknown_field", "字段未在约束中声明")
	}
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func sortedCompiledFieldNames(fields map[string]compiledFieldRule) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func containsEnumValue(values []any, target any) bool {
	for _, value := range values {
		if deepEqual(normalizeEnumComparable(value), normalizeEnumComparable(target)) {
			return true
		}
	}
	return false
}

func normalizeEnumComparable(value any) any {
	return cloneValue(value)
}

func detectValueType(value any) ValueType {
	if value == nil {
		return TypeNull
	}
	if _, ok := asNumber(value); ok {
		return TypeNumber
	}
	switch value.(type) {
	case bool:
		return TypeBool
	case string:
		return TypeString
	}
	if _, ok := query.ToStringMap(value); ok {
		return TypeObject
	}
	if _, ok := query.ToSlice(value); ok {
		return TypeArray
	}
	return TypeAny
}

func formatTypeSet(types map[ValueType]struct{}) string {
	if len(types) == 0 {
		return string(TypeAny)
	}
	names := make([]string, 0, len(types))
	for typ := range types {
		names = append(names, string(typ))
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}

func asNumber(value any) (float64, bool) {
	return queryValueToFloat(value)
}

func queryValueToFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	default:
		return 0, false
	}
}

func measureLength(value any) (int, bool) {
	switch typed := value.(type) {
	case string:
		return utf8.RuneCountInString(typed), true
	}

	if object, ok := query.ToStringMap(value); ok {
		return len(object), true
	}
	if items, ok := query.ToSlice(value); ok {
		return len(items), true
	}
	return 0, false
}
