package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type StockMovement struct {
	ID        int64     `json:"id"`
	ProductID int64     `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type InsufficientStockError struct {
	SKU       string
	Available int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock for %s: available %d", e.SKU, e.Available)
}

func (e *InsufficientStockError) Unwrap() error {
	return ErrInsufficientStock
}

func (s *Store) AdjustStock(ctx context.Context, productID int64, movType string, qty int, note string) (Product, StockMovement, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Product{}, StockMovement{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var prod Product
	if movType == "in" {
		err = tx.QueryRow(ctx, `
			UPDATE products
			SET stock = stock + $1
			WHERE id = $2
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, qty, productID).Scan(
			&prod.ID, &prod.SKU, &prod.Name, &prod.Price,
			&prod.Stock, &prod.IsActive, &prod.CreatedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Product{}, StockMovement{}, ErrNotFound
			}
			return Product{}, StockMovement{}, fmt.Errorf("add stock: %w", err)
		}
	} else {
		err = tx.QueryRow(ctx, `
			UPDATE products
			SET stock = stock - $1
			WHERE id = $2 AND stock >= $1
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, qty, productID).Scan(
			&prod.ID, &prod.SKU, &prod.Name, &prod.Price,
			&prod.Stock, &prod.IsActive, &prod.CreatedAt,
		)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return Product{}, StockMovement{}, fmt.Errorf("deduct stock: %w", err)
			}
			var sku string
			var avail int
			qErr := tx.QueryRow(ctx, `SELECT sku, stock FROM products WHERE id = $1`, productID).Scan(&sku, &avail)
			if errors.Is(qErr, pgx.ErrNoRows) {
				return Product{}, StockMovement{}, ErrNotFound
			}
			if qErr != nil {
				return Product{}, StockMovement{}, fmt.Errorf("check stock: %w", qErr)
			}
			return Product{}, StockMovement{}, &InsufficientStockError{SKU: sku, Available: avail}
		}
	}

	var mov StockMovement
	err = tx.QueryRow(ctx, `
		INSERT INTO stock_movements (product_id, type, qty, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, product_id, type, qty, COALESCE(note, ''), created_at
	`, productID, movType, qty, note).Scan(
		&mov.ID, &mov.ProductID, &mov.Type, &mov.Qty, &mov.Note, &mov.CreatedAt,
	)
	if err != nil {
		return Product{}, StockMovement{}, fmt.Errorf("insert movement: %w", err)
	}
	prod.LastMovementAt = &mov.CreatedAt

	if err := tx.Commit(ctx); err != nil {
		return Product{}, StockMovement{}, fmt.Errorf("commit tx: %w", err)
	}
	return prod, mov, nil
}

func (s *Store) ListMovements(ctx context.Context, productID int64) ([]StockMovement, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check product: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, type, qty, COALESCE(note, ''), created_at
		FROM stock_movements
		WHERE product_id = $1
		ORDER BY created_at DESC, id DESC
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("list movements: %w", err)
	}
	defer rows.Close()

	movements := make([]StockMovement, 0)
	for rows.Next() {
		var m StockMovement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan movement: %w", err)
		}
		movements = append(movements, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate movements: %w", err)
	}
	return movements, nil
}
