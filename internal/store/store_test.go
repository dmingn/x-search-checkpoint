package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

func TestLoad_missingFile(t *testing.T) {
	// Arrange
	st := New(filepath.Join(t.TempDir(), "checkpoints.json"))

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

func TestLoad_emptyFile(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := New(path)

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

func TestLoad_rejectsUnsupportedVersion(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"conditions":[]}`), 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := New(path)

	// Act
	_, err := st.Load()

	// Assert
	if !errors.Is(err, checkpoint.ErrUnsupportedVersion) {
		t.Fatalf("got %v", err)
	}
}

func TestLoad_readsCheckpointWithoutPrevious(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	original := []byte(`{"version":1,"conditions":[{"id":"a","query":"from:alice","since_time":100}]}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := New(path)

	// Act
	doc, err := st.Load()

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].SinceTime == nil || *doc.Conditions[0].SinceTime != 100 {
		t.Fatalf("got %+v", doc.Conditions)
	}
	if doc.Conditions[0].PreviousSinceTime != nil {
		t.Fatalf("previous = %d", *doc.Conditions[0].PreviousSinceTime)
	}
}

func TestUpdate_recordsPreviousOnExistingCheckpoint(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"conditions":[{"id":"a","query":"from:alice","since_time":100}]}`), 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := New(path)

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
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	st := New(path)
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
	if got.PreviousSinceTime != nil {
		t.Fatalf("previous = %d", *got.PreviousSinceTime)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("unexpected error: %v", readErr)
	}
	if strings.Contains(string(data), "previous_since_time") {
		t.Fatalf("file contains previous_since_time: %s", data)
	}
}

func TestUpdate_roundTripsConditionWithoutCheckpoint(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoints.json")
	st := New(path)

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc, err := st.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].Query != "from:alice" || doc.Conditions[0].SinceTime != nil {
		t.Fatalf("got %+v", doc.Conditions)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(data), "since_time") {
		t.Fatalf("file contains since_time: %s", data)
	}
	assertNoTempFiles(t, dir)
}

func TestUpdate_roundTripsCheckpoint(t *testing.T) {
	// Arrange
	st := New(filepath.Join(t.TempDir(), "checkpoints.json"))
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
	doc, err := st.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conditions) != 1 || doc.Conditions[0].SinceTime == nil || *doc.Conditions[0].SinceTime != 100 {
		t.Fatalf("got %+v", doc.Conditions)
	}
}

func TestUpdate_keepsFileWhenMutationFails(t *testing.T) {
	// Arrange
	st := New(filepath.Join(t.TempDir(), "checkpoints.json"))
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

func TestUpdate_doesNotReplaceUnsupportedVersion(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	original := []byte(`{"version":2,"conditions":[]}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	st := New(path)

	// Act
	err := st.Update(func(doc *checkpoint.Document) error {
		return doc.Add("a", "from:alice")
	})

	// Assert
	if !errors.Is(err, checkpoint.ErrUnsupportedVersion) {
		t.Fatalf("got %v", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("unexpected error: %v", readErr)
	}
	if string(data) != string(original) {
		t.Fatalf("file changed: %s", data)
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("temp file left: %s", entry.Name())
		}
	}
}
