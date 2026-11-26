import { formatIDR } from '../format';
import type { DailySalesReport, ProductSummary } from '../types';

interface SummaryCardsProps {
  summary: ProductSummary | null;
  loading: boolean;
  dailySales: DailySalesReport | null;
  dailySalesLoading: boolean;
}

export function SummaryCards({ summary, loading, dailySales, dailySalesLoading }: SummaryCardsProps) {
  const ph = (isLoading: boolean) => (isLoading ? '...' : '-');

  return (
    <section className="summary-grid" aria-label="Inventory summary">
      <div className="card">
        <div className="card-label">Total Products</div>
        <div className="card-value">{summary ? summary.total_products : ph(loading)}</div>
      </div>
      <div className="card">
        <div className="card-label">Active Products</div>
        <div className="card-value">{summary ? summary.active_products : ph(loading)}</div>
      </div>
      <div className="card">
        <div className="card-label">Total Stock Value</div>
        <div className="card-value">
          {summary ? formatIDR(summary.total_stock_value) : ph(loading)}
        </div>
      </div>
      <div className="card">
        <div className="card-label">Low Stock (&le; 10)</div>
        <div
          className={`card-value ${summary && summary.low_stock_count > 0 ? 'warn' : ''}`}
        >
          {summary ? summary.low_stock_count : ph(loading)}
        </div>
      </div>
      <div className="card">
        <div className="card-label">Today&apos;s Revenue</div>
        <div className="card-value">
          {dailySales ? formatIDR(dailySales.total_revenue) : ph(dailySalesLoading)}
        </div>
        {dailySales && (
          <div className="topbar-sub" style={{ marginTop: 2 }}>
            {dailySales.order_count} order{dailySales.order_count !== 1 ? 's' : ''}
          </div>
        )}
      </div>
    </section>
  );
}
