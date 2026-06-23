package core

import (
	"fmt"
	"sort"

	"godb/internal/query"
)

type Projection struct {
	Include []string
	Exclude []string
}

type AggregateOp string

const (
	AggregateCount AggregateOp = "count"
	AggregateSum   AggregateOp = "sum"
	AggregateMin   AggregateOp = "min"
	AggregateMax   AggregateOp = "max"
)

type AggregateField struct {
	Name string
	Op   AggregateOp
	Path string
}

type GroupByOptions struct {
	OrderByKeys []SortField
	Limit       int
	Offset      int
}

type AggregateValue struct {
	Name  string
	Op    AggregateOp
	Value any
}

type GroupResult struct {
	Key        Document
	Count      int
	Aggregates []AggregateValue
	Records    []Record
}

type GroupStats struct {
	GroupCount int
	Matched    int
	Returned   int
}

type compiledProjection struct {
	include []compiledDocumentPath
	exclude map[string]struct{}
}

type compiledAggregate struct {
	name string
	op   AggregateOp
	path compiledDocumentPath
}

func (t *Table) Project(q query.Query, projection Projection, opts SearchOptions) []Record {
	records := t.SearchWithOptions(q, opts)
	compiled, err := compileProjection(projection)
	if err != nil {
		return nil
	}
	return applyProjection(records, compiled)
}

func (db *DB) Project(q query.Query, projection Projection, opts SearchOptions) []Record {
	return db.defaultTableHandle().Project(q, projection, opts)
}

func (t *Table) Distinct(path string, q query.Query, opts SearchOptions) []any {
	records := t.SearchWithOptions(q, opts)
	compiled, err := compileDocumentPath(path)
	if err != nil {
		return nil
	}

	out := make([]any, 0)
	seen := make(map[string]struct{})
	for _, record := range records {
		value, ok := lookupCompiledPath(record.Doc, compiled)
		if !ok {
			continue
		}
		key := canonicalValueKey(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cloneValue(value))
	}
	return out
}

func (db *DB) Distinct(path string, q query.Query, opts SearchOptions) []any {
	return db.defaultTableHandle().Distinct(path, q, opts)
}

func (t *Table) GroupBy(groupPaths []string, q query.Query, aggregates []AggregateField, opts GroupByOptions) ([]GroupResult, GroupStats, error) {
	if t.err != nil {
		return nil, GroupStats{}, t.err
	}
	if q.Err() != nil {
		return nil, GroupStats{}, badQueryError(q.Err())
	}

	keys, err := compileProjectionPaths(groupPaths)
	if err != nil {
		return nil, GroupStats{}, err
	}
	compiledAggregates, err := compileAggregates(aggregates)
	if err != nil {
		return nil, GroupStats{}, err
	}
	if err := validateGroupOptions(opts); err != nil {
		return nil, GroupStats{}, err
	}

	records := t.Search(q)
	groupMap := make(map[string]*groupAccumulator)
	order := make([]string, 0)

	for _, record := range records {
		keyDoc := buildGroupKey(record.Doc, keys)
		keySignature := canonicalValueKey(keyDoc)
		group, ok := groupMap[keySignature]
		if !ok {
			group = newGroupAccumulator(keyDoc, compiledAggregates)
			groupMap[keySignature] = group
			order = append(order, keySignature)
		}
		group.accept(record)
	}

	results := make([]GroupResult, 0, len(order))
	for _, signature := range order {
		results = append(results, groupMap[signature].result())
	}

	if len(opts.OrderByKeys) > 0 {
		sortGroups(results, opts.OrderByKeys)
	}

	windowed := applyGroupWindow(results, opts.Offset, opts.Limit)
	stats := GroupStats{
		GroupCount: len(results),
		Matched:    len(records),
		Returned:   len(windowed),
	}
	return windowed, stats, nil
}

func (db *DB) GroupBy(groupPaths []string, q query.Query, aggregates []AggregateField, opts GroupByOptions) ([]GroupResult, GroupStats, error) {
	return db.defaultTableHandle().GroupBy(groupPaths, q, aggregates, opts)
}

func compileProjection(projection Projection) (compiledProjection, error) {
	out := compiledProjection{
		exclude: make(map[string]struct{}, len(projection.Exclude)),
	}
	var err error
	out.include, err = compileProjectionPaths(projection.Include)
	if err != nil {
		return compiledProjection{}, err
	}
	for _, path := range projection.Exclude {
		if _, err := compileDocumentPath(path); err != nil {
			return compiledProjection{}, err
		}
		out.exclude[path] = struct{}{}
	}
	return out, nil
}

func compileProjectionPaths(paths []string) ([]compiledDocumentPath, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out := make([]compiledDocumentPath, len(paths))
	for index, raw := range paths {
		compiled, err := compileDocumentPath(raw)
		if err != nil {
			return nil, err
		}
		out[index] = compiled
	}
	return out, nil
}

func applyProjection(records []Record, projection compiledProjection) []Record {
	if len(records) == 0 {
		return nil
	}
	out := make([]Record, len(records))
	for index, record := range records {
		doc := projectDocument(record.Doc, projection)
		out[index] = Record{
			ID:  record.ID,
			Doc: doc,
		}
	}
	return out
}

func projectDocument(doc Document, projection compiledProjection) Document {
	if len(projection.include) == 0 && len(projection.exclude) == 0 {
		return cloneDocument(doc)
	}

	var out Document
	if len(projection.include) > 0 {
		out = make(Document)
		for _, path := range projection.include {
			value, ok := lookupCompiledPath(doc, path)
			if !ok {
				continue
			}
			assignProjectedValue(out, path, value)
		}
	} else {
		out = cloneDocument(doc)
	}

	for path := range projection.exclude {
		removePath(out, path)
	}
	return out
}

func removePath(doc Document, raw string) {
	compiled, err := compileDocumentPath(raw)
	if err != nil {
		return
	}
	removeByParts(map[string]any(doc), compiled.path.Parts())
}

func removeByParts(current map[string]any, parts []string) {
	if len(parts) == 0 {
		return
	}
	head := parts[0]
	if len(parts) == 1 {
		delete(current, head)
		return
	}
	next, ok := current[head]
	if !ok {
		return
	}
	child, ok := next.(map[string]any)
	if !ok {
		return
	}
	removeByParts(child, parts[1:])
	if len(child) == 0 {
		delete(current, head)
	}
}

func validateGroupOptions(opts GroupByOptions) error {
	for _, field := range opts.OrderByKeys {
		if _, err := query.CompilePath(field.Path); err != nil {
			return fmt.Errorf("%w: invalid group sort path %q", ErrBadQuery, field.Path)
		}
	}
	return nil
}

func compileAggregates(fields []AggregateField) ([]compiledAggregate, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	out := make([]compiledAggregate, len(fields))
	for index, field := range fields {
		if field.Name == "" {
			return nil, fmt.Errorf("%w: aggregate name is required", ErrBadQuery)
		}
		if field.Op != AggregateCount && field.Op != AggregateSum && field.Op != AggregateMin && field.Op != AggregateMax {
			return nil, fmt.Errorf("%w: unsupported aggregate op %q", ErrBadQuery, field.Op)
		}
		compiled := compiledAggregate{
			name: field.Name,
			op:   field.Op,
		}
		if field.Op != AggregateCount {
			path, err := compileDocumentPath(field.Path)
			if err != nil {
				return nil, err
			}
			compiled.path = path
		}
		out[index] = compiled
	}
	return out, nil
}

func buildGroupKey(doc Document, paths []compiledDocumentPath) Document {
	if len(paths) == 0 {
		return Document{}
	}
	key := make(Document)
	for _, path := range paths {
		value, ok := lookupCompiledPath(doc, path)
		if !ok {
			continue
		}
		assignProjectedValue(key, path, value)
	}
	return key
}

type groupAccumulator struct {
	key        Document
	count      int
	records    []Record
	aggregates []aggregateAccumulator
}

type aggregateAccumulator struct {
	spec  compiledAggregate
	value any
	set   bool
}

func newGroupAccumulator(key Document, specs []compiledAggregate) *groupAccumulator {
	acc := &groupAccumulator{
		key:     cloneDocument(key),
		records: make([]Record, 0),
	}
	if len(specs) > 0 {
		acc.aggregates = make([]aggregateAccumulator, len(specs))
		for index, spec := range specs {
			acc.aggregates[index].spec = spec
		}
	}
	return acc
}

func (g *groupAccumulator) accept(record Record) {
	g.count++
	g.records = append(g.records, Record{
		ID:  record.ID,
		Doc: cloneDocument(record.Doc),
	})
	for index := range g.aggregates {
		g.aggregates[index].accept(record.Doc)
	}
}

func (g *groupAccumulator) result() GroupResult {
	out := GroupResult{
		Key:     cloneDocument(g.key),
		Count:   g.count,
		Records: cloneRecords(g.records),
	}
	if len(g.aggregates) > 0 {
		out.Aggregates = make([]AggregateValue, len(g.aggregates))
		for index, aggregate := range g.aggregates {
			out.Aggregates[index] = AggregateValue{
				Name:  aggregate.spec.name,
				Op:    aggregate.spec.op,
				Value: cloneValue(aggregate.value),
			}
		}
	}
	return out
}

func (a *aggregateAccumulator) accept(doc Document) {
	switch a.spec.op {
	case AggregateCount:
		if !a.set {
			a.value = 0
			a.set = true
		}
		a.value = a.value.(int) + 1
	case AggregateSum:
		value, ok := lookupCompiledPath(doc, a.spec.path)
		if !ok {
			return
		}
		number, ok := queryValueToFloat(value)
		if !ok {
			return
		}
		if !a.set {
			a.value = number
			a.set = true
			return
		}
		a.value = a.value.(float64) + number
	case AggregateMin:
		value, ok := lookupCompiledPath(doc, a.spec.path)
		if !ok {
			return
		}
		if !a.set || query.CompareForSort(value, a.value) < 0 {
			a.value = cloneValue(value)
			a.set = true
		}
	case AggregateMax:
		value, ok := lookupCompiledPath(doc, a.spec.path)
		if !ok {
			return
		}
		if !a.set || query.CompareForSort(value, a.value) > 0 {
			a.value = cloneValue(value)
			a.set = true
		}
	}
}

func sortGroups(groups []GroupResult, order []SortField) {
	type compiledSortField struct {
		path compiledDocumentPath
		desc bool
	}

	compiled := make([]compiledSortField, 0, len(order))
	for _, field := range order {
		path, err := compileDocumentPath(field.Path)
		if err != nil {
			continue
		}
		compiled = append(compiled, compiledSortField{path: path, desc: field.Desc})
	}
	if len(compiled) == 0 {
		return
	}

	sort.SliceStable(groups, func(i, j int) bool {
		for _, field := range compiled {
			left, leftOK := lookupCompiledPath(groups[i].Key, field.path)
			right, rightOK := lookupCompiledPath(groups[j].Key, field.path)
			ordering := compareSortableValues(left, leftOK, right, rightOK)
			if ordering == 0 {
				continue
			}
			if field.desc {
				return ordering > 0
			}
			return ordering < 0
		}
		return canonicalValueKey(groups[i].Key) < canonicalValueKey(groups[j].Key)
	})
}

func applyGroupWindow(groups []GroupResult, offset, limit int) []GroupResult {
	if offset < 0 {
		offset = 0
	}
	if limit < 0 {
		limit = 0
	}
	if offset >= len(groups) {
		return nil
	}
	if offset > 0 {
		groups = groups[offset:]
	}
	if limit > 0 && limit < len(groups) {
		groups = groups[:limit]
	}
	return cloneGroups(groups)
}

func cloneGroups(groups []GroupResult) []GroupResult {
	if len(groups) == 0 {
		return nil
	}
	out := make([]GroupResult, len(groups))
	for index, group := range groups {
		out[index] = GroupResult{
			Key:     cloneDocument(group.Key),
			Count:   group.Count,
			Records: cloneRecords(group.Records),
		}
		if len(group.Aggregates) > 0 {
			out[index].Aggregates = make([]AggregateValue, len(group.Aggregates))
			for idx, aggregate := range group.Aggregates {
				out[index].Aggregates[idx] = AggregateValue{
					Name:  aggregate.Name,
					Op:    aggregate.Op,
					Value: cloneValue(aggregate.Value),
				}
			}
		}
	}
	return out
}
