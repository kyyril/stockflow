import { formatIDR, formatRelativeTime } from '../format';
import type { Product } from '../types';

interface ProductsTableProps {
  products: Product[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onEdit: (product: Product) => void;
  onDelete: (product: Product) => void;
  onAdjustStock: (product: Product) => void;
}

export function ProductsTable({
  products,
  loading,
  error,
  onRetry,
  onEdit,
  onDelete,
  onAdjustStock,
}: ProductsTableProps) {
  if (error) {
    return (
      <div className="alert-error" role="alert">
        <span>{error}</span>
        <button type="button" className="btn btn-sm" onClick={onRetry}>
          Retry
        </button>
      </div>
    );
  }

  if (loading) {
    return <div className="state-box">Loading products...</div>;
  }

  if (products.length === 0) {
    return <div className="state-box">No products match your current search or filter.</div>;
  }

  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>SKU</th>
            <th>Name</th>
            <th className="num">Price</th>
            <th className="num">Stock</th>
            <th>Status</th>
            <th>Last Movement</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          {products.map((product) => (
            <tr key={product.id}>
              <td className="mono">{product.sku}</td>
              <td>{product.name}</td>
              <td className="num">{formatIDR(product.price)}</td>
              <td className="num">
                {product.stock}
                {product.is_active && product.stock <= 10 && (
                  <span className="badge badge-low">Low</span>
                )}
              </td>
              <td>
                <span className={`badge ${product.is_active ? 'badge-active' : 'badge-inactive'}`}>
                  {product.is_active ? 'Active' : 'Inactive'}
                </span>
              </td>
              <td>{formatRelativeTime(product.last_movement_at)}</td>
              <td>
                <div className="actions-cell">
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => onAdjustStock(product)}
                  >
                    Adjust
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => onEdit(product)}
                  >
                    Edit
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm btn-danger"
                    onClick={() => onDelete(product)}
                  >
                    Delete
                  </button>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
