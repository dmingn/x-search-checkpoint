package web

import (
	"testing"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

func TestParseOrder_usesOldestWhenMissingOrUnknown(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "unknown", raw: "nope"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			raw := tt.raw

			// Act
			got := parseOrder(raw)

			// Assert
			if got != orderOldest {
				t.Fatalf("got %s", got)
			}
		})
	}
}

func TestParseOrder_keepsKnownValue(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want listOrder
	}{
		{name: "oldest", raw: "oldest", want: orderOldest},
		{name: "newest", raw: "newest", want: orderNewest},
		{name: "query", raw: "query", want: orderQuery},
		{name: "query-desc", raw: "query-desc", want: orderQueryDesc},
		{name: "added", raw: "added", want: orderAdded},
		{name: "added-desc", raw: "added-desc", want: orderAddedDesc},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			raw := tt.raw

			// Act
			got := parseOrder(raw)

			// Assert
			if got != tt.want {
				t.Fatalf("got %s", got)
			}
		})
	}
}

func TestArrange_ordersConditions(t *testing.T) {
	// Arrange
	newer := int64(200)
	older := int64(100)
	conditions := []checkpoint.Condition{
		{ID: "zoe", Query: "from:zoe", SinceTime: &newer},
		{ID: "amy", Query: "from:amy", SinceTime: &older},
		{ID: "mia", Query: "from:mia"},
	}
	tests := []struct {
		name  string
		order listOrder
		want  []string
	}{
		{name: "oldest", order: orderOldest, want: []string{"mia", "amy", "zoe"}},
		{name: "newest", order: orderNewest, want: []string{"zoe", "amy", "mia"}},
		{name: "query", order: orderQuery, want: []string{"amy", "mia", "zoe"}},
		{name: "query-desc", order: orderQueryDesc, want: []string{"zoe", "mia", "amy"}},
		{name: "added", order: orderAdded, want: []string{"zoe", "amy", "mia"}},
		{name: "added-desc", order: orderAddedDesc, want: []string{"mia", "amy", "zoe"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := arrange(conditions, tt.order)

			// Assert
			assertIDs(t, got, tt.want)
		})
	}
}

func TestArrange_keepsAddedOrderWhenCheckpointsMatch(t *testing.T) {
	// Arrange
	same := int64(100)
	conditions := []checkpoint.Condition{
		{ID: "first", Query: "from:zoe", SinceTime: &same},
		{ID: "second", Query: "from:amy", SinceTime: &same},
	}

	// Act
	got := arrange(conditions, orderOldest)

	// Assert
	assertIDs(t, got, []string{"first", "second"})
}

func assertIDs(t *testing.T, conditions []checkpoint.Condition, want []string) {
	t.Helper()
	if len(conditions) != len(want) {
		t.Fatalf("len = %d", len(conditions))
	}
	for i, id := range want {
		if conditions[i].ID != id {
			t.Fatalf("id[%d] = %s", i, conditions[i].ID)
		}
	}
}
