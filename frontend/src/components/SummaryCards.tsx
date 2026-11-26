import { formatIDR } from '../format';
import type { ProductSummary } from '../types';

interface SummaryCardsProps {
  summary: ProductSummary | null;
  loading: boolean;
}

export function SummaryCards({ summary, loading }: SummaryCardsProps) {
  const placeholder = loading ? '...' : '-';

  return (
    <section className="summary-grid" aria-label="Inventory summary">
      <div className="card">
        <div className="card-label">Total Products</div>
        <div className="card-value">{summary ? summary.total_products : placeholder}</div>
      </div>
      <div className="card">
        <div className="card-label">Active Products</div>
        <div className="card-value">{summary ? summary.active_products : placeholder}</div>
      </div>
      <div className="card">
        <div className="card-label">Total Stock Value</div>
        <div className="card-value">{summary ? formatIDR(summary.total_stock_value) : placeholder}</div>
      </div>
      <div className="card">
        <div className="card-label">Low Stock (&le; 10)</div>
        <div className={`card-value ${summary && summary.low_stock_count > 0 ? 'warn' : ''}`}>
          {summary ? summary.low_stock_count : placeholder}
        </div>
      </div>
    </section>
  );
}
