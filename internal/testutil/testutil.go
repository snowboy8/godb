package testutil

import "testing"

import godb "godb"

func MustInsert(t *testing.T, table *godb.Table, doc godb.Document) godb.DocID {
	t.Helper()

	id, err := table.Insert(doc)
	if err != nil {
		t.Fatalf("insert failed: %v", err)
	}
	return id
}

func AssertRecordIDs(t *testing.T, records []godb.Record, want ...godb.DocID) {
	t.Helper()

	got := make([]godb.DocID, len(records))
	for index, record := range records {
		got[index] = record.ID
	}

	if len(got) != len(want) {
		t.Fatalf("unexpected ids: got %v want %v", got, want)
	}
	for index := range got {
		if got[index] != want[index] {
			t.Fatalf("unexpected ids: got %v want %v", got, want)
		}
	}
}
