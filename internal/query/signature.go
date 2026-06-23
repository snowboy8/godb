package query

import (
	"encoding/json"
	"strings"
)

func joinSignatures(name string, queries []Query) string {
	parts := make([]string, 0, len(queries))
	for _, q := range queries {
		parts = append(parts, q.String())
	}
	return name + "(" + strings.Join(parts, ",") + ")"
}

func fieldSignature(path, op, operand string) string {
	if operand == "" {
		return path + "." + op + "()"
	}
	return path + "." + op + "(" + operand + ")"
}

func describeValue(value any) string {
	if value == nil {
		return "null"
	}

	if text, ok := value.(string); ok {
		data, _ := json.Marshal(text)
		return string(data)
	}

	data, err := json.Marshal(normalizeComparable(value))
	if err == nil {
		return string(data)
	}
	return `"<unserializable>"`
}

type errString string

func (e errString) Error() string {
	return string(e)
}
