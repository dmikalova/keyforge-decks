package server

import (
	"context"
	"slices"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// listOrder returns the order that the person gave to a list of tags or of
// details. A failed read gives no order: the lists show in their default order.
func (s *Server) listOrder(ctx context.Context, userID, kind string) []string {
	keys, err := s.track.store.ListOrder(ctx, userID, kind)
	if err != nil {
		s.log.Warn("read the list order", "error", err, "kind", kind)

		return nil
	}

	return keys
}

// orderFields puts the details of a list, the location fields among them, in
// the order that the person gave. key returns the key of an item and whether
// it is a location field. The built-in Location field has its place in the
// order like a detail, under the key location. The field of each clone
// follows it, in its own order, because the clones of a deck are not the
// same on each deck. Without a place in the order, the location fields go
// first.
func orderFields[T any](items []T, order []string, key func(T) (string, bool)) []T {
	if len(order) > 0 && !slices.Contains(order, tracking.LocationKey) {
		order = append([]string{tracking.LocationKey}, order...)
	}

	return tracking.InOrder(items, order, func(t T) string {
		k, loc := key(t)
		if loc {
			return tracking.LocationKey
		}

		return k
	})
}

// setOrder keeps the order of a list that the reader dragged. keys are the
// keys of all the items, first to last.
func (s *Server) setOrder(
	ctx context.Context,
	p tracking.Person,
	kind string,
	keys []string,
) (string, error) {
	// The list in the dialog has no row for the Location field while the
	// reader hides it: the field keeps its place in the order. A failed read
	// of the old order stops the save, or the place would be lost.
	if kind == tracking.OrderField && !slices.Contains(keys, tracking.LocationKey) {
		old, err := s.track.store.ListOrder(ctx, p.ID, kind)
		if err != nil {
			return "", err
		}

		keys = keepLocation(old, keys)
	}

	return "Order saved.", s.track.store.SetListOrder(ctx, p, kind, keys)
}

// keepLocation puts the Location field back in keys, which the dialog sent
// without it: right after the nearest key before it in the old order that is
// still in keys, or first when there is none.
func keepLocation(old, keys []string) []string {
	i := slices.Index(old, tracking.LocationKey)
	if i < 0 {
		return keys
	}

	at := 0

	for j := i - 1; j >= 0; j-- {
		if k := slices.Index(keys, old[j]); k >= 0 {
			at = k + 1

			break
		}
	}

	return slices.Insert(slices.Clone(keys), at, tracking.LocationKey)
}

// editField gives a detail a new name and a new kind, from the edit of its
// row. An empty or unchanged value is left as it is.
func (s *Server) editField(ctx context.Context, userID, field, to, kind string) (string, error) {
	st := s.track.store

	fields, err := st.Fields(ctx, userID)
	if err != nil {
		return "", err
	}

	i := slices.IndexFunc(fields, func(f tracking.Field) bool { return f.Name == field })
	if i < 0 {
		return "", tracking.ErrNoField
	}

	// The name is checked first, so a name that is taken changes nothing.
	if to != "" && to != fields[i].Label {
		_, key, err := tracking.FieldLabel(to)
		if err != nil {
			return "", err
		}

		if key != field && tracking.IsLocationKey(key) {
			return "", tracking.ErrFieldLocation
		}

		if key != field &&
			slices.ContainsFunc(fields, func(f tracking.Field) bool { return f.Name == key }) {
			return "", tracking.ErrFieldExists
		}
	}

	// The kind first: it can fail, and then the name stays as it was.
	if kind != "" && kind != fields[i].Kind {
		if err := st.SetFieldKind(ctx, userID, field, kind); err != nil {
			return "", err
		}
	}

	if to != "" && to != fields[i].Label {
		if err := st.RenameField(ctx, userID, field, to); err != nil {
			return "", err
		}
	}

	return "Detail saved.", nil
}
