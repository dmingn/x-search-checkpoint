// Package store reads and writes the checkpoint document in SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
	_ "modernc.org/sqlite"
)

const schemaVersion = 1

var ErrInvalidDocument = errors.New("invalid document")

// Store serializes access to one SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens dbPath, creating the schema on first use. When the database is
// new and importJSONPath names a readable document, that document is imported
// in the same transaction that creates the schema.
func Open(dbPath, importJSONPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	// One connection keeps writers from seeing SQLITE_BUSY, and keeps PRAGMA
	// settings on the connection that later queries use.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{db: db}
	if err := s.init(importJSONPath); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Load() (checkpoint.Document, error) {
	return load(s.db)
}

// Update applies fn to the document and writes it back. fn returning an error
// leaves the database unchanged.
func (s *Store) Update(fn func(*checkpoint.Document) error) error {
	return s.withTx(func(tx *sql.Tx) error {
		doc, err := load(tx)
		if err != nil {
			return err
		}
		if err := fn(&doc); err != nil {
			return err
		}
		return save(tx, doc)
	})
}

// Replace writes doc in place of the stored conditions.
func (s *Store) Replace(doc checkpoint.Document) error {
	doc = normalizeDocument(doc)
	if err := validateDocument(doc); err != nil {
		return err
	}
	return s.withTx(func(tx *sql.Tx) error {
		return save(tx, doc)
	})
}

func (s *Store) init(importJSONPath string) error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	if version != 0 {
		return fmt.Errorf("unsupported schema version %d", version)
	}

	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`
			CREATE TABLE conditions (
				position INTEGER PRIMARY KEY,
				id TEXT NOT NULL UNIQUE,
				query TEXT NOT NULL UNIQUE,
				since_time INTEGER,
				previous_since_time INTEGER
			)
		`); err != nil {
			return err
		}

		doc, err := readImportJSON(importJSONPath)
		if err != nil {
			return err
		}
		if err := save(tx, doc); err != nil {
			return err
		}
		_, err = tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion))
		return err
	})
}

func (s *Store) withTx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type queryable interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func load(q queryable) (checkpoint.Document, error) {
	rows, err := q.Query(`
		SELECT id, query, since_time, previous_since_time
		FROM conditions
		ORDER BY position
	`)
	if err != nil {
		return checkpoint.Document{}, err
	}
	defer rows.Close()

	doc := checkpoint.Document{
		Version:    checkpoint.Version,
		Conditions: []checkpoint.Condition{},
	}
	for rows.Next() {
		var c checkpoint.Condition
		var since, previous sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Query, &since, &previous); err != nil {
			return checkpoint.Document{}, err
		}
		c.SinceTime = nullInt64(since)
		c.PreviousSinceTime = nullInt64(previous)
		doc.Conditions = append(doc.Conditions, c)
	}
	if err := rows.Err(); err != nil {
		return checkpoint.Document{}, err
	}
	return doc, nil
}

func save(tx *sql.Tx, doc checkpoint.Document) error {
	if _, err := tx.Exec(`DELETE FROM conditions`); err != nil {
		return err
	}
	for i, c := range doc.Conditions {
		if _, err := tx.Exec(
			`INSERT INTO conditions (position, id, query, since_time, previous_since_time) VALUES (?, ?, ?, ?, ?)`,
			i, c.ID, c.Query, int64OrNil(c.SinceTime), int64OrNil(c.PreviousSinceTime),
		); err != nil {
			return err
		}
	}
	return nil
}

func nullInt64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func int64OrNil(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}
