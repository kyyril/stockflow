import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { ApiError, cancelOrder, createOrder, getOrder, listOrders } from '../api/client';
import { formatIDR, formatRelativeTime } from '../format';
import type { Product, SalesOrder } from '../types';
import { toOrderItems, validateOrderInput } from '../validation';

interface OrdersViewProps {
  products: Product[];
  onInventoryChanged: () => void;
}

interface DraftItem {
  sku: string;
  qty: string;
}

export function OrdersView({ products, onInventoryChanged }: OrdersViewProps) {
  const [orders, setOrders] = useState<SalesOrder[]>([]);
  const [loadingOrders, setLoadingOrders] = useState(true);
  const [ordersError, setOrdersError] = useState<string | null>(null);

  const [selectedOrder, setSelectedOrder] = useState<SalesOrder | null>(null);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [cancelling, setCancelling] = useState(false);

  const [customer, setCustomer] = useState('');
  const [items, setItems] = useState<DraftItem[]>([{ sku: '', qty: '1' }]);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [failedSKU, setFailedSKU] = useState<string | null>(null);

  const loadOrders = useCallback(async () => {
    setLoadingOrders(true);
    setOrdersError(null);
    try {
      const res = await listOrders(25);
      setOrders(res.data);
    } catch (err) {
      setOrdersError(err instanceof Error ? err.message : 'Failed to load orders.');
    } finally {
      setLoadingOrders(false);
    }
  }, []);

  useEffect(() => {
    void loadOrders();
  }, [loadOrders]);

  async function openOrderDetail(id: number) {
    setLoadingDetail(true);
    try {
      const order = await getOrder(id);
      setSelectedOrder(order);
    } catch (err) {
      setOrdersError(err instanceof Error ? err.message : 'Failed to load order detail.');
    } finally {
      setLoadingDetail(false);
    }
  }

  async function handleCreateOrder(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    setFailedSKU(null);

    const validationErr = validateOrderInput(customer, items);
    if (validationErr) {
      setFormError(validationErr);
      return;
    }

    setSubmitting(true);
    try {
      const created = await createOrder({
        customer: customer.trim(),
        items: toOrderItems(items),
      });
      setCustomer('');
      setItems([{ sku: '', qty: '1' }]);
      setSelectedOrder(created);
      onInventoryChanged();
      void loadOrders();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'INSUFFICIENT_STOCK') {
        setFailedSKU(err.sku ?? null);
        setFormError(
          `Insufficient stock for ${err.sku ?? 'item'}: only ${err.available ?? 0} available.`,
        );
      } else if (err instanceof ApiError) {
        setFormError(err.message);
      } else {
        setFormError('Failed to create order.');
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function handleCancelOrder(order: SalesOrder) {
    if (!window.confirm(`Cancel order #${order.id} for ${order.customer}? Stock will be restored.`)) {
      return;
    }
    setCancelling(true);
    try {
      const updated = await cancelOrder(order.id);
      setSelectedOrder(updated);
      onInventoryChanged();
      void loadOrders();
    } catch (err) {
      setOrdersError(err instanceof Error ? err.message : 'Failed to cancel order.');
    } finally {
      setCancelling(false);
    }
  }

  function updateItem(index: number, patch: Partial<DraftItem>) {
    setItems((prev) => prev.map((it, i) => (i === index ? { ...it, ...patch } : it)));
    setFailedSKU(null);
  }

  return (
    <div className="orders-grid">
      <section className="card">
        <h2 style={{ marginTop: 0, fontSize: 16 }}>Create Sales Order</h2>
        {formError && (
          <div className="alert-error" role="alert">
            <span>{formError}</span>
          </div>
        )}
        <form onSubmit={handleCreateOrder}>
          <div className="field">
            <label htmlFor="ord-customer">Customer</label>
            <input
              id="ord-customer"
              className="input"
              value={customer}
              onChange={(e) => setCustomer(e.target.value)}
              placeholder="e.g. PT Maju Jaya"
              disabled={submitting}
            />
          </div>

          <div className="field">
            <label>Items</label>
            {items.map((item, idx) => {
              const isHighlighted = failedSKU !== null && item.sku.trim() === failedSKU;
              return (
                <div
                  key={idx}
                  className={`order-item-row ${isHighlighted ? 'row-error' : ''}`}
                >
                  <select
                    className="select"
                    value={item.sku}
                    onChange={(e) => updateItem(idx, { sku: e.target.value })}
                    disabled={submitting}
                  >
                    <option value="">Select SKU...</option>
                    {products.map((p) => (
                      <option key={p.id} value={p.sku}>
                        {p.sku} — {p.name} (stock: {p.stock})
                      </option>
                    ))}
                  </select>
                  <input
                    type="number"
                    min={1}
                    step={1}
                    className="input qty-input"
                    value={item.qty}
                    onChange={(e) => updateItem(idx, { qty: e.target.value })}
                    disabled={submitting}
                  />
                  {items.length > 1 && (
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() => setItems((prev) => prev.filter((_, i) => i !== idx))}
                      disabled={submitting}
                    >
                      Remove
                    </button>
                  )}
                </div>
              );
            })}
            <button
              type="button"
              className="btn btn-sm"
              onClick={() => setItems((prev) => [...prev, { sku: '', qty: '1' }])}
              disabled={submitting}
            >
              + Add Item
            </button>
          </div>

          <button type="submit" className="btn btn-primary" disabled={submitting}>
            {submitting ? 'Creating Order...' : 'Create Order'}
          </button>
        </form>
      </section>

      <section>
        {selectedOrder && (
          <div className="card" style={{ marginBottom: 16 }}>
            <div className="toolbar" style={{ marginBottom: 8 }}>
              <div>
                <strong>Order #{selectedOrder.id}</strong> — {selectedOrder.customer}
              </div>
              <span
                className={`badge ${
                  selectedOrder.status === 'CREATED' ? 'badge-active' : 'badge-inactive'
                }`}
              >
                {selectedOrder.status}
              </span>
            </div>

            {loadingDetail ? (
              <div className="topbar-sub">Loading order items...</div>
            ) : (
              <>
                <div className="table-wrap" style={{ marginBottom: 12 }}>
                  <table>
                    <thead>
                      <tr>
                        <th>SKU</th>
                        <th className="num">Qty</th>
                        <th className="num">Unit Price</th>
                        <th className="num">Subtotal</th>
                      </tr>
                    </thead>
                    <tbody>
                      {selectedOrder.items.map((it) => (
                        <tr key={it.id}>
                          <td className="mono">{it.sku}</td>
                          <td className="num">{it.qty}</td>
                          <td className="num">{formatIDR(it.unit_price)}</td>
                          <td className="num">{formatIDR(it.qty * it.unit_price)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                <div className="toolbar" style={{ marginBottom: 0 }}>
                  <strong>Total: {formatIDR(selectedOrder.total)}</strong>
                  {selectedOrder.status === 'CREATED' && (
                    <button
                      type="button"
                      className="btn btn-sm btn-danger"
                      disabled={cancelling}
                      onClick={() => handleCancelOrder(selectedOrder)}
                    >
                      {cancelling ? 'Cancelling...' : 'Cancel Order'}
                    </button>
                  )}
                </div>
              </>
            )}
          </div>
        )}

        <div className="card">
          <h2 style={{ marginTop: 0, fontSize: 16 }}>Recent Orders</h2>
          {ordersError && (
            <div className="alert-error" role="alert">
              <span>{ordersError}</span>
              <button type="button" className="btn btn-sm" onClick={loadOrders}>
                Retry
              </button>
            </div>
          )}
          {loadingOrders ? (
            <div className="topbar-sub">Loading orders...</div>
          ) : orders.length === 0 ? (
            <div className="topbar-sub">No sales orders yet.</div>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Customer</th>
                    <th>Status</th>
                    <th className="num">Total</th>
                    <th>Created</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  {orders.map((o) => (
                    <tr key={o.id}>
                      <td className="mono">#{o.id}</td>
                      <td>{o.customer}</td>
                      <td>
                        <span
                          className={`badge ${
                            o.status === 'CREATED' ? 'badge-active' : 'badge-inactive'
                          }`}
                        >
                          {o.status}
                        </span>
                      </td>
                      <td className="num">{formatIDR(o.total)}</td>
                      <td>{formatRelativeTime(o.created_at)}</td>
                      <td>
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => openOrderDetail(o.id)}
                        >
                          View
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
