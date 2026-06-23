package query

import (
	"encoding/json"
	"reflect"
	"strings"
)

func IsEqual(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	if lf, ok := toFloat64(left); ok {
		rf, ok := toFloat64(right)
		return ok && lf == rf
	}

	switch l := left.(type) {
	case string:
		r, ok := right.(string)
		return ok && l == r
	case bool:
		r, ok := right.(bool)
		return ok && l == r
	}

	return reflect.DeepEqual(normalizeComparable(left), normalizeComparable(right))
}

func CompareOrdered(left, right any) (int, bool) {
	if lf, ok := toFloat64(left); ok {
		rf, ok := toFloat64(right)
		if !ok {
			return 0, false
		}
		switch {
		case lf < rf:
			return -1, true
		case lf > rf:
			return 1, true
		default:
			return 0, true
		}
	}

	ls, ok := left.(string)
	if !ok {
		return 0, false
	}
	rs, ok := right.(string)
	if !ok {
		return 0, false
	}
	switch {
	case ls < rs:
		return -1, true
	case ls > rs:
		return 1, true
	default:
		return 0, true
	}
}

func CompareForSort(left, right any) int {
	if left == nil && right == nil {
		return 0
	}
	if left == nil {
		return -1
	}
	if right == nil {
		return 1
	}

	if order, ok := CompareOrdered(left, right); ok {
		return order
	}

	leftRank := sortRank(left)
	rightRank := sortRank(right)
	switch {
	case leftRank < rightRank:
		return -1
	case leftRank > rightRank:
		return 1
	}

	leftText := canonicalText(left)
	rightText := canonicalText(right)
	switch {
	case leftText < rightText:
		return -1
	case leftText > rightText:
		return 1
	default:
		return 0
	}
}

func ToSlice(value any) ([]any, bool) {
	switch typed := value.(type) {
	case []any:
		return typed, true
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			out[index] = rv.Index(index).Interface()
		}
		return out, true
	default:
		return nil, false
	}
}

func ToStringMap(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	}

	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return nil, false
	}

	out := make(map[string]any, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		out[iter.Key().String()] = iter.Value().Interface()
	}
	return out, true
}

func containsString(text, needle string) bool {
	return strings.Contains(text, needle)
}

func toFloat64(value any) (float64, bool) {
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

func normalizeComparable(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, child := range typed {
			out[key] = normalizeComparable(child)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, child := range typed {
			out[index] = normalizeComparable(child)
		}
		return out
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return value
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			out[iter.Key().String()] = normalizeComparable(iter.Value().Interface())
		}
		return out
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			out[index] = normalizeComparable(rv.Index(index).Interface())
		}
		return out
	default:
		return value
	}
}

func sortRank(value any) int {
	switch value.(type) {
	case bool:
		return 1
	}
	if _, ok := toFloat64(value); ok {
		return 2
	}
	switch value.(type) {
	case string:
		return 3
	default:
		return 4
	}
}

func canonicalText(value any) string {
	if data, err := json.Marshal(normalizeComparable(value)); err == nil {
		return string(data)
	}
	return reflect.TypeOf(value).String()
}
