# Changelog

Dokumen ini mencatat perubahan proyek secara kronologis. Format mengikuti prinsip Keep a Changelog.

## Unreleased

### 2026-12-28 — Tambahan dokumentasi agent dan riwayat perubahan

- **Added**
  - `AGENTS.md` sebagai panduan arsitektur, aturan perubahan, verifikasi, dan pemeliharaan dokumen.
  - `CHANGELOG.md` sebagai catatan tunggal untuk setiap update project.
- **Changed**
  - Prosedur pengerjaan perubahan wajib mencatat fitur, bug fix, infrastructure, security, testing, dan dokumentasi.
- **Checklist**
  - Checklist pertama pada `AGENTS.md` telah diverifikasi: perubahan saat ini hanya mencakup dokumentasi dan tidak mengubah kode aplikasi.

### 2026-12-28 — Dokumentasi hasil analisis project

- **Validation**
  - `go test ./... -count=1` lulus.
  - Build server berhasil.
  - Docker Compose berhasil membangun PostgreSQL, migration, dan aplikasi.
  - Migration versi 1 dan 2 berhasil dijalankan.
  - Health check dan login admin berhasil.
  - Seluruh smoke test lulus untuk workflow procurement, sales, payment, report, RBAC, dan insufficient stock.
- **Known Issues**
  - Tabel `audit_logs` belum dibuat karena `audit_logs.up.sql` tidak mengikuti pola migrasi bernomor.
  - Middleware audit menghasilkan error `relation "audit_logs" does not exist`.
  - Docker Compose memerlukan `.env` atau `--env-file .env.example`; validasi tanpa env menghasilkan variabel kosong.
- **Security**
  - Refresh token memakai cookie HttpOnly, tetapi belum memiliki persistence atau server-side revocation.
- **Infrastructure**
  - Stack evaluasi berhasil dijalankan pada port alternatif `8091` ketika port `8080` sudah dipakai proses lain.
  - Stack evaluasi dan volume test telah dibersihkan setelah validasi.

## 2026-12-28

### Refresh token, pencarian, dan audit log

- Menambahkan refresh token dan logout.
- Menambahkan pencarian pada alur terkait.
- Menambahkan audit log dan permission `audit:read`.
- Menambahkan saldo awal.
- Menambahkan script truncate data untuk transaksi.
- Memperbaiki proses penghapusan produk dan pembuatan purchase order.

## Riwayat Commit Terbaru

- `7b8d4a3` — memperbaiki bisnis proses delete product dan create PO.
- `87579c1` — menambahkan menu saldo awal.
- `e2b0166` — menambahkan script truncate data.
- `881320b` — menambahkan audit log.
- `d158058` — menambahkan refresh token dan fitur search.

## Status Fitur Utama

### Implemented

- Authentication JWT dan bcrypt
- Role-based access control
- CRUD pengguna, role, produk, kategori, unit, customer, dan supplier
- Purchase order dan goods receipt
- Inventory balance dan stock movement
- Sales order dan delivery
- Accounts payable dan accounts receivable
- Payment processing
- Chart of accounts dan journal entries
- Opening balance
- Sales, purchase, inventory, stock movement, AP, AR, cash flow, profit/loss, dan balance sheet reports
- Docker Compose dan database migrations
- Unit, integration, dan smoke test

### Known Limitations

- Belum mendukung partial goods receipt secara penuh.
- Belum mendukung multi-currency dan product variant.
- Belum mendukung lampiran/dokumen dan email notification.
- Belum semua migration mengikuti naming convention.
- Nomor dokumen perlu sequence atau locking yang lebih kuat.
- Concurrent status transition perlu `SELECT FOR UPDATE` dan constraint unik.
