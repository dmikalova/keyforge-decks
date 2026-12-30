package server

import (
	"context"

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

// setOrder keeps the order of a list that the reader dragged. keys are the
// keys of all the items, first to last.
func (s *Server) setOrder(
	ctx context.Context,
	p tracking.Person,
	kind string,
	keys []string,
) (string, error) {
	return "Order saved.", s.track.store.SetListOrder(ctx, p, kind, keys)
}
