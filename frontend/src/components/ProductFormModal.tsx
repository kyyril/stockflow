import { useState, type FormEvent } from 'react';
import { ApiError, createProduct, updateProduct } from '../api/client';
import type { Product } from '../types';

interface ProductFormModalProps {
  product: Product | null;
  onClose: () => void;
  onSaved: () => void;
}

export function ProductFormModal({ product, onClose, onSaved }: ProductFormModalProps) {
  const isEdit = product !== null;
  const [sku, setSku] = useState(product?.sku ?? '');
  const [name, setName] = useState(product?.name ?? '');
  const [price, setPrice] = useState(product ? String(product.price) : '');
  const [stock, setStock] = useState(product ? String(product.stock) : '0');
  const [isActive, setIsActive] = useState(product?.is_active ?? true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);

    const parsedPrice = Number(price);
    const parsedStock = Number(stock);

    if (!sku.trim() || !name.trim()) {
      setError('SKU and Name are required.');
      return;
    }
    if (!Number.isInteger(parsedPrice) || parsedPrice < 0) {
      setError('Price must be a non-negative integer (IDR).');
      return;
    }
    if (!isEdit && (!Number.isInteger(parsedStock) || parsedStock < 0)) {
      setError('Initial stock must be a non-negative integer.');
      return;
    }

    setSubmitting(true);
    try {
      if (isEdit && product) {
        await updateProduct(product.id, {
          sku: sku.trim(),
          name: name.trim(),
          price: parsedPrice,
          is_active: isActive,
        });
      } else {
        await createProduct({
          sku: sku.trim(),
          name: name.trim(),
          price: parsedPrice,
          stock: parsedStock,
          is_active: isActive,
        });
      }
      onSaved();
      onClose();
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Failed to save product.');
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true">
      <div className="modal">
        <h2>{isEdit ? 'Edit Product' : 'Add Product'}</h2>
        {error && <div className="alert-error">{error}</div>}
        <form onSubmit={handleSubmit}>
          <div className="field">
            <label htmlFor="prod-sku">SKU</label>
            <input
              id="prod-sku"
              className="input"
              value={sku}
              onChange={(e) => setSku(e.target.value)}
              placeholder="e.g. KRT-A4-80"
              disabled={submitting}
            />
          </div>
          <div className="field">
            <label htmlFor="prod-name">Name</label>
            <input
              id="prod-name"
              className="input"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Product name"
              disabled={submitting}
            />
          </div>
          <div className="field">
            <label htmlFor="prod-price">Price (IDR)</label>
            <input
              id="prod-price"
              type="number"
              min={0}
              step={1}
              className="input"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
              disabled={submitting}
            />
          </div>
          {!isEdit && (
            <div className="field">
              <label htmlFor="prod-stock">Initial Stock</label>
              <input
                id="prod-stock"
                type="number"
                min={0}
                step={1}
                className="input"
                value={stock}
                onChange={(e) => setStock(e.target.value)}
                disabled={submitting}
              />
            </div>
          )}
          <div className="field">
            <label>
              <input
                type="checkbox"
                checked={isActive}
                onChange={(e) => setIsActive(e.target.checked)}
                disabled={submitting}
              />{' '}
              Active
            </label>
          </div>
          <div className="modal-footer">
            <button type="button" className="btn" onClick={onClose} disabled={submitting}>
              Cancel
            </button>
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              {submitting ? 'Saving...' : 'Save'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
