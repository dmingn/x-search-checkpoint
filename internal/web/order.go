package web

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"github.com/dmingn/x-search-checkpoint/internal/checkpoint"
)

type listOrder string

const (
	orderOldest    listOrder = "oldest"
	orderNewest    listOrder = "newest"
	orderQuery     listOrder = "query"
	orderQueryDesc listOrder = "query-desc"
	orderAdded     listOrder = "added"
	orderAddedDesc listOrder = "added-desc"
)

type sortOption struct {
	Value   string
	Label   string
	Current bool
}

type sortGroup struct {
	Label   string
	Options []sortOption
}

func parseOrder(raw string) listOrder {
	switch listOrder(raw) {
	case orderOldest, orderNewest, orderQuery, orderQueryDesc, orderAdded, orderAddedDesc:
		return listOrder(raw)
	default:
		return orderOldest
	}
}

func homePath(order listOrder) string {
	if order == "" || order == orderOldest {
		return "/"
	}
	return "/?sort=" + url.QueryEscape(string(order))
}

type sortChoice struct {
	order listOrder
	label string
}

func sortGroups(current listOrder) []sortGroup {
	defined := []struct {
		label   string
		options []sortChoice
	}{
		{label: "Checkpoint", options: []sortChoice{
			{orderOldest, "Oldest checkpoint"},
			{orderNewest, "Newest checkpoint"},
		}},
		{label: "Query", options: []sortChoice{
			{orderQuery, "Query A to Z"},
			{orderQueryDesc, "Query Z to A"},
		}},
		{label: "Added", options: []sortChoice{
			{orderAdded, "First added"},
			{orderAddedDesc, "Last added"},
		}},
	}

	groups := make([]sortGroup, len(defined))
	for i, group := range defined {
		options := make([]sortOption, len(group.options))
		for j, option := range group.options {
			options[j] = sortOption{
				Value:   string(option.order),
				Label:   option.label,
				Current: option.order == current,
			}
		}
		groups[i] = sortGroup{Label: group.label, Options: options}
	}
	return groups
}

type indexedCondition struct {
	index     int
	condition checkpoint.Condition
}

// arrange returns conditions in display order. The input order is the registration order.
func arrange(conditions []checkpoint.Condition, order listOrder) []checkpoint.Condition {
	indexed := make([]indexedCondition, len(conditions))
	for i, condition := range conditions {
		indexed[i] = indexedCondition{index: i, condition: condition}
	}

	slices.SortStableFunc(indexed, func(left, right indexedCondition) int {
		return compareConditions(left, right, order)
	})

	out := make([]checkpoint.Condition, len(indexed))
	for i, item := range indexed {
		out[i] = item.condition
	}
	return out
}

func compareConditions(left, right indexedCondition, order listOrder) int {
	switch order {
	case orderNewest:
		return compareSince(left.condition.SinceTime, right.condition.SinceTime, true)
	case orderQuery:
		return strings.Compare(left.condition.Query, right.condition.Query)
	case orderQueryDesc:
		return strings.Compare(right.condition.Query, left.condition.Query)
	case orderAdded:
		return cmp.Compare(left.index, right.index)
	case orderAddedDesc:
		return cmp.Compare(right.index, left.index)
	default:
		return compareSince(left.condition.SinceTime, right.condition.SinceTime, false)
	}
}

func compareSince(left, right *int64, newest bool) int {
	if left == nil && right == nil {
		return 0
	}

	// A missing checkpoint has not been viewed, so oldest order puts it first.
	if left == nil {
		if newest {
			return 1
		}
		return -1
	}
	if right == nil {
		if newest {
			return -1
		}
		return 1
	}

	if newest {
		return cmp.Compare(*right, *left)
	}
	return cmp.Compare(*left, *right)
}
