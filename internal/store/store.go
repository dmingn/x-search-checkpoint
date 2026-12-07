// Package store reads and writes the checkpoint document as one JSON file.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

// Store serializes access to a single document file.
type Store struct {
	path string
	mu   sync.Mutex
}

func New(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Load() (checkpoint.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return read(s.path)
}

// Update applies fn to the document and writes it back. fn returning an error leaves the file unchanged.
func (s *Store) Update(fn func(*checkpoint.Document) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := read(s.path)
	if err != nil {
		return err
	}
	if err := fn(&doc); err != nil {
		return err
	}
	return writeAtomic(s.path, doc)
}

func read(path string) (checkpoint.Document, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return checkpoint.Document{
			Version:    checkpoint.Version,
			Conditions: []checkpoint.Condition{},
		}, nil
	}
	if err != nil {
		return checkpoint.Document{}, err
	}

	// The path can exist before the first write. An empty file is not a document yet.
	if len(bytes.TrimSpace(data)) == 0 {
		return checkpoint.Document{
			Version:    checkpoint.Version,
			Conditions: []checkpoint.Condition{},
		}, nil
	}

	var doc checkpoint.Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return checkpoint.Document{}, err
	}
	if doc.Version != checkpoint.Version {
		return checkpoint.Document{}, fmt.Errorf("read %s: %w", path, checkpoint.ErrUnsupportedVersion)
	}
	if doc.Conditions == nil {
		doc.Conditions = []checkpoint.Condition{}
	}
	return doc, nil
}

func writeAtomic(path string, doc checkpoint.Document) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".checkpoints-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	// A failed write must not leave the previous file replaced, and must not
	// leave the temporary file behind. After a successful rename the temporary
	// name is the destination, so it must not be removed.
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	success = true

	// Rename is durable only after the directory entry itself is synced.
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
