package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
)

type JSONFileStorage struct {
	mu      sync.Mutex
	path    string
	options JSONFileOptions
	closed  bool
}

func NewJSONFileStorage(path string) *JSONFileStorage {
	return NewJSONFileStorageWithOptions(path, DefaultJSONFileOptions())
}

func NewJSONFileStorageWithOptions(path string, options JSONFileOptions) *JSONFileStorage {
	return &JSONFileStorage{
		path:    path,
		options: options,
	}
}

func (s *JSONFileStorage) Load() (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, errClosed
	}

	data, missing, err := readFileOrEmpty(s.path)
	if err != nil {
		return nil, err
	}
	if missing {
		return &Snapshot{Tables: map[string]TableSnapshot{}}, nil
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return &Snapshot{Tables: map[string]TableSnapshot{}}, nil
	}

	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("decode %s: %w", s.path, err)
	}
	if snapshot.Tables == nil {
		snapshot.Tables = map[string]TableSnapshot{}
	}
	return cloneSnapshot(&snapshot), nil
}

func (s *JSONFileStorage) Save(snapshot *Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return errClosed
	}

	if err := ensureParentDir(s.path, s.options.CreateDirs); err != nil {
		return err
	}

	payload, err := encodeSnapshot(snapshot, s.options)
	if err != nil {
		return err
	}

	if s.options.AtomicWrite {
		return writeFileAtomic(s.path, payload)
	}
	return writeFileDirect(s.path, payload)
}

func (s *JSONFileStorage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
	return nil
}

func encodeSnapshot(snapshot *Snapshot, options JSONFileOptions) ([]byte, error) {
	if snapshot == nil {
		snapshot = &Snapshot{Tables: map[string]TableSnapshot{}}
	}
	clone := cloneSnapshot(snapshot)
	if clone.Tables == nil {
		clone.Tables = map[string]TableSnapshot{}
	}

	var (
		data []byte
		err  error
	)
	if options.Indent != "" {
		data, err = json.MarshalIndent(clone, options.Prefix, options.Indent)
	} else {
		data, err = json.Marshal(clone)
	}
	if err != nil {
		return nil, err
	}
	if options.TrailingNewline {
		data = append(data, '\n')
	}
	return data, nil
}

func cloneSnapshot(snapshot *Snapshot) *Snapshot {
	if snapshot == nil {
		return &Snapshot{Tables: map[string]TableSnapshot{}}
	}

	out := &Snapshot{
		Tables: make(map[string]TableSnapshot, len(snapshot.Tables)),
	}

	for name, table := range snapshot.Tables {
		records := make(map[string]map[string]any, len(table.Records))
		for id, doc := range table.Records {
			records[id] = cloneMap(doc)
		}
		out.Tables[name] = TableSnapshot{
			NextID:  table.NextID,
			Records: records,
		}
	}

	return out
}

func cloneMap(doc map[string]any) map[string]any {
	if doc == nil {
		return nil
	}

	out := make(map[string]any, len(doc))
	for key, value := range doc {
		out[key] = cloneStorageValue(value)
	}
	return out
}

func cloneStorageValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case map[string]any:
		return cloneMap(typed)
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = cloneStorageValue(item)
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
			out[iter.Key().String()] = cloneStorageValue(iter.Value().Interface())
		}
		return out
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			out[index] = cloneStorageValue(rv.Index(index).Interface())
		}
		return out
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return cloneStorageValue(rv.Elem().Interface())
	default:
		return value
	}
}
