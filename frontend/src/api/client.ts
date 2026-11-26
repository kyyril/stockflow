import type {
  AdjustStockPayload,
  AdjustStockResponse,
  ApiErrorEnvelope,
  CreateOrderPayload,
  CreateProductPayload,
  DailySalesReport,
  Product,
  ProductFilter,
  ProductListResponse,
  ProductSummary,
  SalesOrder,
  StockMovement,
  UpdateProductPayload,
} from '../types';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly sku?: string;
  readonly available?: number;

  constructor(status: number, code: string, message: string, sku?: string, available?: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.sku = sku;
    this.available = available;
  }
}

const API_BASE = import.meta.env.VITE_API_BASE ?? '';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (init?.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(`${API_BASE}${path}`, { ...init, headers });

  if (!res.ok) {
    let envelope: ApiErrorEnvelope | null = null;
    try {
      envelope = (await res.json()) as ApiErrorEnvelope;
    } catch {
      // Non-JSON error body falls back to status text below.
    }
    const err = envelope?.error;
    throw new ApiError(
      res.status,
      err?.code ?? 'HTTP_ERROR',
      err?.message ?? (res.statusText || `Request failed (${res.status})`),
      err?.sku,
      err?.available,
    );
  }

  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export function listProducts(params: {
  search?: string;
  filter?: ProductFilter;
  page?: number;
  limit?: number;
}): Promise<ProductListResponse> {
  const q = new URLSearchParams();
  if (params.search) q.set('search', params.search);
  if (params.filter && params.filter !== 'all') q.set('filter', params.filter);
  if (params.page) q.set('page', String(params.page));
  if (params.limit) q.set('limit', String(params.limit));
  const qs = q.toString();
  return request<ProductListResponse>(`/api/products${qs ? `?${qs}` : ''}`);
}

export function getProductSummary(): Promise<ProductSummary> {
  return request<ProductSummary>('/api/products/summary');
}

export function createProduct(payload: CreateProductPayload): Promise<Product> {
  return request<Product>('/api/products', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateProduct(id: number, payload: UpdateProductPayload): Promise<Product> {
  return request<Product>(`/api/products/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteProduct(id: number): Promise<void> {
  return request<void>(`/api/products/${id}`, { method: 'DELETE' });
}

export function adjustStock(id: number, payload: AdjustStockPayload): Promise<AdjustStockResponse> {
  return request<AdjustStockResponse>(`/api/products/${id}/stock`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function listMovements(id: number): Promise<{ data: StockMovement[] }> {
  return request<{ data: StockMovement[] }>(`/api/products/${id}/movements`);
}

export function listOrders(limit = 20): Promise<{ data: SalesOrder[] }> {
  return request<{ data: SalesOrder[] }>(`/api/orders?limit=${limit}`);
}

export function createOrder(payload: CreateOrderPayload): Promise<SalesOrder> {
  return request<SalesOrder>('/api/orders', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function getOrder(id: number): Promise<SalesOrder> {
  return request<SalesOrder>(`/api/orders/${id}`);
}

export function cancelOrder(id: number): Promise<SalesOrder> {
  return request<SalesOrder>(`/api/orders/${id}/cancel`, {
    method: 'POST',
  });
}

export function getDailySales(date: string): Promise<DailySalesReport> {
  return request<DailySalesReport>(`/api/reports/daily-sales?date=${encodeURIComponent(date)}`);
}
