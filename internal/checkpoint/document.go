// Package checkpoint is the set of saved X search queries and their read checkpoints.
package checkpoint

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
)

const Version = 1

var (
	ErrEmptyQuery         = errors.New("query is empty")
	ErrDuplicateQuery     = errors.New("query already exists")
	ErrNotFound           = errors.New("condition not found")
	ErrNoPrevious         = errors.New("no previous checkpoint")
	ErrUnsupportedVersion = errors.New("unsupported document version")
)

// Condition is one saved search. SinceTime is nil when the condition has no
// checkpoint. Zero is a valid Unix time, so absence cannot be the zero value.
type Condition struct {
	ID                string `json:"id"`
	Query             string `json:"query"`
	SinceTime         *int64 `json:"since_time,omitempty"`
	PreviousSinceTime *int64 `json:"previous_since_time,omitempty"`
}

// Document is the JSON file. Version stays at Version so a newer file is not
// rewritten without fields this process does not know.
type Document struct {
	Version    int         `json:"version"`
	Conditions []Condition `json:"conditions"`
}

func NewID() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func (d *Document) Add(id, query string) error {
	q, err := normalizeQuery(query)
	if err != nil {
		return err
	}
	if d.queryTaken(q, "") {
		return ErrDuplicateQuery
	}
	d.Conditions = append(d.Conditions, Condition{ID: id, Query: q})
	return nil
}

func (d *Document) Update(id, query string) error {
	q, err := normalizeQuery(query)
	if err != nil {
		return err
	}
	c, err := d.find(id)
	if err != nil {
		return err
	}
	if d.queryTaken(q, id) {
		return ErrDuplicateQuery
	}
	c.Query = q
	return nil
}

func (d *Document) Delete(id string) error {
	for i := range d.Conditions {
		if d.Conditions[i].ID != id {
			continue
		}
		d.Conditions = append(d.Conditions[:i], d.Conditions[i+1:]...)
		return nil
	}
	return ErrNotFound
}

func (d *Document) SetSince(id string, unix int64) error {
	c, err := d.find(id)
	if err != nil {
		return err
	}
	next := unix
	c.replaceSince(&next)
	return nil
}

func (d *Document) ClearSince(id string) error {
	c, err := d.find(id)
	if err != nil {
		return err
	}
	c.replaceSince(nil)
	return nil
}

func (d *Document) RestorePrevious(id string) error {
	c, err := d.find(id)
	if err != nil {
		return err
	}
	if c.PreviousSinceTime == nil {
		return ErrNoPrevious
	}
	current := copySince(c.SinceTime)
	c.SinceTime = copySince(c.PreviousSinceTime)
	c.PreviousSinceTime = current
	return nil
}

func (d *Document) Get(id string) (Condition, error) {
	c, err := d.find(id)
	if err != nil {
		return Condition{}, err
	}
	copied := *c
	copied.SinceTime = copySince(c.SinceTime)
	copied.PreviousSinceTime = copySince(c.PreviousSinceTime)
	return copied, nil
}

func (d *Document) find(id string) (*Condition, error) {
	for i := range d.Conditions {
		if d.Conditions[i].ID == id {
			return &d.Conditions[i], nil
		}
	}
	return nil, ErrNotFound
}

func (d *Document) queryTaken(query, exceptID string) bool {
	for _, c := range d.Conditions {
		if c.ID != exceptID && c.Query == query {
			return true
		}
	}
	return false
}

func (c *Condition) replaceSince(next *int64) {
	if sameSince(c.SinceTime, next) {
		return
	}
	c.PreviousSinceTime = copySince(c.SinceTime)
	c.SinceTime = copySince(next)
}

func sameSince(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func copySince(since *int64) *int64 {
	if since == nil {
		return nil
	}
	v := *since
	return &v
}

func normalizeQuery(query string) (string, error) {
	q := strings.ReplaceAll(query, "\r\n", " ")
	q = strings.ReplaceAll(q, "\n", " ")
	q = strings.ReplaceAll(q, "\r", " ")
	q = strings.TrimSpace(q)
	if q == "" {
		return "", ErrEmptyQuery
	}
	return q, nil
}
