import { useEffect, useState, type FormEvent } from 'react';
import { adjustStock, ApiError, listMovements } from '../api/client';
import { formatRelativeTime } from '../format';
import type { Product, StockMovement } from '../types';
import { validatePositiveInt } from '../validation';

interface AdjustStockModalProps {
  product: Product;
  onClose: () => void;
  onSaved: () => void;
}

export function AdjustStockModal({ product, onClose, onSaved }: AdjustStockModalProps) {
  const [direction, setDirection] = useState<'in' | 'out'>('in');
  const [qty, setQty] = useState('1');
  const [note, setNote] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [movements, setMovements] = useState<StockMovement[]>([]);
  const [loadingMovements, setLoadingMovements] = useState(true);

  useEffect(() => {
    let active = true;
    listMovements(product.id)
      .then((res) => {
        if (active) setMovements(res.data.slice(0, 5));
      })
      .catch(() => {
        // Keep modal usable even if history preview fails.
      })
      .finally(() => {
        if (active) setLoadingMovements(false);
      });
    return () => {
      active = false;
    };
  }, [product.id]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);

    const qtyErr = validatePositiveInt(qty, 'Quantity');
    if (qtyErr) {
      setError(qtyErr);
      return;
    }

    setSubmitting(true);
    try {
      await adjustStock(product.id, {
        type: direction,
        qty: Number(qty),
        note: note.trim(),
      });
      onSaved();
      onClose();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'INSUFFICIENT_STOCK') {
        setError(`Insufficient stock: only ${err.available ?? 0} available.`);
      } else if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Failed to adjust stock.');
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true">
      <div className="modal">
        <h2>
          Adjust Stock — <span className="mono">{product.sku}</span>
        </h2>
        <div className="topbar-sub" style={{ marginBottom: 12 }}>
          {product.name} (current stock: <strong>{product.stock}</strong>)
        </div>

        {error && (
          <div className="alert-error" role="alert">
            <span>{error}</span>
          </div>
        )}

        <form onSubmit={handleSubmit}>
          <div className="field">
            <label htmlFor="adj-dir">Direction</label>
            <select
              id="adj-dir"
              className="select"
              value={direction}
              onChange={(e) => setDirection(e.target.value as 'in' | 'out')}
              disabled={submitting}
            >
              <option value="in">Stock In (+)</option>
              <option value="out">Stock Out (-)</option>
            </select>
          </div>
          <div className="field">
            <label htmlFor="adj-qty">Quantity</label>
            <input
              id="adj-qty"
              type="number"
              min={1}
              step={1}
              className="input"
              value={qty}
              onChange={(e) => setQty(e.target.value)}
              disabled={submitting}
            />
          </div>
          <div className="field">
            <label htmlFor="adj-note">Note</label>
            <input
              id="adj-note"
              className="input"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="e.g. Restock from supplier"
              disabled={submitting}
            />
          </div>

          <div className="modal-footer">
            <button type="button" className="btn" onClick={onClose} disabled={submitting}>
              Cancel
            </button>
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              {submitting ? 'Saving...' : 'Apply Adjustment'}
            </button>
          </div>
        </form>

        <div className="movement-preview">
          <div className="card-label" style={{ marginBottom: 6 }}>
            Recent Movements
          </div>
          {loadingMovements ? (
            <div className="topbar-sub">Loading history...</div>
          ) : movements.length === 0 ? (
            <div className="topbar-sub">No movements recorded yet.</div>
          ) : (
            <ul className="movement-list">
              {movements.map((m) => (
                <li key={m.id}>
                  <span className={m.type === 'in' ? 'mov-in' : 'mov-out'}>
                    {m.type === 'in' ? '+' : '-'}
                    {m.qty}
                  </span>{' '}
                  <span>{m.note || '(no note)'}</span>
                  <span className="topbar-sub">{formatRelativeTime(m.created_at)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  );
}
