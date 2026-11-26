package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

type SalesOrder struct {
	ID          int64            `json:"id"`
	Customer    string           `json:"customer"`
	Status      string           `json:"status"`
	Total       int              `json:"total"`
	CreatedAt   time.Time        `json:"created_at"`
	CancelledAt *time.Time       `json:"cancelled_at"`
	Items       []SalesOrderItem `json:"items"`
}

type SalesOrderItem struct {
	ID        int64  `json:"id"`
	OrderID   int64  `json:"order_id"`
	SKU       string `json:"sku"`
	Qty       int    `json:"qty"`
	UnitPrice int    `json:"unit_price"`
}

type OrderItemInput struct {
	SKU string
	Qty int
}

type UnknownSKUError struct {
	SKU string
}

func (e *UnknownSKUError) Error() string {
	return fmt.Sprintf("unknown sku: %s", e.SKU)
}

func (s *Store) CreateOrder(ctx context.Context, customer string, items []OrderItemInput, idempotencyKey string) (SalesOrder, error) {
	if idempotencyKey != "" {
		existing, err := s.FindOrderByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return SalesOrder{}, err
		}
		if existing != nil {
			return *existing, nil
		}
	}

	sorted := make([]OrderItemInput, len(items))
	copy(sorted, items)
	// Lock rows in deterministic SKU order to prevent deadlocks across concurrent multi-item orders.
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].SKU < sorted[j].SKU
	})

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SalesOrder{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	type resolvedItem struct {
		productID int64
		sku       string
		qty       int
		unitPrice int
	}

	resolved := make([]resolvedItem, 0, len(sorted))
	total := 0

	for _, item := range sorted {
		var prodID int64
		var price int
		err := tx.QueryRow(ctx, `
			UPDATE products
			SET stock = stock - $1
			WHERE sku = $2 AND stock >= $1
			RETURNING id, price
		`, item.Qty, item.SKU).Scan(&prodID, &price)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return SalesOrder{}, fmt.Errorf("reserve stock for %s: %w", item.SKU, err)
			}
			var avail int
			qErr := tx.QueryRow(ctx, `SELECT stock FROM products WHERE sku = $1`, item.SKU).Scan(&avail)
			if errors.Is(qErr, pgx.ErrNoRows) {
				return SalesOrder{}, &UnknownSKUError{SKU: item.SKU}
			}
			if qErr != nil {
				return SalesOrder{}, fmt.Errorf("check stock for %s: %w", item.SKU, qErr)
			}
			return SalesOrder{}, &InsufficientStockError{SKU: item.SKU, Available: avail}
		}

		total += price * item.Qty
		resolved = append(resolved, resolvedItem{
			productID: prodID,
			sku:       item.SKU,
			qty:       item.Qty,
			unitPrice: price,
		})
	}

	var order SalesOrder
	err = tx.QueryRow(ctx, `
		INSERT INTO sales_orders (customer, status, total)
		VALUES ($1, 'CREATED', $2)
		RETURNING id, customer, status, total, created_at, cancelled_at
	`, customer, total).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total,
		&order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		return SalesOrder{}, fmt.Errorf("insert order: %w", err)
	}

	order.Items = make([]SalesOrderItem, 0, len(resolved))
	note := fmt.Sprintf("Sales order #%d", order.ID)

	for _, r := range resolved {
		var oi SalesOrderItem
		err := tx.QueryRow(ctx, `
			INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
			VALUES ($1, $2, $3, $4)
			RETURNING id, order_id, sku, qty, unit_price
		`, order.ID, r.sku, r.qty, r.unitPrice).Scan(
			&oi.ID, &oi.OrderID, &oi.SKU, &oi.Qty, &oi.UnitPrice,
		)
		if err != nil {
			return SalesOrder{}, fmt.Errorf("insert order item: %w", err)
		}
		order.Items = append(order.Items, oi)

		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, note)
			VALUES ($1, 'out', $2, $3)
		`, r.productID, r.qty, note); err != nil {
			return SalesOrder{}, fmt.Errorf("insert order movement: %w", err)
		}
	}

	if idempotencyKey != "" {
		_, iErr := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, order_id) VALUES ($1, $2)`, idempotencyKey, order.ID)
		if iErr != nil {
			if isPgCode(iErr, "23505") {
				// Race: another goroutine committed the same key first. Discard this order.
				_ = tx.Rollback(ctx)
				existing, fErr := s.FindOrderByIdempotencyKey(ctx, idempotencyKey)
				if fErr != nil || existing == nil {
					return SalesOrder{}, fmt.Errorf("idempotency race resolution: %w", fErr)
				}
				return *existing, nil
			}
			return SalesOrder{}, fmt.Errorf("store idempotency key: %w", iErr)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SalesOrder{}, fmt.Errorf("commit order: %w", err)
	}
	return order, nil
}

func (s *Store) GetOrder(ctx context.Context, id int64) (SalesOrder, error) {
	var order SalesOrder
	err := s.pool.QueryRow(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
	`, id).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total,
		&order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SalesOrder{}, ErrNotFound
		}
		return SalesOrder{}, fmt.Errorf("get order: %w", err)
	}

	items, err := s.listOrderItems(ctx, s.pool, id)
	if err != nil {
		return SalesOrder{}, err
	}
	order.Items = items
	return order, nil
}

func (s *Store) ListOrders(ctx context.Context, limit int) ([]SalesOrder, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		ORDER BY created_at DESC, id DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := make([]SalesOrder, 0)
	for rows.Next() {
		var o SalesOrder
		if err := rows.Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		o.Items = []SalesOrderItem{}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	return orders, nil
}

func (s *Store) CancelOrder(ctx context.Context, id int64) (SalesOrder, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SalesOrder{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var order SalesOrder
	err = tx.QueryRow(ctx, `
		UPDATE sales_orders
		SET status = 'CANCELLED', cancelled_at = now()
		WHERE id = $1 AND status = 'CREATED'
		RETURNING id, customer, status, total, created_at, cancelled_at
	`, id).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total,
		&order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return SalesOrder{}, fmt.Errorf("cancel order: %w", err)
		}
		var status string
		qErr := tx.QueryRow(ctx, `SELECT status FROM sales_orders WHERE id = $1`, id).Scan(&status)
		if errors.Is(qErr, pgx.ErrNoRows) {
			return SalesOrder{}, ErrNotFound
		}
		if qErr != nil {
			return SalesOrder{}, fmt.Errorf("check order status: %w", qErr)
		}
		return SalesOrder{}, ErrAlreadyCancelled
	}

	items, err := s.listOrderItems(ctx, tx, id)
	if err != nil {
		return SalesOrder{}, err
	}
	order.Items = items

	note := fmt.Sprintf("Cancelled order #%d", order.ID)
	for _, item := range items {
		var prodID int64
		if err := tx.QueryRow(ctx, `
			UPDATE products SET stock = stock + $1 WHERE sku = $2 RETURNING id
		`, item.Qty, item.SKU).Scan(&prodID); err != nil {
			return SalesOrder{}, fmt.Errorf("restore stock for %s: %w", item.SKU, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, note)
			VALUES ($1, 'in', $2, $3)
		`, prodID, item.Qty, note); err != nil {
			return SalesOrder{}, fmt.Errorf("insert cancel movement: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SalesOrder{}, fmt.Errorf("commit cancel: %w", err)
	}
	return order, nil
}

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Store) listOrderItems(ctx context.Context, q rowQuerier, orderID int64) ([]SalesOrderItem, error) {
	rows, err := q.Query(ctx, `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY id ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	items := make([]SalesOrderItem, 0)
	for rows.Next() {
		var oi SalesOrderItem
		if err := rows.Scan(&oi.ID, &oi.OrderID, &oi.SKU, &oi.Qty, &oi.UnitPrice); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, oi)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate order items: %w", err)
	}
	return items, nil
}
