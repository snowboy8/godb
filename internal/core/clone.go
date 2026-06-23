package core

import "reflect"

func cloneDocument(doc Document) Document {
	if doc == nil {
		return nil
	}
	out := make(Document, len(doc))
	for key, value := range doc {
		out[key] = cloneValue(value)
	}
	return out
}

func cloneValue(value any) any {
	if value == nil {
		return nil
	}

	switch typed := value.(type) {
	case Document:
		return cloneDocument(typed)
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, child := range typed {
			out[key] = cloneValue(child)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, child := range typed {
			out[index] = cloneValue(child)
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
			out[iter.Key().String()] = cloneValue(iter.Value().Interface())
		}
		return out
	case reflect.Slice, reflect.Array:
		length := rv.Len()
		out := make([]any, length)
		for index := 0; index < length; index++ {
			out[index] = cloneValue(rv.Index(index).Interface())
		}
		return out
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return cloneValue(rv.Elem().Interface())
	default:
		return value
	}
}

func cloneSet(set Set) Set {
	if set == nil {
		return nil
	}
	out := make(Set, len(set))
	for key, value := range set {
		out[key] = cloneValue(value)
	}
	return out
}

func cloneTableData(table *tableData) *tableData {
	if table == nil {
		return nil
	}
	out := &tableData{
		NextID:  table.NextID,
		Records: make(map[DocID]Document, len(table.Records)),
	}
	for id, doc := range table.Records {
		out.Records[id] = cloneDocument(doc)
	}
	return out
}

func cloneTables(tables map[string]*tableData) map[string]*tableData {
	out := make(map[string]*tableData, len(tables))
	for name, table := range tables {
		out[name] = cloneTableData(table)
	}
	return out
}
