import type { OrderItemInput } from './types';

export function validatePositiveInt(raw: string, label: string): string | null {
  const num = Number(raw);
  if (!raw.trim() || !Number.isInteger(num) || num <= 0) {
    return `${label} must be a positive integer.`;
  }
  return null;
}

export function validateOrderInput(
  customer: string,
  items: { sku: string; qty: string }[],
): string | null {
  if (!customer.trim()) {
    return 'Customer name is required.';
  }
  if (items.length === 0) {
    return 'Add at least one item to the order.';
  }

  const seen = new Set<string>();
  for (const item of items) {
    const sku = item.sku.trim();
    if (!sku) {
      return 'Every order row must have a SKU selected.';
    }
    if (seen.has(sku)) {
      return `Duplicate SKU in order: ${sku}`;
    }
    seen.add(sku);

    const qtyErr = validatePositiveInt(item.qty, `Quantity for ${sku}`);
    if (qtyErr) {
      return qtyErr;
    }
  }
  return null;
}

export function toOrderItems(items: { sku: string; qty: string }[]): OrderItemInput[] {
  return items.map((item) => ({
    sku: item.sku.trim(),
    qty: Number(item.qty),
  }));
}
