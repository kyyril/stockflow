package store

import (
	"context"
	"fmt"
)

type DailySalesReport struct {
	Date         string           `json:"date"`
	OrderCount   int              `json:"order_count"`
	TotalRevenue int64            `json:"total_revenue"`
	TopItems     []DailySalesItem `json:"top_items"`
}

type DailySalesItem struct {
	SKU     string `json:"sku"`
	Name    string `json:"name"`
	QtySold int    `json:"qty_sold"`
	Revenue int64  `json:"revenue"`
}

func (s *Store) GetDailySalesReport(ctx context.Context, date string) (DailySalesReport, error) {
	report := DailySalesReport{Date: date, TopItems: make([]DailySalesItem, 0)}

	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT o.id),
			COALESCE(SUM(oi.qty * oi.unit_price), 0)
		FROM sales_orders o
		JOIN sales_order_items oi ON oi.order_id = o.id
		WHERE o.status = 'CREATED'
		  AND o.created_at::date = $1::date
	`, date).Scan(&report.OrderCount, &report.TotalRevenue)
	if err != nil {
		return DailySalesReport{}, fmt.Errorf("daily sales summary: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			oi.sku,
			p.name,
			SUM(oi.qty)                     AS qty_sold,
			SUM(oi.qty * oi.unit_price)     AS revenue
		FROM sales_orders o
		JOIN sales_order_items oi ON oi.order_id = o.id
		JOIN products p ON p.sku = oi.sku
		WHERE o.status = 'CREATED'
		  AND o.created_at::date = $1::date
		GROUP BY oi.sku, p.name
		ORDER BY revenue DESC
	`, date)
	if err != nil {
		return DailySalesReport{}, fmt.Errorf("daily sales items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item DailySalesItem
		if err := rows.Scan(&item.SKU, &item.Name, &item.QtySold, &item.Revenue); err != nil {
			return DailySalesReport{}, fmt.Errorf("scan daily item: %w", err)
		}
		report.TopItems = append(report.TopItems, item)
	}
	if err := rows.Err(); err != nil {
		return DailySalesReport{}, fmt.Errorf("iterate daily items: %w", err)
	}
	return report, nil
}
