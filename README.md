# StockFlow

Inventory and sales order management for a warehouse supervisor. Single vertical slice: PostgreSQL → Go API → React UI.

## Running locally

**Requirements:** Go 1.25+, Node 18+, Docker (for Postgres).

### 1. Start the database

```bash
docker compose up -d
```

This runs PostgreSQL 16, applies `001_schema.sql` and `002_seed.sql` automatically, and exposes it on port 5432.

### 2. Start the backend

```bash
cd backend
go run ./cmd/server
```

Defaults to `localhost:8080`. Override with `DATABASE_URL` or `PORT` env vars.

### 3. Start the frontend

```bash
cd frontend
npm install
npm run dev
```

Opens at `http://localhost:5173`. Vite proxies `/api/*` to `localhost:8080`, so no CORS config needed in development.

---

## Running tests

```bash
# Backend – unit tests run without Postgres, integration tests skip gracefully if DB is down.
cd backend
go test ./...

# With Postgres running (docker compose up -d), all integration tests including concurrency tests run.
go test -race ./...

# Frontend – pure logic unit tests (validation, formatters).
cd frontend
npm test
```

---

## API examples

```bash
BASE=http://localhost:8080

# List products (search + filter)
curl "$BASE/api/products?search=kertas&filter=active&page=1&limit=10"

# Create product
curl -X POST "$BASE/api/products" \
  -H "Content-Type: application/json" \
  -d '{"sku":"KBL-UTP-305","name":"Kabel LAN Cat6 305m","price":1350000,"stock":5}'

# Update product
curl -X PUT "$BASE/api/products/1" \
  -H "Content-Type: application/json" \
  -d '{"sku":"KRT-A4-80","name":"Kertas HVS A4 80gsm","price":54000,"is_active":true}'

# Delete product (204 if no history, 409 PRODUCT_HAS_HISTORY otherwise)
curl -X DELETE "$BASE/api/products/14"

# Adjust stock (in)
curl -X POST "$BASE/api/products/1/stock" \
  -H "Content-Type: application/json" \
  -d '{"type":"in","qty":50,"note":"Restock from supplier"}'

# Adjust stock (out) – returns 409 INSUFFICIENT_STOCK when stock < qty
curl -X POST "$BASE/api/products/1/stock" \
  -H "Content-Type: application/json" \
  -d '{"type":"out","qty":999,"note":"dispatch"}'

# Movement history
curl "$BASE/api/products/1/movements"

# Product summary (for dashboard cards)
curl "$BASE/api/products/summary"

# Create sales order
curl -X POST "$BASE/api/orders" \
  -H "Content-Type: application/json" \
  -d '{"customer":"PT Maju Jaya","items":[{"sku":"KRT-A4-80","qty":5},{"sku":"STP-HD-10","qty":2}]}'

# Get order detail
curl "$BASE/api/orders/1"

# Cancel order (restores stock)
curl -X POST "$BASE/api/orders/1/cancel"
```

---

## Design decisions

**Stock guard inside the UPDATE, not SELECT-then-UPDATE.**
`UPDATE products SET stock = stock - $n WHERE id = $id AND stock >= $n` — the predicate and the write happen atomically in one statement. No separate lock is needed; the database serializes conflicting writers naturally. `go test -race` with 15 goroutines competing for 5 units confirms no oversell.

**Deterministic SKU ordering in multi-item orders.**
When creating an order, items are sorted by SKU before the loop that locks and decrements each row. This prevents deadlocks when two concurrent orders touch the same set of SKUs in opposite order.

**`last_movement_at` derived at query time.**
Rather than maintaining a denormalized column on `products`, the list endpoint joins against `MAX(created_at)` from `stock_movements`. Simpler to keep correct under concurrent writes; acceptable for the data volumes here.

**Integer money (IDR, no floats).**
All prices and totals are stored and transmitted as plain integers (cents-free IDR). `total` is computed server-side from `unit_price * qty` per item; the client never supplies prices.

**No ORM, no code-generation.**
Raw `pgx/v5` with explicit SQL. Each query is readable at the call site, and the transaction boundaries are explicit and easy to audit.

**Single API client module on the frontend.**
`src/api/client.ts` owns every `fetch` call and parses the error envelope into typed `ApiError` objects with `code`, `sku`, and `available` fields. Components never build URLs or inspect raw HTTP responses.

**Vite proxy for local development.**
`/api/*` → `http://localhost:8080` via Vite's built-in proxy. No CORS middleware needed during development; the backend ships a permissive CORS header anyway for flexibility.

---

## What I would improve next

- Run database migrations with a proper migration tool (golang-migrate) rather than relying on Docker's `initdb` ordering, so migrations work against an already-running database.
- Add an `Idempotency-Key` header on `POST /api/orders` backed by a `idempotency_keys` table so network retries never double-create an order.
- Pagination on the Orders list (currently fixed at 25).
- Add `GET /api/reports/daily-sales?date=` and wire it to a summary card.
- Run the backend inside Docker Compose so the whole stack starts with one command.
- Add `created_at` index on `sales_orders` for the daily-sales report query.

---

## Hours spent

~4 hours: 16:15 – 20:15 WIB.
