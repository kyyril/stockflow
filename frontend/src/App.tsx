import { useCallback, useEffect, useState } from 'react';
import { ApiError, deleteProduct, getDailySales, getProductSummary, listProducts } from './api/client';
import { AdjustStockModal } from './components/AdjustStockModal';
import { OrdersView } from './components/OrdersView';
import { ProductFormModal } from './components/ProductFormModal';
import { ProductsTable } from './components/ProductsTable';
import { SummaryCards } from './components/SummaryCards';
import { useDebounce } from './hooks/useDebounce';
import type { DailySalesReport, Product, ProductFilter, ProductSummary } from './types';

type Tab = 'products' | 'orders';

const FILTERS: { value: ProductFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'low_stock', label: 'Low stock (<= 10)' },
];

const PAGE_SIZE = 15;

export function App() {
  const [tab, setTab] = useState<Tab>('products');
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebounce(search, 300);
  const [filter, setFilter] = useState<ProductFilter>('all');
  const [page, setPage] = useState(1);

  const [products, setProducts] = useState<Product[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const [summary, setSummary] = useState<ProductSummary | null>(null);
  const [summaryLoading, setSummaryLoading] = useState(true);
  const [dailySales, setDailySales] = useState<DailySalesReport | null>(null);
  const [dailySalesLoading, setDailySalesLoading] = useState(true);

  const [editingProduct, setEditingProduct] = useState<Product | null | undefined>(undefined);
  const [adjustingProduct, setAdjustingProduct] = useState<Product | null>(null);

  const loadProducts = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await listProducts({
        search: debouncedSearch,
        filter,
        page,
        limit: PAGE_SIZE,
      });
      setProducts(res.data);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load products.');
    } finally {
      setLoading(false);
    }
  }, [debouncedSearch, filter, page]);

  const loadSummary = useCallback(async () => {
    setSummaryLoading(true);
    try {
      const res = await getProductSummary();
      setSummary(res);
    } catch {
      // Summary failure shouldn't block the products table.
    } finally {
      setSummaryLoading(false);
    }
  }, []);

  const loadDailySales = useCallback(async () => {
    setDailySalesLoading(true);
    try {
      const today = new Date().toISOString().slice(0, 10);
      const res = await getDailySales(today);
      setDailySales(res);
    } catch {
      // Non-critical — don't surface this as a blocking error.
    } finally {
      setDailySalesLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadProducts();
  }, [loadProducts]);

  useEffect(() => {
    void loadSummary();
    void loadDailySales();
  }, [loadSummary, loadDailySales]);

  function refreshAll() {
    void loadProducts();
    void loadSummary();
    void loadDailySales();
  }

  async function handleDelete(product: Product) {
    setActionError(null);
    if (!window.confirm(`Delete ${product.sku} (${product.name})?`)) {
      return;
    }
    try {
      await deleteProduct(product.id);
      refreshAll();
    } catch (err) {
      if (err instanceof ApiError) {
        setActionError(`${err.code}: ${err.message}`);
      } else {
        setActionError('Failed to delete product.');
      }
    }
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="app-shell">
      <header className="topbar">
        <div>
          <h1>StockFlow</h1>
          <div className="topbar-sub">Warehouse inventory and sales orders</div>
        </div>
        <nav className="tabs" aria-label="Main sections">
          <button
            type="button"
            className={`tab-btn ${tab === 'products' ? 'active' : ''}`}
            onClick={() => setTab('products')}
          >
            Products
          </button>
          <button
            type="button"
            className={`tab-btn ${tab === 'orders' ? 'active' : ''}`}
            onClick={() => setTab('orders')}
          >
            Sales Orders
          </button>
        </nav>
      </header>

      <SummaryCards
        summary={summary}
        loading={summaryLoading}
        dailySales={dailySales}
        dailySalesLoading={dailySalesLoading}
      />

      {tab === 'products' ? (
        <main>
          <div className="toolbar">
            <div className="toolbar-left">
              <input
                type="search"
                className="input"
                placeholder="Search SKU or name..."
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
              />
              <div className="filter-group" role="group" aria-label="Product filter">
                {FILTERS.map((f) => (
                  <button
                    key={f.value}
                    type="button"
                    className={`filter-btn ${filter === f.value ? 'active' : ''}`}
                    onClick={() => {
                      setFilter(f.value);
                      setPage(1);
                    }}
                  >
                    {f.label}
                  </button>
                ))}
              </div>
            </div>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => setEditingProduct(null)}
            >
              + Add Product
            </button>
          </div>

          {actionError && (
            <div className="alert-error" role="alert">
              <span>{actionError}</span>
              <button type="button" className="btn btn-sm" onClick={() => setActionError(null)}>
                Dismiss
              </button>
            </div>
          )}

          <ProductsTable
            products={products}
            loading={loading}
            error={error}
            onRetry={loadProducts}
            onEdit={(p) => setEditingProduct(p)}
            onDelete={handleDelete}
            onAdjustStock={(p) => setAdjustingProduct(p)}
          />

          {!loading && !error && total > 0 && (
            <div className="pagination">
              <span>
                Showing page {page} of {totalPages} ({total} products)
              </span>
              <div className="actions-cell">
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  Previous
                </button>
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  Next
                </button>
              </div>
            </div>
          )}
        </main>
      ) : (
        <main>
          <OrdersView products={products} onInventoryChanged={refreshAll} />
        </main>
      )}

      {editingProduct !== undefined && (
        <ProductFormModal
          product={editingProduct}
          onClose={() => setEditingProduct(undefined)}
          onSaved={refreshAll}
        />
      )}

      {adjustingProduct && (
        <AdjustStockModal
          product={adjustingProduct}
          onClose={() => setAdjustingProduct(null)}
          onSaved={refreshAll}
        />
      )}
    </div>
  );
}
export default App;
