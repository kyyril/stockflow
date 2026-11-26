package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// FindOrderByIdempotencyKey returns nil without error when the key is unknown.
func (s *Store) FindOrderByIdempotencyKey(ctx context.Context, key string) (*SalesOrder, error) {
	var orderID int64
	err := s.pool.QueryRow(ctx, `SELECT order_id FROM idempotency_keys WHERE key = $1`, key).Scan(&orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("find idempotency key: %w", err)
	}
	order, err := s.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	return &order, nil
}
