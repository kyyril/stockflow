export type ProductFilter = 'all' | 'active' | 'inactive' | 'low_stock';

export interface Product {
  id: number;
  sku: string;
  name: string;
  price: number;
  stock: number;
  is_active: boolean;
  created_at: string;
  last_movement_at: string | null;
}

export interface ProductListResponse {
  data: Product[];
  page: number;
  limit: number;
  total: number;
}

export interface ProductSummary {
  total_products: number;
  active_products: number;
  total_stock_value: number;
  low_stock_count: number;
}

export interface CreateProductPayload {
  sku: string;
  name: string;
  price: number;
  stock: number;
  is_active: boolean;
}

export interface UpdateProductPayload {
  sku: string;
  name: string;
  price: number;
  is_active: boolean;
}

export interface StockMovement {
  id: number;
  product_id: number;
  type: 'in' | 'out';
  qty: number;
  note: string;
  created_at: string;
}

export interface AdjustStockPayload {
  type: 'in' | 'out';
  qty: number;
  note: string;
}

export interface AdjustStockResponse {
  product: Product;
  movement: StockMovement;
}

export interface OrderItemInput {
  sku: string;
  qty: number;
}

export interface CreateOrderPayload {
  customer: string;
  items: OrderItemInput[];
}

export interface SalesOrderItem {
  id: number;
  order_id: number;
  sku: string;
  qty: number;
  unit_price: number;
}

export interface SalesOrder {
  id: number;
  customer: string;
  status: 'CREATED' | 'CANCELLED';
  total: number;
  created_at: string;
  cancelled_at: string | null;
  items: SalesOrderItem[];
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
    sku?: string;
    available?: number;
  };
}

export interface DailySalesItem {
  sku: string;
  name: string;
  qty_sold: number;
  revenue: number;
}

export interface DailySalesReport {
  date: string;
  order_count: number;
  total_revenue: number;
  top_items: DailySalesItem[];
}
