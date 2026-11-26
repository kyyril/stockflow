import { describe, expect, it } from 'vitest';
import { formatIDR, formatRelativeTime } from './format';
import { validateOrderInput, validatePositiveInt } from './validation';

describe('validatePositiveInt', () => {
  it('accepts positive integers', () => {
    expect(validatePositiveInt('1', 'Qty')).toBeNull();
    expect(validatePositiveInt('25', 'Qty')).toBeNull();
  });

  it('rejects zero, negative, decimals, and empty strings', () => {
    expect(validatePositiveInt('0', 'Qty')).not.toBeNull();
    expect(validatePositiveInt('-3', 'Qty')).not.toBeNull();
    expect(validatePositiveInt('1.5', 'Qty')).not.toBeNull();
    expect(validatePositiveInt('', 'Qty')).not.toBeNull();
  });
});

describe('validateOrderInput', () => {
  it('rejects missing customer or empty items', () => {
    expect(validateOrderInput('', [{ sku: 'KRT-A4', qty: '1' }])).not.toBeNull();
    expect(validateOrderInput('PT Maju', [])).not.toBeNull();
  });

  it('rejects duplicate SKUs in a single order', () => {
    const err = validateOrderInput('PT Maju', [
      { sku: 'KRT-A4', qty: '1' },
      { sku: 'KRT-A4', qty: '2' },
    ]);
    expect(err).toContain('Duplicate SKU');
  });

  it('rejects non-positive quantities', () => {
    const err = validateOrderInput('PT Maju', [{ sku: 'KRT-A4', qty: '0' }]);
    expect(err).not.toBeNull();
  });

  it('accepts valid customer and distinct positive items', () => {
    const err = validateOrderInput('PT Maju', [
      { sku: 'KRT-A4', qty: '2' },
      { sku: 'TNR-85A', qty: '1' },
    ]);
    expect(err).toBeNull();
  });
});

describe('formatters', () => {
  it('formats IDR with Rp prefix and thousand separators', () => {
    expect(formatIDR(1234567)).toBe('Rp 1.234.567');
  });

  it('formats relative movement timestamps', () => {
    const now = new Date('2026-11-26T12:00:00Z');
    expect(formatRelativeTime(null, now)).toBe('Never');
    expect(formatRelativeTime('2026-11-26T10:00:00Z', now)).toBe('2h ago');
    expect(formatRelativeTime('2026-11-26T11:45:00Z', now)).toBe('15m ago');
  });
});
