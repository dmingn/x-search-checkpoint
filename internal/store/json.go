package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

func EncodeJSON(doc checkpoint.Document) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ParseJSON(data []byte) (checkpoint.Document, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return checkpoint.Document{}, fmt.Errorf("%w: empty document", ErrInvalidDocument)
	}

	var doc checkpoint.Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return checkpoint.Document{}, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	doc = normalizeDocument(doc)
	if err := validateDocument(doc); err != nil {
		return checkpoint.Document{}, err
	}
	return doc, nil
}

func readImportJSON(path string) (checkpoint.Document, error) {
	if path == "" {
		return emptyDocument(), nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return emptyDocument(), nil
	}
	if err != nil {
		return checkpoint.Document{}, err
	}
	// The path can exist before the first write. An empty file is not a document yet.
	if len(bytes.TrimSpace(data)) == 0 {
		return emptyDocument(), nil
	}

	doc, err := ParseJSON(data)
	if err != nil {
		return checkpoint.Document{}, fmt.Errorf("read %s: %w", path, err)
	}
	return doc, nil
}

func emptyDocument() checkpoint.Document {
	return checkpoint.Document{
		Version:    checkpoint.Version,
		Conditions: []checkpoint.Condition{},
	}
}

func normalizeDocument(doc checkpoint.Document) checkpoint.Document {
	if doc.Conditions == nil {
		doc.Conditions = []checkpoint.Condition{}
	}
	for i := range doc.Conditions {
		doc.Conditions[i].Query = strings.TrimSpace(doc.Conditions[i].Query)
	}
	return doc
}

func validateDocument(doc checkpoint.Document) error {
	if doc.Version != checkpoint.Version {
		return checkpoint.ErrUnsupportedVersion
	}

	ids := make(map[string]struct{}, len(doc.Conditions))
	queries := make(map[string]struct{}, len(doc.Conditions))
	for _, c := range doc.Conditions {
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("%w: empty id", ErrInvalidDocument)
		}
		if c.Query == "" {
			return checkpoint.ErrEmptyQuery
		}
		if _, exists := ids[c.ID]; exists {
			return fmt.Errorf("%w: duplicate id", ErrInvalidDocument)
		}
		if _, exists := queries[c.Query]; exists {
			return checkpoint.ErrDuplicateQuery
		}
		ids[c.ID] = struct{}{}
		queries[c.Query] = struct{}{}
	}
	return nil
}
