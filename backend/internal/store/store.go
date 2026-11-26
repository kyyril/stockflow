package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const LowStockThreshold = 10

var (
	ErrNotFound          = errors.New("not found")
	ErrDuplicateSKU      = errors.New("duplicate sku")
	ErrProductHasHistory = errors.New("product has movement history")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrAlreadyCancelled  = errors.New("order already cancelled")
)

type Product struct {
	ID             int64      `json:"id"`
	SKU            string     `json:"sku"`
	Name           string     `json:"name"`
	Price          int        `json:"price"`
	Stock          int        `json:"stock"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	LastMovementAt *time.Time `json:"last_movement_at"`
}

type ProductSummary struct {
	TotalProducts   int   `json:"total_products"`
	ActiveProducts  int   `json:"active_products"`
	TotalStockValue int64 `json:"total_stock_value"`
	LowStockCount   int   `json:"low_stock_count"`
}

type ListProductsParams struct {
	Search string
	Filter string
	Page   int
	Limit  int
}

type CreateProductInput struct {
	SKU      string
	Name     string
	Price    int
	Stock    int
	IsActive bool
}

type UpdateProductInput struct {
	SKU      string
	Name     string
	Price    int
	IsActive bool
}

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) ListProducts(ctx context.Context, p ListProductsParams) ([]Product, int, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Limit < 1 || p.Limit > 100 {
		p.Limit = 20
	}

	var conds []string
	var args []any

	if q := strings.TrimSpace(p.Search); q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		conds = append(conds, fmt.Sprintf("(p.sku ILIKE $%d OR p.name ILIKE $%d)", idx, idx))
	}

	switch p.Filter {
	case "active":
		conds = append(conds, "p.is_active = TRUE")
	case "inactive":
		conds = append(conds, "p.is_active = FALSE")
	case "low_stock":
		conds = append(conds, fmt.Sprintf("p.is_active = TRUE AND p.stock <= %d", LowStockThreshold))
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM products p %s", where)
	if err := s.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	offset := (p.Page - 1) * p.Limit
	args = append(args, p.Limit, offset)
	limitIdx := len(args) - 1
	offsetIdx := len(args)

	listSQL := fmt.Sprintf(`
		SELECT p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at, m.last_movement_at
		FROM products p
		LEFT JOIN (
			SELECT product_id, MAX(created_at) AS last_movement_at
			FROM stock_movements
			GROUP BY product_id
		) m ON m.product_id = p.id
		%s
		ORDER BY p.id ASC
		LIMIT $%d OFFSET $%d
	`, where, limitIdx, offsetIdx)

	rows, err := s.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		var prod Product
		if err := rows.Scan(
			&prod.ID, &prod.SKU, &prod.Name, &prod.Price,
			&prod.Stock, &prod.IsActive, &prod.CreatedAt, &prod.LastMovementAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, prod)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate products: %w", err)
	}

	return products, total, nil
}

func (s *Store) GetProductSummary(ctx context.Context) (ProductSummary, error) {
	var sum ProductSummary
	err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COUNT(*) AS total_products,
			COUNT(*) FILTER (WHERE is_active) AS active_products,
			COALESCE(SUM(price::bigint * stock), 0) AS total_stock_value,
			COUNT(*) FILTER (WHERE is_active AND stock <= %d) AS low_stock_count
		FROM products
	`, LowStockThreshold)).Scan(
		&sum.TotalProducts,
		&sum.ActiveProducts,
		&sum.TotalStockValue,
		&sum.LowStockCount,
	)
	if err != nil {
		return ProductSummary{}, fmt.Errorf("product summary: %w", err)
	}
	return sum, nil
}

func (s *Store) CreateProduct(ctx context.Context, in CreateProductInput) (Product, error) {
	var prod Product
	err := s.pool.QueryRow(ctx, `
		INSERT INTO products (sku, name, price, stock, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, sku, name, price, stock, is_active, created_at
	`, in.SKU, in.Name, in.Price, in.Stock, in.IsActive).Scan(
		&prod.ID, &prod.SKU, &prod.Name, &prod.Price,
		&prod.Stock, &prod.IsActive, &prod.CreatedAt,
	)
	if err != nil {
		if isPgCode(err, "23505") {
			return Product{}, ErrDuplicateSKU
		}
		return Product{}, fmt.Errorf("insert product: %w", err)
	}
	return prod, nil
}

func (s *Store) UpdateProduct(ctx context.Context, id int64, in UpdateProductInput) (Product, error) {
	var prod Product
	err := s.pool.QueryRow(ctx, `
		UPDATE products
		SET sku = $1, name = $2, price = $3, is_active = $4
		WHERE id = $5
		RETURNING id, sku, name, price, stock, is_active, created_at,
			(SELECT MAX(created_at) FROM stock_movements WHERE product_id = products.id)
	`, in.SKU, in.Name, in.Price, in.IsActive, id).Scan(
		&prod.ID, &prod.SKU, &prod.Name, &prod.Price,
		&prod.Stock, &prod.IsActive, &prod.CreatedAt, &prod.LastMovementAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Product{}, ErrNotFound
		}
		if isPgCode(err, "23505") {
			return Product{}, ErrDuplicateSKU
		}
		return Product{}, fmt.Errorf("update product: %w", err)
	}
	return prod, nil
}

func (s *Store) DeleteProduct(ctx context.Context, id int64) error {
	var hasHistory bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM stock_movements WHERE product_id = $1)
	`, id).Scan(&hasHistory)
	if err != nil {
		return fmt.Errorf("check product history: %w", err)
	}
	if hasHistory {
		return ErrProductHasHistory
	}

	tag, err := s.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		if isPgCode(err, "23503") {
			return ErrProductHasHistory
		}
		return fmt.Errorf("delete product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
