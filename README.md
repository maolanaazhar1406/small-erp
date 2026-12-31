# 🏢 Small ERP System

A fully functional, containerized Small ERP (Enterprise Resource Planning) application built with **Go** and **PostgreSQL**. This project demonstrates practical backend engineering skills including API development, database design, transaction management, business logic implementation, containerization, and testing.

## 📋 Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Technology Stack](#technology-stack)
- [Architecture](#architecture)
- [Project Structure](#project-structure)
- [Getting Started](#getting-started)
- [API Documentation](#api-documentation)
- [Demo Accounts](#demo-accounts)
- [Testing](#testing)
- [Deployment](#deployment)
- [Known Limitations](#known-limitations)

## Overview

This Small ERP system addresses common business operations for small to medium enterprises:

- **Procurement** — Purchase order management, goods receipt processing, supplier management
- **Sales** — Sales order management, goods delivery, customer management
- **Inventory** — Real-time stock tracking, movement history, stock adjustments
- **Finance** — Double-entry accounting, accounts payable/receivable, payment processing
- **Reporting** — Sales, purchase, inventory, P&L, balance sheet, and cash flow reports

## Features

### Authentication & Authorization
- JWT-based authentication
- Role-Based Access Control (RBAC) with 3 default roles: Admin, Manager, Staff
- 41 granular permissions covering all modules (termasuk `purchases:delete`, `sales:delete`, `purchases:approve`, `sales:approve`, `finance:approve`, dan `audit:read`)
- Secure password hashing with bcrypt

### Master Data Management
- Products with categories and units of measurement
- Customers and suppliers with contact information
- Full CRUD operations with validation

### Procurement Module
- Purchase order creation with multiple line items
- Status workflow: Draft → Confirmed → Received / Cancelled
- Goods receipt processing with automatic:
  - Inventory updates
  - Accounts Payable creation
  - Double-entry journal entries (Debit Inventory, Credit AP)
- Duplicate receipt prevention
- Goods receipt update terbatas (tanggal & catatan) serta delete dengan pembalikan stok, AP, dan jurnal (ditolak bila ada bukti pembayaran)
- Retur pembelian dengan workflow approval (`pending` → `approved`/`rejected`) dan pengembalian dana terpisah

### Inventory Management
- Real-time stock balance tracking
- Stock movement history with reference tracking
- Stock adjustments with audit trail
- Inisialisasi stok per gudang otomatis saat produk baru dibuat
- Insufficient stock validation

### Sales Module
- Sales order creation with multiple line items
- Status workflow: Draft → Confirmed → Delivered / Cancelled
- Delivery processing with automatic:
  - Inventory deduction (with stock validation)
  - Accounts Receivable creation
  - Double-entry journal entries (Debit AR, Credit Revenue + Debit COGS, Credit Inventory)
- Retur penjualan dengan workflow approval dan pembalikan stok/AR/jurnal saat disetujui
- Sales order yang memiliki transaksi/bukti pembayaran tidak dapat dihapus

### Finance & Accounting
- Chart of Accounts (COA) management
- Manual journal entry creation with balance validation
- Accounts Payable/Receivable tracking
- Payment processing (AP & AR) with:
  - Partial and full payment support
  - Automatic status updates
  - Workflow approval pembayaran (`pending` → `approved`); jurnal/AP/AR baru diproses saat approved sehingga neraca hanya mencerminkan pembayaran yang sudah disetujui
  - Pembayaran approved tidak dapat diubah/dihapus; pembayaran pending dapat diubah metadata atau dihapus
- Audit log aktivitas mutasi API (dapat dibaca admin melalui `GET /api/v1/audit-logs`)

### Reporting
- Sales report (by date range)
- Purchase report (by date range)
- Inventory valuation report
- Stock movement report
- Accounts Payable aging report
- Accounts Receivable aging report
- Cash flow report
- Profit & Loss statement
- Balance Sheet (follows accounting equation: Assets = Liabilities + Equity)

## Technology Stack

| Component | Technology |
|-----------|-----------|
| Language | Go 1.22+ |
| Database | PostgreSQL 16 |
| Router | chi v5 |
| DB Driver | pgx/v5 |
| Auth | JWT (golang-jwt/jwt/v5) |
| Password | bcrypt |
| Migrations | golang-migrate |
| Logging | slog (stdlib) |
| Container | Docker + Docker Compose |

## Architecture

**Database schema layout:** seluruh tabel aplikasi ERP berada di schema PostgreSQL `erp` (migrasi `000013`). Schema `public` hanya untuk objek sistem/extension dan tabel internal migrasi (`schema_migrations`), sedangkan schema `hr` disiapkan untuk modul HRIS berikutnya. Koneksi aplikasi memakai `DB_SEARCH_PATH=erp,public`, sehingga query repository tetap dapat memakai nama tabel tanpa prefix; migrasi baru wajib menulis nama schema secara eksplisit (mis. `erp.products`, `hr.workers`).

```
┌──────────────────────────────────────────────────┐
│                   HTTP Client                     │
└──────────────────────┬───────────────────────────┘
                       │
┌──────────────────────▼───────────────────────────┐
│              Middleware Layer                      │
│  (Logger → Recovery → Auth → RBAC)               │
└──────────────────────┬───────────────────────────┘
                       │
┌──────────────────────▼───────────────────────────┐
│               Handler Layer                       │
│  (Request validation, response formatting)        │
└──────────────────────┬───────────────────────────┘
                       │
┌──────────────────────▼───────────────────────────┐
│             Repository Layer                      │
│  (Database queries, transactions, business logic) │
└──────────────────────┬───────────────────────────┘
                       │
┌──────────────────────▼───────────────────────────┐
│            PostgreSQL Database                    │
│  (20+ tables, constraints, indexes)              │
└──────────────────────────────────────────────────┘
```

## Project Structure

```
├── cmd/server/main.go           # Application entry point
├── internal/
│   ├── config/                  # Environment configuration
│   ├── database/                # PostgreSQL connection pool
│   ├── middleware/              # Auth, RBAC, logging, recovery
│   ├── model/                   # Data models and request/response types
│   ├── handler/                 # HTTP request handlers
│   ├── repository/              # Database operations and business logic
│   └── router/                  # Route definitions
├── migrations/                  # Database schema and seed data
├── tests/smoke/                 # Smoke tests
├── scripts/                     # Utility scripts
├── Dockerfile                   # Multi-stage Go build
├── compose.yaml                 # Docker Compose orchestration
├── Makefile                     # Common development commands
└── .env.example                 # Environment variable template
```

## Getting Started

### Prerequisites

- Docker and Docker Compose
- Go 1.22+ (for local development)

### Quick Start

1. **Clone the repository**
   ```bash
   git clone https://github.com/user/small-erp.git
   cd small-erp
   ```

2. **Start the application**
   ```bash
   docker compose up -d --build
   ```
   This will:
   - Start PostgreSQL 16
   - Run database migrations (schema + seed data)
   - Build and start the Go application

3. **Verify the application is running**
   ```bash
   curl http://localhost:8080/health
   ```

4. **Login to get a JWT token**
   ```bash
   curl -X POST http://localhost:8080/api/v1/auth/login \
     -H "Content-Type: application/json" \
     -d '{"username": "admin", "password": "admin123"}'
   ```

### Local Development

```bash
# Copy environment file
cp .env.example .env

# Start only the database
docker compose up -d db

# Run migrations
make migrate-up

# Build and run locally
make run
```

## API Documentation

### Base URL
```
http://localhost:8080/api/v1
```

### Response Format
All endpoints return a consistent JSON format:
```json
{
  "success": true,
  "message": "Description of the result",
  "data": { },
  "meta": { "page": 1, "per_page": 20, "total": 100 }
}
```

### Authentication
Include the JWT token in the `Authorization` header:
```
Authorization: Bearer <token>
```

### Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Health check |
| POST | `/api/v1/auth/login` | User login |
| **Users & Roles** | | |
| GET/POST | `/api/v1/users` | List/Create users |
| GET/PUT/DELETE | `/api/v1/users/{id}` | Get/Update/Delete user |
| GET/POST | `/api/v1/roles` | List/Create roles |
| GET/PUT/DELETE | `/api/v1/roles/{id}` | Get/Update/Delete role |
| **Master Data** | | |
| GET/POST | `/api/v1/products` | List/Create products |
| GET/PUT/DELETE | `/api/v1/products/{id}` | Get/Update/Delete product |
| GET/POST | `/api/v1/product-categories` | List/Create categories |
| GET/POST | `/api/v1/units` | List/Create units |
| GET/POST | `/api/v1/customers` | List/Create customers |
| GET/POST | `/api/v1/suppliers` | List/Create suppliers |
| **Procurement** | | |
| GET/POST | `/api/v1/purchase-orders` | List/Create POs |
| GET/PUT/DELETE | `/api/v1/purchase-orders/{id}` | Get/Update/Delete PO (delete: `draft`/`cancelled`) |
| PATCH | `/api/v1/purchase-orders/{id}/status` | Update PO status |
| GET/POST | `/api/v1/goods-receipts` | List/Create goods receipts |
| GET/PUT/DELETE | `/api/v1/goods-receipts/{id}` | Get/Update metadata/Delete goods receipt (dengan reversal stok, AP, jurnal) |
| GET/POST | `/api/v1/purchase-returns` | List/Create purchase returns |
| GET/PUT/DELETE | `/api/v1/purchase-returns/{id}` | Get/Update/Delete pending purchase return |
| PATCH | `/api/v1/purchase-returns/{id}/status` | Approve/reject purchase return (`purchases:approve`) |
| **Inventory** | | |
| GET | `/api/v1/inventory` | Stock balances with `available_quantity` after draft/confirmed SO reservations |
| GET | `/api/v1/inventory/movements` | Stock movement history |
| POST | `/api/v1/inventory/adjustments` | Create stock adjustment |
| **Sales** | | |
| GET/POST | `/api/v1/sales-orders` | List/Create SOs |
| GET/PUT/DELETE | `/api/v1/sales-orders/{id}` | Get/Update/Delete SO (delete: `draft`/`cancelled`) |
| PATCH | `/api/v1/sales-orders/{id}/status` | Update SO status |
| GET/POST | `/api/v1/sales-returns` | List/Create sales returns |
| GET/PUT/DELETE | `/api/v1/sales-returns/{id}` | Get/Update/Delete pending sales return |
| PATCH | `/api/v1/sales-returns/{id}/status` | Approve/reject sales return (`sales:approve`) |
| **Finance** | | |
| GET/POST | `/api/v1/accounts` | Chart of Accounts |
| PUT/DELETE | `/api/v1/accounts/{id}` | Update account / delete akun yang belum dipakai |
| GET/POST | `/api/v1/journal-entries` | Manual journal entries |
| PUT/DELETE | `/api/v1/journal-entries/{id}` | Update/Delete jurnal manual (jurnal sistem ditolak `409`) |
| GET/POST | `/api/v1/opening-balance` | Opening balance / saldo awal |
| PUT/DELETE | `/api/v1/opening-balance/{id}` | Update/Delete saldo awal |
| GET/POST | `/api/v1/payments` | Payment processing (status awal `pending`) |
| PUT/DELETE | `/api/v1/payments/{id}` | Update metadata pembayaran pending / delete pembayaran pending |
| PATCH | `/api/v1/payments/{id}/status` | Approve payment (`finance:approve`), menerapkan AP/AR + jurnal |
| GET/POST | `/api/v1/return-refunds` | Return refunds |
| PUT/DELETE | `/api/v1/return-refunds/{id}` | Update/Delete return refund dengan sinkronisasi jurnal & status refund |
| GET | `/api/v1/accounts-payable` | Accounts Payable |
| GET | `/api/v1/accounts-receivable` | Accounts Receivable |
| GET | `/api/v1/audit-logs` | Audit log aktivitas mutasi (`audit:read`, admin) |
| **Reports** | | |
| GET | `/api/v1/reports/sales` | Sales report |
| GET | `/api/v1/reports/purchases` | Purchase report |
| GET | `/api/v1/reports/inventory` | Inventory report |
| GET | `/api/v1/reports/stock-movements` | Stock movements |
| GET | `/api/v1/reports/accounts-payable` | AP report |
| GET | `/api/v1/reports/accounts-receivable` | AR report |
| GET | `/api/v1/reports/cash-flow` | Cash flow |
| GET | `/api/v1/reports/profit-loss` | Profit & Loss |
| GET | `/api/v1/reports/balance-sheet?as_of_date=YYYY-MM-DD` | Balance Sheet as of a date |

### Example: Full Procurement Workflow

```bash
# 1. Login
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"admin123"}' | jq -r '.data.token')

# 2. Create Purchase Order
curl -X POST http://localhost:8080/api/v1/purchase-orders \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "supplier_id": 1,
    "order_date": "2024-01-15",
    "items": [
      {"product_id": 1, "quantity": 10, "unit_price": 12000000}
    ]
  }'

# 3. Confirm PO
curl -X PATCH http://localhost:8080/api/v1/purchase-orders/1/status \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"status": "confirmed"}'

# 4. Receive Goods (creates inventory + AP + journal entry)
curl -X POST http://localhost:8080/api/v1/goods-receipts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "po_id": 1,
    "warehouse_id": 1,
    "receipt_date": "2024-01-16",
    "items": [
      {"po_item_id": 1, "product_id": 1, "quantity_received": 10}
    ]
  }'

# 5. Pay supplier
curl -X POST http://localhost:8080/api/v1/payments \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "payment_type": "payable",
    "reference_id": 1,
    "amount": 120000000,
    "payment_date": "2024-01-20",
    "payment_method": "bank_transfer"
  }'
```

## Demo Accounts

| Username | Password | Role | Access |
|----------|----------|------|--------|
| `admin` | `admin123` | Admin | Full access to all modules |
| `manager` | `manager123` | Manager | Read/write except user management |
| `staff` | `staff123` | Staff | Read access + create sales/purchases |

## Testing

### Run Smoke Tests
```bash
# Start the application first
docker compose up --build -d

# Wait for startup, then run smoke tests
go test ./tests/smoke/... -v -tags=smoke -count=1
```

### Smoke tests cover:
- Health check & database connectivity
- Authentication (login, token validation)
- Authorization (RBAC permission checks)
- Master data CRUD operations
- Full procurement workflow (PO → GR → Inventory → AP)
- Full sales workflow (SO → Delivery → Inventory → AR)
- Payment processing (AP and AR)
- All report endpoints (termasuk laporan retur)
- Insufficient stock rejection
- Unauthorized access denial & audit log permission
- CRUD/update/delete transaksi, reversal stok/AP/AR/jurnal, approval retur, jurnal, saldo awal, COA, pembayaran, dan return refund (integration test)

## Deployment

### Docker (Recommended)
```bash
docker compose up --build -d
```

### Environment Variables
See `.env.example` for all configuration options. Key variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_PORT` | `8080` | Application port |
| `DB_HOST` | `db` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `erp_user` | Database user |
| `DB_PASSWORD` | `erp_password` | Database password |
| `DB_NAME` | `erp_db` | Database name |
| `DB_SEARCH_PATH` | `erp,public` | PostgreSQL search path aplikasi; tabel ERP berada di schema `erp` |
| `JWT_SECRET` | - | JWT signing secret (**change in production!**) |
| `JWT_EXPIRY_HOURS` | `24` | Token expiry in hours |

## Known Limitations

- **Single currency** — All amounts are in a single currency (no multi-currency support)
- **No partial goods receipt** — Goods receipt receives the full PO in one transaction
- **No product variants** — Products don't have variants (size, color, etc.)
- **Basic reporting** — Reports use simple SQL queries without caching
- **No file uploads** — No support for document attachments
- **No email notifications** — No email/notification system

### Future Improvements
- Implement partial goods receipts
- Add product images and variants
- Add data export (CSV, PDF)
- Implement caching layer for reports
- Add WebSocket for real-time inventory updates
- Implement multi-currency support

## License

MIT License
