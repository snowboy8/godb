package godb_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	godb "godb"
	"godb/internal/testutil"
)

func TestMemoryCRUD(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	id1, err := db.Insert(godb.Document{"name": "Ada", "age": 36})
	if err != nil {
		t.Fatalf("insert 1 failed: %v", err)
	}
	id2, err := db.Insert(godb.Document{"name": "Linus", "age": 54})
	if err != nil {
		t.Fatalf("insert 2 failed: %v", err)
	}

	if id1 != 1 || id2 != 2 {
		t.Fatalf("unexpected ids: %d %d", id1, id2)
	}

	record, ok := db.GetByID(id1)
	if !ok {
		t.Fatal("expected record")
	}
	if record.Doc["name"] != "Ada" {
		t.Fatalf("unexpected doc: %+v", record.Doc)
	}

	all := db.All()
	testutil.AssertRecordIDs(t, all, id1, id2)

	got, ok := db.Get(godb.Where("name").Eq("Linus"))
	if !ok || got.ID != id2 {
		t.Fatalf("get returned %+v %v", got, ok)
	}

	updated, err := db.Update(godb.Set{"active": true}, godb.Where("age").Gte(40))
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if !reflect.DeepEqual(updated, []godb.DocID{id2}) {
		t.Fatalf("unexpected updated ids: %v", updated)
	}

	removed, err := db.Remove(godb.Where("name").Eq("Ada"))
	if err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if !reflect.DeepEqual(removed, []godb.DocID{id1}) {
		t.Fatalf("unexpected removed ids: %v", removed)
	}

	if err := db.Truncate(); err != nil {
		t.Fatalf("truncate failed: %v", err)
	}
	if got := db.All(); len(got) != 0 {
		t.Fatalf("expected empty table, got %v", got)
	}
}

func TestInsertManyAndStableOrdering(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	ids, err := db.InsertMany([]godb.Document{
		{"name": "c"},
		{"name": "a"},
		{"name": "b"},
	})
	if err != nil {
		t.Fatalf("insert many failed: %v", err)
	}

	if !reflect.DeepEqual(ids, []godb.DocID{1, 2, 3}) {
		t.Fatalf("unexpected ids: %v", ids)
	}

	all := db.All()
	testutil.AssertRecordIDs(t, all, 1, 2, 3)
}

func TestDocumentCopiesProtectInternalState(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	original := godb.Document{
		"name": "Ada",
		"tags": []any{"math"},
		"profile": map[string]any{
			"city": "London",
		},
	}
	id, err := db.Insert(original)
	if err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	original["name"] = "Changed"
	originalTags := original["tags"].([]any)
	originalTags[0] = "changed"
	originalProfile := original["profile"].(map[string]any)
	originalProfile["city"] = "Paris"

	record, ok := db.GetByID(id)
	if !ok {
		t.Fatal("expected record")
	}

	if record.Doc["name"] != "Ada" {
		t.Fatalf("stored name mutated: %+v", record.Doc)
	}
	if record.Doc["tags"].([]any)[0] != "math" {
		t.Fatalf("stored tags mutated: %+v", record.Doc)
	}
	if record.Doc["profile"].(map[string]any)["city"] != "London" {
		t.Fatalf("stored profile mutated: %+v", record.Doc)
	}

	record.Doc["name"] = "Mutated"
	record.Doc["profile"].(map[string]any)["city"] = "Berlin"

	record2, ok := db.GetByID(id)
	if !ok {
		t.Fatal("expected record")
	}
	if record2.Doc["name"] != "Ada" {
		t.Fatalf("db state leaked through returned copy: %+v", record2.Doc)
	}
	if record2.Doc["profile"].(map[string]any)["city"] != "London" {
		t.Fatalf("db nested state leaked through returned copy: %+v", record2.Doc)
	}
}

func TestQueries(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	docs := []godb.Document{
		{
			"name":    "Ada",
			"age":     36,
			"active":  true,
			"profile": map[string]any{"name": "Ada Lovelace"},
			"tags":    []any{"math", "logic"},
			"items": []any{
				map[string]any{"kind": "book", "price": 12},
				map[string]any{"kind": "pen", "price": 3},
			},
		},
		{
			"name":   "Linus",
			"age":    54.0,
			"active": false,
			"tags":   []any{"kernel"},
			"items": []any{
				map[string]any{"kind": "keyboard", "price": 100},
			},
		},
		{
			"name": "Grace",
			"age":  85,
			"misc": nil,
		},
	}
	if _, err := db.InsertMany(docs); err != nil {
		t.Fatalf("insert many failed: %v", err)
	}

	cases := []struct {
		name string
		q    godb.Query
		want []godb.DocID
	}{
		{"eq", godb.Where("name").Eq("Ada"), []godb.DocID{1}},
		{"ne", godb.Where("name").Ne("Ada"), []godb.DocID{2, 3}},
		{"gt", godb.Where("age").Gt(40), []godb.DocID{2, 3}},
		{"gte", godb.Where("age").Gte(54), []godb.DocID{2, 3}},
		{"lt", godb.Where("age").Lt(40), []godb.DocID{1}},
		{"lte", godb.Where("age").Lte(36), []godb.DocID{1}},
		{"nested", godb.Where("profile.name").Eq("Ada Lovelace"), []godb.DocID{1}},
		{"exists", godb.Where("profile").Exists(), []godb.DocID{1}},
		{"missing-not-nil", godb.Where("misc").Eq(nil), []godb.DocID{3}},
		{"contains-string", godb.Where("name").Contains("rac"), []godb.DocID{3}},
		{"contains-array", godb.Where("tags").Contains("kernel"), []godb.DocID{2}},
		{"matches", godb.Where("name").Matches("^A"), []godb.DocID{1}},
		{"and", godb.And(godb.Where("active").Eq(true), godb.Where("age").Gte(30)), []godb.DocID{1}},
		{"or", godb.Or(godb.Where("name").Eq("Ada"), godb.Where("name").Eq("Grace")), []godb.DocID{1, 3}},
		{"not", godb.Not(godb.Where("active").Eq(true)), []godb.DocID{2, 3}},
		{"any", godb.Where("items").Any(godb.Where("price").Gt(50)), []godb.DocID{2}},
		{"empty-and", godb.And(), []godb.DocID{1, 2, 3}},
		{"empty-or", godb.Or(), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := db.Search(tc.q)
			testutil.AssertRecordIDs(t, got, tc.want...)
		})
	}

	if got := db.Search(godb.Where("active").Gt(false)); len(got) != 0 {
		t.Fatalf("bool comparison should not match, got %v", got)
	}
	if got := db.Search(godb.Where("name").Gt(10)); len(got) != 0 {
		t.Fatalf("type mismatch should not match, got %v", got)
	}
}

func TestInvalidRegexIsQueryErrorOnWrite(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	if _, err := db.Insert(godb.Document{"name": "Ada"}); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	_, err := db.Update(godb.Set{"active": true}, godb.Where("name").Matches("["))
	if !errors.Is(err, godb.ErrBadQuery) {
		t.Fatalf("expected ErrBadQuery, got %v", err)
	}
}

func TestUpdateDeleteFieldAndUpsert(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	if _, err := db.Insert(godb.Document{"name": "Ada", "obsolete": true}); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	ids, err := db.Update(godb.Set{"obsolete": godb.DeleteField, "active": true}, godb.Where("name").Eq("Ada"))
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if !reflect.DeepEqual(ids, []godb.DocID{1}) {
		t.Fatalf("unexpected ids: %v", ids)
	}

	record, ok := db.GetByID(1)
	if !ok {
		t.Fatal("missing record")
	}
	if _, exists := record.Doc["obsolete"]; exists {
		t.Fatalf("obsolete field should be deleted: %+v", record.Doc)
	}
	if record.Doc["active"] != true {
		t.Fatalf("active field missing: %+v", record.Doc)
	}

	id, inserted, err := db.Upsert(godb.Document{"name": "Ada", "active": false}, godb.Where("name").Eq("Ada"))
	if err != nil {
		t.Fatalf("upsert update failed: %v", err)
	}
	if inserted || id != 1 {
		t.Fatalf("expected update path, got id=%d inserted=%v", id, inserted)
	}

	id, inserted, err = db.Upsert(godb.Document{"name": "Grace"}, godb.Where("name").Eq("Grace"))
	if err != nil {
		t.Fatalf("upsert insert failed: %v", err)
	}
	if !inserted || id != 2 {
		t.Fatalf("expected insert path, got id=%d inserted=%v", id, inserted)
	}
}

func TestTableIsolationAndDefaultTableBehavior(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	users := db.Table("users")
	if users.Err() != nil {
		t.Fatalf("users table error: %v", users.Err())
	}
	orders := db.Table("orders")
	if orders.Err() != nil {
		t.Fatalf("orders table error: %v", orders.Err())
	}

	userID := testutil.MustInsert(t, users, godb.Document{"name": "Ada"})
	orderID := testutil.MustInsert(t, orders, godb.Document{"number": "A-1"})
	defaultID, err := db.Insert(godb.Document{"kind": "default"})
	if err != nil {
		t.Fatalf("default insert failed: %v", err)
	}
	if userID != 1 || orderID != 1 || defaultID != 1 {
		t.Fatalf("each table should have its own id space, got user=%d order=%d default=%d", userID, orderID, defaultID)
	}

	if orders.Contains(godb.Where("name").Eq("Ada")) {
		t.Fatal("tables should be isolated")
	}
	if users.Contains(godb.Where("number").Eq("A-1")) {
		t.Fatal("tables should be isolated")
	}
	if _, ok := db.GetByID(defaultID); !ok {
		t.Fatal("default table should be readable via db")
	}

	tables := db.Tables()
	if !reflect.DeepEqual(tables, []string{"_default", "orders", "users"}) {
		t.Fatalf("unexpected table list: %v", tables)
	}

	if err := db.DropTable("_default"); err != nil {
		t.Fatalf("drop default failed: %v", err)
	}
	if _, err := db.Insert(godb.Document{"kind": "recreated"}); err != nil {
		t.Fatalf("recreate default insert failed: %v", err)
	}
}

func TestInvalidTableName(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	cases := []string{"", "a/b", "a\\b"}
	for _, name := range cases {
		table := db.Table(name)
		if !errors.Is(table.Err(), godb.ErrInvalidTable) {
			t.Fatalf("expected invalid table for %q, got %v", name, table.Err())
		}
		if _, err := table.Insert(godb.Document{"x": 1}); !errors.Is(err, godb.ErrInvalidTable) {
			t.Fatalf("expected insert invalid table for %q, got %v", name, err)
		}
	}
}

func TestRemoveByIDAndClosedErrors(t *testing.T) {
	db := godb.OpenMemory()

	if err := db.RemoveByID(1); !errors.Is(err, godb.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	if _, err := db.Insert(godb.Document{"name": "Ada"}); err != nil {
		t.Fatalf("insert failed: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}

	if _, err := db.Insert(godb.Document{"name": "Grace"}); !errors.Is(err, godb.ErrClosed) {
		t.Fatalf("expected ErrClosed after close, got %v", err)
	}
	if err := db.UpdateByID(1, godb.Set{"x": 1}); !errors.Is(err, godb.ErrClosed) {
		t.Fatalf("expected ErrClosed on update by id, got %v", err)
	}
}

func TestJSONFilePersistenceAndRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "db.json")

	db, err := godb.OpenFile(path)
	if err != nil {
		t.Fatalf("open file failed: %v", err)
	}

	if _, err := db.Insert(godb.Document{"name": "Ada", "age": 36}); err != nil {
		t.Fatalf("insert failed: %v", err)
	}
	if err := db.Flush(); err != nil {
		t.Fatalf("flush failed: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file failed: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "\"tables\"") || !strings.Contains(text, "\"Ada\"") {
		t.Fatalf("unexpected file contents: %s", text)
	}

	db2, err := godb.OpenFile(path)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = db2.Close() }()

	record, ok := db2.GetByID(1)
	if !ok || record.Doc["name"] != "Ada" {
		t.Fatalf("reloaded wrong record: %+v %v", record, ok)
	}
}

func TestCorruptJSONReturnsStorageError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatalf("write corrupt file failed: %v", err)
	}

	_, err := godb.OpenFile(path)
	if !errors.Is(err, godb.ErrStorage) {
		t.Fatalf("expected ErrStorage, got %v", err)
	}
}

func TestConcurrentAccess(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	var writers sync.WaitGroup
	for worker := 0; worker < 20; worker++ {
		writers.Add(1)
		go func(worker int) {
			defer writers.Done()
			for index := 0; index < 25; index++ {
				if _, err := db.Insert(godb.Document{
					"worker": worker,
					"index":  index,
				}); err != nil {
					t.Errorf("insert failed: %v", err)
					return
				}
			}
		}(worker)
	}
	writers.Wait()

	if got := db.Count(godb.And()); got != 500 {
		t.Fatalf("unexpected count after concurrent inserts: %d", got)
	}

	var readers sync.WaitGroup
	for i := 0; i < 10; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for j := 0; j < 50; j++ {
				_ = db.Search(godb.Where("worker").Gte(0))
			}
		}()
	}

	var updaters sync.WaitGroup
	for i := 0; i < 5; i++ {
		updaters.Add(1)
		go func() {
			defer updaters.Done()
			if _, err := db.Update(godb.Set{"seen": true}, godb.Where("worker").Gte(0)); err != nil {
				t.Errorf("update failed: %v", err)
			}
		}()
	}

	readers.Wait()
	updaters.Wait()

	if !db.Contains(godb.Where("seen").Eq(true)) {
		t.Fatal("expected updated records")
	}
}

func TestSchemaValidationAndEnforcement(t *testing.T) {
	db := godb.OpenMemory(godb.WithSchemaEnforcement(true))
	defer func() { _ = db.Close() }()

	schema := godb.Schema{
		Fields: map[string]godb.FieldRule{
			"name": {
				Required: true,
				Types:    []godb.ValueType{godb.TypeString},
				HasMinLen: true,
				MinLen:   2,
			},
			"age": {
				Types:  []godb.ValueType{godb.TypeNumber},
				HasMin: true,
				Min:    0,
			},
			"role": {
				Types:      []godb.ValueType{godb.TypeString},
				HasDefault: true,
				Default:    "user",
				Enum:       []any{"user", "admin"},
			},
			"id_code": {
				Types:     []godb.ValueType{godb.TypeString},
				Immutable: true,
			},
		},
	}

	if err := db.SetSchema("users", schema); err != nil {
		t.Fatalf("set schema failed: %v", err)
	}

	users := db.Table("users")
	id := testutil.MustInsert(t, users, godb.Document{
		"name":    "Ada",
		"age":     36,
		"id_code": "U-1",
	})

	record, ok := users.GetByID(id)
	if !ok {
		t.Fatal("expected inserted record")
	}
	if record.Doc["role"] != "user" {
		t.Fatalf("expected default role, got %+v", record.Doc)
	}

	if _, err := users.Insert(godb.Document{"name": "A"}); !errors.Is(err, godb.ErrConstraint) {
		t.Fatalf("expected ErrConstraint, got %v", err)
	}
	if err := users.UpdateByID(id, godb.Set{"id_code": "U-2"}); !errors.Is(err, godb.ErrConstraint) {
		t.Fatalf("expected immutable field violation, got %v", err)
	}

	report := db.ValidateDocument("users", godb.Document{"name": "B", "age": -1})
	if report.Valid {
		t.Fatalf("expected validation errors, got %+v", report)
	}
}

func TestProjectionDistinctAndGroupBy(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	if _, err := db.InsertMany([]godb.Document{
		{"name": "Ada", "city": "London", "team": "math", "score": 10},
		{"name": "Grace", "city": "London", "team": "math", "score": 30},
		{"name": "Linus", "city": "Helsinki", "team": "systems", "score": 20},
	}); err != nil {
		t.Fatalf("insert many failed: %v", err)
	}

	projected := db.Project(
		godb.And(),
		godb.Projection{Include: []string{"name", "city"}},
		godb.SearchOptions{OrderBy: []godb.SortField{{Path: "name"}}},
	)
	if len(projected) != 3 {
		t.Fatalf("expected 3 projected records, got %d", len(projected))
	}
	if _, exists := projected[0].Doc["team"]; exists {
		t.Fatalf("unexpected projected field leakage: %+v", projected[0].Doc)
	}

	distinct := db.Distinct("city", godb.And(), godb.SearchOptions{OrderBy: []godb.SortField{{Path: "city"}}})
	if !reflect.DeepEqual(distinct, []any{"Helsinki", "London"}) {
		t.Fatalf("unexpected distinct values: %#v", distinct)
	}

	groups, stats, err := db.GroupBy(
		[]string{"team"},
		godb.And(),
		[]godb.AggregateField{
			{Name: "total_score", Op: godb.AggregateSum, Path: "score"},
			{Name: "max_score", Op: godb.AggregateMax, Path: "score"},
		},
		godb.GroupByOptions{
			OrderByKeys: []godb.SortField{{Path: "team"}},
		},
	)
	if err != nil {
		t.Fatalf("group by failed: %v", err)
	}
	if stats.GroupCount != 2 || stats.Matched != 3 || stats.Returned != 2 {
		t.Fatalf("unexpected group stats: %+v", stats)
	}
	if len(groups) != 2 {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	if groups[0].Count != 2 {
		t.Fatalf("unexpected first group count: %+v", groups[0])
	}
	if groups[0].Aggregates[0].Value != float64(40) {
		t.Fatalf("unexpected aggregate value: %+v", groups[0].Aggregates)
	}
}

func TestPatchOperations(t *testing.T) {
	db := godb.OpenMemory(godb.WithSchemaEnforcement(true))
	defer func() { _ = db.Close() }()

	if err := db.SetSchema("users", godb.Schema{
		Fields: map[string]godb.FieldRule{
			"profile": {
				Types: []godb.ValueType{godb.TypeObject},
			},
			"tags": {
				Types: []godb.ValueType{godb.TypeArray},
			},
			"score": {
				Types: []godb.ValueType{godb.TypeNumber},
			},
		},
		AllowUnknown: true,
	}); err != nil {
		t.Fatalf("set schema failed: %v", err)
	}

	users := db.Table("users")
	id := testutil.MustInsert(t, users, godb.Document{
		"profile": map[string]any{"name": "Ada"},
		"tags":    []any{"math"},
		"score":   10,
	})

	patch := godb.NewPatch().
		Set("profile.city", "Shanghai").
		Append("tags", "logic").
		Increment("score", 5).
		Merge("profile", map[string]any{"lang": "go"})

	if err := users.PatchByID(id, patch); err != nil {
		t.Fatalf("patch by id failed: %v", err)
	}

	record, ok := users.GetByID(id)
	if !ok {
		t.Fatal("expected record")
	}
	profile := map[string]any(record.Doc["profile"].(godb.Document))
	if profile["city"] != "Shanghai" || profile["lang"] != "go" {
		t.Fatalf("unexpected profile after patch: %+v", profile)
	}
	if record.Doc["score"] != float64(15) {
		t.Fatalf("unexpected score after patch: %+v", record.Doc)
	}

	tags := record.Doc["tags"].([]any)
	if !reflect.DeepEqual(tags, []any{"math", "logic"}) {
		t.Fatalf("unexpected tags after patch: %+v", tags)
	}

	err := users.PatchByID(id, godb.NewPatch().Append("profile.name", "bad"))
	if !errors.Is(err, godb.ErrPathConflict) {
		t.Fatalf("expected path conflict, got %v", err)
	}
}

func TestBatchPatchAndDiff(t *testing.T) {
	db := godb.OpenMemory()
	defer func() { _ = db.Close() }()

	ids, err := db.InsertMany([]godb.Document{
		{"name": "Ada", "score": 10, "tags": []any{"math"}},
		{"name": "Grace", "score": 20, "tags": []any{"logic"}},
	})
	if err != nil {
		t.Fatalf("insert many failed: %v", err)
	}

	batch := godb.NewBatch().
		Patch(godb.NewPatch().Increment("score", 3), godb.Where("score").Gte(10)).
		PatchByID(ids[0], godb.NewPatch().Append("tags", "history"))

	result, err := db.ApplyBatch(batch)
	if err != nil {
		t.Fatalf("apply batch failed: %v", err)
	}
	if len(result.Steps) != 2 {
		t.Fatalf("unexpected batch result: %+v", result)
	}

	record, ok := db.GetByID(ids[0])
	if !ok {
		t.Fatal("missing record")
	}
	if record.Doc["score"] != float64(13) {
		t.Fatalf("unexpected patched score: %+v", record.Doc)
	}

	diff := godb.DiffDocuments(
		godb.Document{"name": "Ada", "score": 10},
		record.Doc,
		godb.DiffOptions{},
	)
	if diff.Equal || len(diff.Changes) == 0 {
		t.Fatalf("expected document diff, got %+v", diff)
	}

	snapshot := &godb.Snapshot{
		Tables: map[string]godb.TableSnapshot{
			"_default": {
				NextID: 3,
				Records: map[string]map[string]any{
					"1": {"name": "Ada", "score": 10, "tags": []any{"math"}},
					"2": {"name": "Grace", "score": 20, "tags": []any{"logic"}},
				},
			},
		},
	}
	snapshotDiff, err := db.DiffSnapshot(snapshot, godb.DiffOptions{})
	if err != nil {
		t.Fatalf("diff snapshot failed: %v", err)
	}
	if snapshotDiff.Equal {
		t.Fatalf("expected snapshot diff, got %+v", snapshotDiff)
	}

	text := godb.FormatSnapshotDiff(snapshotDiff)
	if !strings.Contains(text, "~ table _default") {
		t.Fatalf("unexpected formatted diff: %s", text)
	}
}

func TestExplainAndRun(t *testing.T) {
	db := godb.OpenMemory(godb.WithQueryCache(true))
	defer func() { _ = db.Close() }()

	if _, err := db.InsertMany([]godb.Document{
		{"name": "Ada", "age": 36, "active": true},
		{"name": "Grace", "age": 85, "active": true},
		{"name": "Linus", "age": 54, "active": false},
	}); err != nil {
		t.Fatalf("insert many failed: %v", err)
	}

	plan := db.Explain(
		godb.And(
			godb.Where("active").Eq(true),
			godb.Where("age").Gte(30),
		),
		godb.SearchOptions{
			OrderBy:  []godb.SortField{{Path: "age", Desc: true}},
			Limit:    2,
			UseCache: true,
		},
	)

	if plan.PredicateCount == 0 || !plan.HasSort || !plan.HasWindow || !plan.CanUseCache {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	explained := db.ExplainAndRun(
		godb.Where("active").Eq(true),
		godb.SearchOptions{
			OrderBy: []godb.SortField{{Path: "age"}},
			Limit:   5,
		},
	)

	if explained.Stats.Returned != 2 {
		t.Fatalf("unexpected explain stats: %+v", explained.Stats)
	}
	if len(explained.Preview) != 2 {
		t.Fatalf("unexpected preview: %+v", explained.Preview)
	}

	report := godb.BuildPlanReport(plan)
	if report.Summary == "" || len(report.Plan.Predicates) != 0 && len(report.PredicateMap) == 0 {
		t.Fatalf("unexpected plan report: %+v", report)
	}

	text := godb.FormatPlan(plan)
	if !strings.Contains(text, "estimated_access") {
		t.Fatalf("unexpected plan text: %s", text)
	}
}

func TestSchemaDiff(t *testing.T) {
	left := godb.Schema{
		AllowUnknown: false,
		Fields: map[string]godb.FieldRule{
			"name": {Required: true, Types: []godb.ValueType{godb.TypeString}},
			"age":  {Types: []godb.ValueType{godb.TypeNumber}},
		},
	}
	right := godb.Schema{
		AllowUnknown: true,
		Fields: map[string]godb.FieldRule{
			"name":  {Required: true, Types: []godb.ValueType{godb.TypeString}},
			"email": {Types: []godb.ValueType{godb.TypeString}},
		},
	}

	diff := godb.DiffSchemas(left, right)
	if diff.Equal {
		t.Fatalf("expected schema diff, got %+v", diff)
	}
	text := godb.FormatSchemaDiff(diff)
	if !strings.Contains(text, "allow_unknown") || !strings.Contains(text, "+ field email") {
		t.Fatalf("unexpected schema diff text: %s", text)
	}
}
