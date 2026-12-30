package tracking

import (
	"errors"
	"slices"
	"unicode/utf8"
)

const (
	// OrderTag is the list of the tags of a person, which they can put in their
	// own order.
	OrderTag = "tag"
	// OrderField is the list of the details of a person, in their own order.
	OrderField = "field"
	// maxOrderKey is the most characters of one key of a list order (a tag or
	// a detail key has at most 32).
	maxOrderKey = 64
)

// ErrNoOrder is a list that has no order of its own.
var ErrNoOrder = errors.New("not a list that has an order")

// checkOrder checks the kind and the keys of a list order, and returns the
// keys without the repeated ones.
func checkOrder(kind string, keys []string) ([]string, error) {
	limit := MaxTags

	switch kind {
	case OrderTag:
	case OrderField:
		// The built-in Location field has a place in the list too.
		limit = MaxFields + 2
	default:
		return nil, ErrNoOrder
	}

	out := make([]string, 0, len(keys))

	for _, k := range keys {
		if k == "" || utf8.RuneCountInString(k) > maxOrderKey || slices.Contains(out, k) {
			continue
		}

		out = append(out, k)
	}

	if len(out) > limit {
		out = out[:limit]
	}

	return out, nil
}

// InOrder returns items in the order of keys. An item whose key is not in
// keys comes after the others, in its own order. It does not change items.
func InOrder[T any](items []T, keys []string, key func(T) string) []T {
	if len(keys) == 0 || len(items) < 2 {
		return items
	}

	rank := make(map[string]int, len(keys))
	for i, k := range keys {
		rank[k] = i
	}

	at := func(t T) int {
		if i, ok := rank[key(t)]; ok {
			return i
		}

		return len(keys)
	}

	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b T) int { return at(a) - at(b) })

	return out
}

// renameKey returns keys with the key from replaced by to. It is for a rename
// that changes the key of an item, so the item keeps its place.
func renameKey(keys []string, from, to string) []string {
	out := slices.Clone(keys)

	for i, k := range out {
		if k == from {
			out[i] = to
		}
	}

	return slices.Compact(out)
}
