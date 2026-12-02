package items

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// getQuery selects only columns the API may show. Never select secret columns.
const getQuery = `SELECT id, name FROM items WHERE id = $1`

type repository struct{ pool *pgxpool.Pool }

func (r *repository) get(ctx context.Context, id int64) (Item, error) {
	var it Item
	err := r.pool.QueryRow(ctx, getQuery, id).Scan(&it.ID, &it.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, errNotFound
	}
	return it, err
}
