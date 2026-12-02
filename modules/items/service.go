package items

import (
	"context"
	"errors"
)

type Item struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

var (
	errBadID    = errors.New("id must be a positive number")
	errNotFound = errors.New("item not found")
)

// store is replaced by a fake in tests.
type store interface {
	get(ctx context.Context, id int64) (Item, error)
}

type service struct{ repo store }

func (s *service) get(ctx context.Context, id int64) (Item, error) {
	if id < 1 {
		return Item{}, errBadID
	}
	return s.repo.get(ctx, id)
}
