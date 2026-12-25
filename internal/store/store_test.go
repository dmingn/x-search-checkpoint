package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

func TestLoad_newDatabase(t *testing.T) {
	// Arrange
	st := openStore(t, "")

	// Act
	doc, err := st.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Version != checkpoint.Version || len(doc.Conditions) != 0 {
		t.Fatalf("got %+v", doc)
	}
}

func TestOpen_importsJSONOnFirstCreate(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "checkpoints.json")
	original := []byte(`{"version":1,"conditions":[{"id":"a","query":"from:alice","since_time":100}]}`)
	if err := os.WriteFile(jsonPath, original, 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	st := openStoreAt(t, filepath.Join(dir, "checkpoints.db"), jsonPath)
	doc, err := st.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" {
		t.Fatalf("got %+v", doc.Conditions)
	}
	if doc.Conditions[0].SinceTime == nil || *doc.Conditions[0].SinceTime != 100 {
		t.Fatalf("since = %v", doc.Conditions[0].SinceTime)
	}
	if doc.Conditions[0].PreviousSinceTime != nil {
		t.Fatalf("previous = %d", *doc.Conditions[0].PreviousSinceTime)
	}
	data, readErr := os.ReadFile(jsonPath)
	if readErr != nil {
		t.Fatalf("unexpected error: %v", readErr)
	}
	if string(data) != string(original) {
		t.Fatalf("json changed: %s", data)
	}
}

func TestOpen_missingJSONLeavesDatabaseEmpty(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	st := openStoreAt(t, filepath.Join(dir, "checkpoints.db"), filepath.Join(dir, "checkpoints.json"))
	doc, err := st.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 0 {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestOpen_emptyJSONLeavesDatabaseEmpty(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "checkpoints.json")
	if err := os.WriteFile(jsonPath, nil, 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	st := openStoreAt(t, filepath.Join(dir, "checkpoints.db"), jsonPath)
	doc, err := st.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 0 {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestOpen_rejectsUnsupportedJSONVersion(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "checkpoints.json")
	if err := os.WriteFile(jsonPath, []byte(`{"version":2,"conditions":[]}`), 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	_, err := Open(filepath.Join(dir, "checkpoints.db"), jsonPath)

	// Assert
	if !errors.Is(err, checkpoint.ErrUnsupportedVersion) {
		t.Fatalf("got %v", err)
	}
}

func TestOpen_doesNotReimportAfterConditionsAreDeleted(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "checkpoints.db")
	jsonPath := filepath.Join(dir, "checkpoints.json")
	if err := os.WriteFile(jsonPath, []byte(`{"version":1,"conditions":[{"id":"a","query":"from:alice"}]}`), 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := openStoreAt(t, dbPath, jsonPath)
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Delete("a")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	reopened := openStoreAt(t, dbPath, jsonPath)
	doc, err := reopened.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 0 {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestUpdate_persistsAcrossReopen(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "checkpoints.db")
	st := openStoreAt(t, dbPath, "")
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	reopened := openStoreAt(t, dbPath, "")
	doc, err := reopened.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" || doc.Conditions[0].SinceTime != nil {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestUpdate_recordsPreviousOnExistingCheckpoint(t *testing.T) {
	// Arrange
	st := openStore(t, "")
	if err := st.Replace(checkpoint.Document{
		Version: checkpoint.Version,
		Conditions: []checkpoint.Condition{{
			ID:        "a",
			Query:     "from:alice",
			SinceTime: ptr(100),
		}},
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		return doc.SetSince("a", 200)
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	got := doc.Conditions[0]
	if got.SinceTime == nil || *got.SinceTime != 200 {
		t.Fatalf("since = %v", got.SinceTime)
	}
	if got.PreviousSinceTime == nil || *got.PreviousSinceTime != 100 {
		t.Fatalf("previous = %v", got.PreviousSinceTime)
	}
}

func TestUpdate_omitsPreviousAfterFirstCheckpoint(t *testing.T) {
	// Arrange
	st := openStore(t, "")
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		return doc.SetSince("a", 100)
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	got := doc.Conditions[0]
	if got.SinceTime == nil || *got.SinceTime != 100 {
		t.Fatalf("since = %v", got.SinceTime)
	}
	if got.PreviousSinceTime != nil {
		t.Fatalf("previous = %d", *got.PreviousSinceTime)
	}
}

func TestUpdate_keepsDatabaseWhenMutationFails(t *testing.T) {
	// Arrange
	st := openStore(t, "")
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		if addErr := doc.Add("b", "from:bob"); addErr != nil {
			return addErr
		}
		return errors.New("boom")
	})

	// Assert
	if err == nil {
		t.Fatal("expected error")
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestUpdate_keepsStoredOrder(t *testing.T) {
	// Arrange
	st := openStore(t, "")

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		if err := doc.Add("zoe", "from:zoe"); err != nil {
			return err
		}
		return doc.Add("amy", "from:amy")
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	if len(doc.Conditions) != 2 || doc.Conditions[0].ID != "zoe" || doc.Conditions[1].ID != "amy" {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestReplace_overwritesConditions(t *testing.T) {
	// Arrange
	st := openStore(t, "")
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := st.Replace(checkpoint.Document{
		Version: checkpoint.Version,
		Conditions: []checkpoint.Condition{{
			ID:    "b",
			Query: "from:bob",
		}},
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].ID != "b" {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestReplace_rejectsUnsupportedVersion(t *testing.T) {
	// Arrange
	st := openStore(t, "")
	if err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	err := st.Replace(checkpoint.Document{Version: 2, Conditions: []checkpoint.Condition{}})

	// Assert
	if !errors.Is(err, checkpoint.ErrUnsupportedVersion) {
		t.Fatalf("got %v", err)
	}
	doc, loadErr := st.Load()
	if loadErr != nil {
		t.Fatalf("unexpected error: %v", loadErr)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestParseJSON_roundTripsEncodedDocument(t *testing.T) {
	// Arrange
	doc := checkpoint.Document{
		Version: checkpoint.Version,
		Conditions: []checkpoint.Condition{{
			ID:                "a",
			Query:             "from:alice",
			SinceTime:         ptr(200),
			PreviousSinceTime: ptr(100),
		}},
	}
	data, err := EncodeJSON(doc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Act
	got, err := ParseJSON(data)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Conditions) != 1 || got.Conditions[0].Query != "from:alice" {
		t.Fatalf("got %+v", got.Conditions)
	}
	if got.Conditions[0].SinceTime == nil || *got.Conditions[0].SinceTime != 200 {
		t.Fatalf("since = %v", got.Conditions[0].SinceTime)
	}
	if got.Conditions[0].PreviousSinceTime == nil || *got.Conditions[0].PreviousSinceTime != 100 {
		t.Fatalf("previous = %v", got.Conditions[0].PreviousSinceTime)
	}
}

func openStore(t *testing.T, importJSONPath string) *Store {
	t.Helper()
	return openStoreAt(t, filepath.Join(t.TempDir(), "checkpoints.db"), importJSONPath)
}

func openStoreAt(t *testing.T, dbPath, importJSONPath string) *Store {
	t.Helper()
	st, err := Open(dbPath, importJSONPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func ptr(v int64) *int64 {
	return &v
}
