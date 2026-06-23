package core

import (
	"fmt"
	"sort"
	"strconv"

	"godb/internal/query"
	"godb/internal/storage"
)

type ChangeKind string

const (
	ChangeAdded    ChangeKind = "added"
	ChangeRemoved  ChangeKind = "removed"
	ChangeModified ChangeKind = "modified"
)

type ValueChange struct {
	Kind  ChangeKind
	Path  string
	Left  any
	Right any
}

type DocumentDiff struct {
	Equal   bool
	Changes []ValueChange
}

type RecordChange struct {
	Kind ChangeKind
	ID   DocID
	Diff DocumentDiff
}

type TableDiff struct {
	Name              string
	Equal             bool
	LeftCount         int
	RightCount        int
	LeftNextID        DocID
	RightNextID       DocID
	Added             []DocID
	Removed           []DocID
	Modified          []RecordChange
	SchemaChanged     bool
	LeftHasSchema     bool
	RightHasSchema    bool
	ConstraintChanged bool
}

type SnapshotDiff struct {
	Equal         bool
	AddedTables   []string
	RemovedTables []string
	Modified      []TableDiff
}

type DiffOptions struct {
	IgnorePaths []string
}

func DiffDocuments(left, right Document, opts DiffOptions) DocumentDiff {
	ignore := compileIgnoreMatcher(opts.IgnorePaths)
	changes := diffDocumentMaps("", map[string]any(cloneDocument(left)), map[string]any(cloneDocument(right)), ignore)
	return DocumentDiff{
		Equal:   len(changes) == 0,
		Changes: changes,
	}
}

func (db *DB) DiffTable(name string, snapshot storage.TableSnapshot, opts DiffOptions) (TableDiff, error) {
	if err := validateTableName(name); err != nil {
		return TableDiff{}, err
	}

	right, err := importTableSnapshot(snapshot)
	if err != nil {
		return TableDiff{}, err
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return TableDiff{}, ErrClosed
	}

	left := db.tableForReadLocked(name)
	return diffTableData(name, left, right, opts), nil
}

func DiffTableSnapshots(name string, left, right storage.TableSnapshot, opts DiffOptions) (TableDiff, error) {
	leftData, err := importTableSnapshot(left)
	if err != nil {
		return TableDiff{}, err
	}
	rightData, err := importTableSnapshot(right)
	if err != nil {
		return TableDiff{}, err
	}
	return diffTableData(name, leftData, rightData, opts), nil
}

func (db *DB) DiffSnapshot(snapshot *storage.Snapshot, opts DiffOptions) (SnapshotDiff, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return SnapshotDiff{}, ErrClosed
	}

	left := db.snapshotLocked()
	return DiffSnapshots(left, snapshot, opts)
}

func DiffSnapshots(left, right *storage.Snapshot, opts DiffOptions) (SnapshotDiff, error) {
	leftTables, err := loadTables(left)
	if err != nil {
		return SnapshotDiff{}, err
	}
	rightTables, err := loadTables(right)
	if err != nil {
		return SnapshotDiff{}, err
	}

	diff := SnapshotDiff{}
	nameSet := make(map[string]struct{}, len(leftTables)+len(rightTables))
	for name := range leftTables {
		nameSet[name] = struct{}{}
	}
	for name := range rightTables {
		nameSet[name] = struct{}{}
	}

	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		leftTable := leftTables[name]
		rightTable := rightTables[name]
		switch {
		case leftTable == nil:
			diff.AddedTables = append(diff.AddedTables, name)
		case rightTable == nil:
			diff.RemovedTables = append(diff.RemovedTables, name)
		default:
			tableDiff := diffTableData(name, leftTable, rightTable, opts)
			if !tableDiff.Equal {
				diff.Modified = append(diff.Modified, tableDiff)
			}
		}
	}

	diff.Equal = len(diff.AddedTables) == 0 && len(diff.RemovedTables) == 0 && len(diff.Modified) == 0
	return diff, nil
}

func (db *DB) CompareTable(name string, other *DB, opts DiffOptions) (TableDiff, error) {
	if err := validateTableName(name); err != nil {
		return TableDiff{}, err
	}
	if other == nil {
		return TableDiff{}, fmt.Errorf("%w: nil comparison database", ErrBadDocument)
	}

	leftSnapshot, err := db.Snapshot()
	if err != nil {
		return TableDiff{}, err
	}
	rightSnapshot, err := other.Snapshot()
	if err != nil {
		return TableDiff{}, err
	}

	left := leftSnapshot.Tables[name]
	right := rightSnapshot.Tables[name]
	return DiffTableSnapshots(name, left, right, opts)
}

func (db *DB) Compare(other *DB, opts DiffOptions) (SnapshotDiff, error) {
	if other == nil {
		return SnapshotDiff{}, fmt.Errorf("%w: nil comparison database", ErrBadDocument)
	}
	left, err := db.Snapshot()
	if err != nil {
		return SnapshotDiff{}, err
	}
	right, err := other.Snapshot()
	if err != nil {
		return SnapshotDiff{}, err
	}
	return DiffSnapshots(left, right, opts)
}

func diffTableData(name string, left, right *tableData, opts DiffOptions) TableDiff {
	diff := TableDiff{
		Name: name,
	}

	if left != nil {
		diff.LeftCount = len(left.Records)
		diff.LeftNextID = left.NextID
	}
	if right != nil {
		diff.RightCount = len(right.Records)
		diff.RightNextID = right.NextID
	}

	idSet := make(map[DocID]struct{})
	if left != nil {
		for id := range left.Records {
			idSet[id] = struct{}{}
		}
	}
	if right != nil {
		for id := range right.Records {
			idSet[id] = struct{}{}
		}
	}

	ids := make([]DocID, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		leftDoc, leftOK := lookupTableDoc(left, id)
		rightDoc, rightOK := lookupTableDoc(right, id)
		switch {
		case !leftOK && rightOK:
			diff.Added = append(diff.Added, id)
		case leftOK && !rightOK:
			diff.Removed = append(diff.Removed, id)
		default:
			recordDiff := DiffDocuments(leftDoc, rightDoc, opts)
			if !recordDiff.Equal {
				diff.Modified = append(diff.Modified, RecordChange{
					Kind: ChangeModified,
					ID:   id,
					Diff: recordDiff,
				})
			}
		}
	}

	diff.Equal = len(diff.Added) == 0 &&
		len(diff.Removed) == 0 &&
		len(diff.Modified) == 0 &&
		diff.LeftNextID == diff.RightNextID &&
		!diff.SchemaChanged &&
		!diff.ConstraintChanged

	return diff
}

func lookupTableDoc(table *tableData, id DocID) (Document, bool) {
	if table == nil {
		return nil, false
	}
	doc, ok := table.Records[id]
	if !ok {
		return nil, false
	}
	return cloneDocument(doc), true
}

type ignoreMatcher struct {
	paths map[string]struct{}
}

func compileIgnoreMatcher(paths []string) ignoreMatcher {
	matcher := ignoreMatcher{paths: make(map[string]struct{}, len(paths))}
	for _, path := range paths {
		if _, err := query.CompilePath(path); err != nil {
			continue
		}
		matcher.paths[path] = struct{}{}
	}
	return matcher
}

func (m ignoreMatcher) Ignore(path string) bool {
	_, ok := m.paths[path]
	return ok
}

func diffDocumentMaps(prefix string, left, right map[string]any, ignore ignoreMatcher) []ValueChange {
	keySet := make(map[string]struct{}, len(left)+len(right))
	for key := range left {
		keySet[key] = struct{}{}
	}
	for key := range right {
		keySet[key] = struct{}{}
	}

	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	changes := make([]ValueChange, 0)
	for _, key := range keys {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		if ignore.Ignore(path) {
			continue
		}

		leftValue, leftOK := left[key]
		rightValue, rightOK := right[key]
		switch {
		case !leftOK && rightOK:
			changes = append(changes, ValueChange{Kind: ChangeAdded, Path: path, Right: cloneValue(rightValue)})
		case leftOK && !rightOK:
			changes = append(changes, ValueChange{Kind: ChangeRemoved, Path: path, Left: cloneValue(leftValue)})
		default:
			changes = append(changes, diffValues(path, leftValue, rightValue, ignore)...)
		}
	}
	return changes
}

func diffValues(path string, left, right any, ignore ignoreMatcher) []ValueChange {
	if deepEqual(left, right) {
		return nil
	}

	leftMap, leftMapOK := query.ToStringMap(left)
	rightMap, rightMapOK := query.ToStringMap(right)
	if leftMapOK && rightMapOK {
		return diffDocumentMaps(path, leftMap, rightMap, ignore)
	}

	leftItems, leftItemsOK := query.ToSlice(left)
	rightItems, rightItemsOK := query.ToSlice(right)
	if leftItemsOK && rightItemsOK {
		return diffSlices(path, leftItems, rightItems, ignore)
	}

	return []ValueChange{{
		Kind:  ChangeModified,
		Path:  path,
		Left:  cloneValue(left),
		Right: cloneValue(right),
	}}
}

func diffSlices(path string, left, right []any, ignore ignoreMatcher) []ValueChange {
	maxLen := len(left)
	if len(right) > maxLen {
		maxLen = len(right)
	}

	changes := make([]ValueChange, 0)
	for index := 0; index < maxLen; index++ {
		itemPath := fmt.Sprintf("%s[%d]", path, index)
		if ignore.Ignore(itemPath) {
			continue
		}
		switch {
		case index >= len(left):
			changes = append(changes, ValueChange{Kind: ChangeAdded, Path: itemPath, Right: cloneValue(right[index])})
		case index >= len(right):
			changes = append(changes, ValueChange{Kind: ChangeRemoved, Path: itemPath, Left: cloneValue(left[index])})
		default:
			changes = append(changes, diffValues(itemPath, left[index], right[index], ignore)...)
		}
	}
	return changes
}

func (db *DB) DiffRecord(table string, id DocID, other Document, opts DiffOptions) (DocumentDiff, error) {
	if err := validateTableName(table); err != nil {
		return DocumentDiff{}, err
	}

	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return DocumentDiff{}, ErrClosed
	}

	t := db.tableForReadLocked(table)
	if t == nil {
		return DocumentDiff{}, ErrNotFound
	}
	doc, ok := t.Records[id]
	if !ok {
		return DocumentDiff{}, ErrNotFound
	}
	return DiffDocuments(doc, other, opts), nil
}

func (db *DB) DiffRecordByID(id DocID, other Document, opts DiffOptions) (DocumentDiff, error) {
	return db.DiffRecord(db.defaultTable, id, other, opts)
}

func FormatSnapshotDiff(diff SnapshotDiff) string {
	if diff.Equal {
		return "no changes"
	}

	lines := make([]string, 0)
	for _, name := range diff.AddedTables {
		lines = append(lines, "+ table "+name)
	}
	for _, name := range diff.RemovedTables {
		lines = append(lines, "- table "+name)
	}
	for _, table := range diff.Modified {
		lines = append(lines, formatTableDiff(table)...)
	}
	return joinLines(lines)
}

func formatTableDiff(diff TableDiff) []string {
	lines := []string{fmt.Sprintf("~ table %s", diff.Name)}
	if diff.LeftNextID != diff.RightNextID {
		lines = append(lines, fmt.Sprintf("  next_id: %d -> %d", diff.LeftNextID, diff.RightNextID))
	}
	for _, id := range diff.Added {
		lines = append(lines, "  + record "+strconv.FormatInt(int64(id), 10))
	}
	for _, id := range diff.Removed {
		lines = append(lines, "  - record "+strconv.FormatInt(int64(id), 10))
	}
	for _, change := range diff.Modified {
		lines = append(lines, "  ~ record "+strconv.FormatInt(int64(change.ID), 10))
		for _, fieldChange := range change.Diff.Changes {
			lines = append(lines, "    "+formatValueChange(fieldChange))
		}
	}
	return lines
}

func formatValueChange(change ValueChange) string {
	switch change.Kind {
	case ChangeAdded:
		return fmt.Sprintf("+ %s = %s", change.Path, canonicalValueKey(change.Right))
	case ChangeRemoved:
		return fmt.Sprintf("- %s = %s", change.Path, canonicalValueKey(change.Left))
	default:
		return fmt.Sprintf("~ %s: %s -> %s", change.Path, canonicalValueKey(change.Left), canonicalValueKey(change.Right))
	}
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	out := lines[0]
	for _, line := range lines[1:] {
		out += "\n" + line
	}
	return out
}
