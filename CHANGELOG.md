# Changelog

Dokumen ini mencatat perubahan proyek secara kronologis. Format mengikuti prinsip Keep a Changelog.

## Unreleased

### 2026-12-31 — Multi-company, RLS, dan fondasi HRIS (schema `hr`) + FE web HRIS/ESS

- **Added**
  - Migration `000014_multi_company_and_rbac`: tabel `erp.companies`, `erp.user_companies` (role/default per company), kolom `company_id` pada tabel bisnis, RLS `company_isolation`, permission HRIS (`companies:*`, `hr:employees:*`, `hr:organization:*`, `hr:attendance:*`, `hr:leave:*`, `hr:payroll:*`, `hr:reports:read`), role `employee`, perbaikan role `hr` (tanpa `users:*`/`roles:*`), seed company default + membership admin.
  - Migration `000015_hr_foundation`: schema `hr` (departemen, job, lokasi, shift, worker, assignment effective-dated, absensi web/raw events/timesheet, jenis cuti/plan/ledger/request, komponen gaji/kompensasi/pengaturan pajak-bracket/payroll run/item/slip/disbursement, outbox, notification, HR audit changes), trigger append-only untuk `hr.leave_balance_ledger` dan `hr.raw_time_events`, RLS seluruh tabel `hr`, seed data HR default per company.
  - Migration `000016_app_role_rls`: role `erp_app` (NOSUPERUSER/NOBYPASSRLS) + grant schema `erp`/`hr` agar RLS ditegakkan; koneksi aplikasi menjalankan `SET ROLE erp_app` per sesi.
  - Package `internal/tenant` (company context), `internal/hris` (kalkulasi PPh 21/BPJS + unit test), `internal/repository/company_repo.go`, `hr_repo.go`, `hr_attendance_repo.go`, `hr_leave_repo.go`, `hr_ess_repo.go`, `hr_payroll_repo.go`; handler `company.go`, `hr_handler.go`, `hr_attendance.go`, `hr_leave.go`, `hr_payroll.go`, `hr_ess.go`.
  - Endpoint: `/api/v1/companies` (list/create/get/update/members), `/api/v1/auth/switch-company`, `/api/v1/hr/*` (org, worker, assignment, attendance, leave, payroll, outbox), `/api/v1/ess/*` (summary, profile, leave, payslips, notifications).
  - ESS otomatis untuk semua role/user via `EnsureWorkerForUser`; company baru otomatis diprovisi data HR default (departemen, lokasi, shift, jenis cuti, komponen gaji, pengaturan payroll, bracket pajak).
  - Payroll MVP: PPh 21 disetahunkan + PTKP + biaya jabatan + bracket progresif berversi; BPJS Kesehatan/JHT/JP dengan tarif & cap configurable; alur run `draft → calculated → approved → paid`; slip digital ESS + notifikasi; **bank export CSV SIMULASI** bertanda `SIMULATED` (bukan transfer nyata) dengan `is_simulated=true` dan header `X-Bank-Export-Simulated`.
  - Handler `CompanyHandler` + audit middleware sadar company dengan masking PII/amount; JWT memuat `company_id/company_code/company_name/companies`; refresh cookie menyimpan company aktif.
- **Changed**
  - Audit log, user repo, auth/session, router, database pool disesuaikan untuk multi-company dan RLS.
  - Dokumentasi `action_plan/hris-integration-plan.md` §13, `README.md`, `AGENTS.md` diselaraskan dengan keputusan Fase 0 (schema `erp`+`hr`, multi-company, web-only, simulasi bank export, rekomendasi storage/notifikasi).
- **Validation**
  - `go test ./... -count=1`, `go build ./...`, `gofmt` lulus; migration fresh hingga versi 16 dan rollback/up 14–15 terverifikasi; smoke E2E login/company switch/RLS/ESS/absensi/cuti/payroll/slip/CSV simulasi lulus.

### 2026-12-31 — Pemisahan schema database: tabel ERP dipindahkan ke schema `erp`

- **Added**
  - Migration `000013_move_erp_tables_to_erp_schema.up.sql` & `.down.sql`: membuat schema `erp` dan memindahkan seluruh 31 tabel aplikasi ERP dari `public` ke `erp` (auth/RBAC, master data, procurement, inventory, sales, finance, audit) tanpa mengubah data, constraint, index, atau sequence; down migration mengembalikan seluruh tabel ke `public` dan menghapus schema `erp`.
  - Konfigurasi `DB_SEARCH_PATH` (default `erp,public`) pada `internal/config/config.go`, `compose.yaml`, dan `.env.example`; `internal/database/database.go` menerapkan nilai tersebut ke `RuntimeParams["search_path"]` koneksi pgx.
  - Dokumentasi layout schema di `README.md`, `AGENTS.md`, dan `action_plan/hris-integration-plan.md`: schema `erp` untuk ERP, schema `hr` untuk HRIS, `public` hanya untuk objek sistem/extension dan tabel internal `schema_migrations`.
- **Changed**
  - `cmd/server/main.go` meneruskan `cfg.DBSearchPath` ke `database.NewPool` sehingga query repository existing tetap berjalan tanpa prefix schema.
  - `scripts/truncate_transactions.sql` menetapkan `search_path TO erp, public` agar tetap berjalan setelah relokasi tabel.
  - Migration baru wajib menulis nama schema secara eksplisit (mis. `erp.products`, `hr.workers`) dan tidak bergantung pada `search_path`; `schema_migrations` tetap di `public` agar riwayat migrasi aman.
- **Validation**
  - `go test ./... -count=1` dan `go build ./cmd/server` lulus.
  - Siklus migrasi fresh `up` → `down 1` → `up` lulus: 31 tabel berada di `erp` dan hanya `schema_migrations` tersisa di `public`; insert/delete sequence setelah relokasi berhasil; upgrade database lokal existing ke versi 13 berhasil dan app sehat.
  - Smoke test, integration test API, integration test repository, dan `scripts/truncate_transactions.sql` lulus pada database bersih hasil migrasi penuh. Catatan: smoke/integration test bersifat stateful terhadap data lama (mis. mengasumsikan AP id 1 belum lunas atau nama master unik), sehingga kegagalan pada database yang sudah terisi data test sebelumnya bukan regresi schema.

### 2026-12-31 — Rencana integrasi HRIS, evaluasi SSO, dan roadmap pengembangan

- **Added**
  - Dokumen `action_plan/hris-integration-plan.md`: analisis struktur Small ERP, evaluasi pendekatan SSO vs modular monolith, gap analysis fitur HR, rekomendasi arsitektur target (schema `hr`, RBAC/data scope, integrasi payroll–Finance, outbox), rencana pengembangan 6 fase, risiko, dan keputusan yang perlu dikonfirmasi.
  - Temuan utama: integrasi HRIS melalui SSO tidak disarankan untuk kondisi saat ini; HRIS direkomendasikan menjadi bounded context di dalam Small ERP dengan reuse auth/RBAC/audit/Finance.
- **Changed**
  - Rencana diselaraskan dengan seluruh dokumen di `talentaflow-hris/` (`BLUEPRINT.md`, `AGENTS.md`, `TODO.md`, `README.md`, `CHANGELOG.md`): seluruh FR (FR-CHR, FR-ATT, FR-LV, FR-PAY, FR-PERF, FR-ATS, FR-AN), prinsip P1–P8, alur bisnis, event, RBAC, NFR, roadmap 5 fase, dan risiko.
  - Scope akses difokuskan ke **web-only**: Mobile ESS diadaptasi menjadi Web ESS, clock-in/out via web (manual/QR/browser geolocation opsional/fingerprint), notifikasi in-app/email; mobile app native, offline mobile, background GPS, dan push mobile (FCM/APNs) dinyatakan di luar scope.
- **Docs**
  - Tidak ada perubahan kode aplikasi; dokumen ini menjadi dasar keputusan arsitektur sebelum implementasi Fase 0.

### 2026-12-30 — Kelengkapan CRUD transaksi, approval retur, audit log, dan perbaikan integritas data

- **Added**
  - Migration `000009_add_audit_logs_and_rbac_gaps.up.sql` & `.down.sql`: tabel `audit_logs` (dengan index waktu & resource), permission `audit:read` (admin), `purchases:delete`, `sales:delete`, `purchases:approve`, dan `sales:approve` (admin & manager), serta backfill `journal_entries.reference_id` untuk pembayaran lama.
  - Endpoint update/delete yang sebelumnya belum tersedia: `PUT/DELETE /api/v1/purchase-orders/{id}`, `PUT/DELETE /api/v1/goods-receipts/{id}`, `PUT/DELETE /api/v1/purchase-returns/{id}`, `PUT/DELETE /api/v1/sales-orders/{id}`, `PUT/DELETE /api/v1/sales-returns/{id}`, `PUT/DELETE /api/v1/accounts/{id}`, `PUT/DELETE /api/v1/journal-entries/{id}`, `PUT/DELETE /api/v1/opening-balance/{id}`, `PUT/DELETE /api/v1/payments/{id}`, dan `PUT/DELETE /api/v1/return-refunds/{id}`.
  - Permission khusus approval retur: `PATCH /api/v1/purchase-returns/{id}/status` memakai `purchases:approve` dan `PATCH /api/v1/sales-returns/{id}/status` memakai `sales:approve`.
  - Helper `nextDocumentNumber` dengan advisory lock transaksi untuk penomoran dokumen (`PO`, `SO`, `GR`, `PR`, `SR`, `JE`, `PMT`, `RFD`, `OB`) agar aman saat request bersamaan.
  - Helper `respondRepoError` di handler untuk memetakan error repository menjadi `404` (not found), `409` (konflik status/data terkait), atau `400` (validasi).
  - Integration test baru `tests/integration/crud_approval_test.go` yang menguji CRUD, reversal stok/AP/AR/jurnal, approval retur, permission baru, jurnal, saldo awal, COA, pembayaran, dan pengembalian dana; smoke test menambahkan pengecekan akses audit log.
- **Changed**
  - Update/delete dokumen dibatasi sesuai status: PO/SO hanya boleh diubah saat `draft` dan dihapus saat `draft`/`cancelled`; goods receipt hanya mengubah tanggal & catatan; retur hanya dapat diubah/dihapus saat `pending`; jurnal sistem (`goods_receipt`, `payment`, `purchase_return`, `sales_return`, `return_refund`, `opening_balance`) tidak dapat diubah/dihapus manual.
  - Penghapusan goods receipt, pembayaran, pengembalian dana, saldo awal, dan jurnal membalik stok/AP/AR/jurnal dalam satu transaksi; approval retur hanya mengisi `approved_by`/`approved_at` saat `approved` (reject tidak mengisi metadata approval).
  - Update pembayaran dibatasi pada metadata aman (`payment_date`, `payment_method`, `notes`) dan sinkron dengan tanggal jurnal; update goods receipt menyinkronkan `receipt_date` jurnal dan `due_date` AP; update retur menghitung ulang subtotal, pajak, dan validasi sisa kuantiti.
  - `CreateJournalEntry` kini memvalidasi seluruh baris jurnal melalui `validateJournalLines` (minimal 2 baris, akun wajib, tidak negatif, debit/kredit tidak bersamaan, seimbang) sebelum transaksi.
  - `DeleteAccount` berjalan dalam transaksi dan menolak penghapusan akun yang masih dipakai jurnal, pembayaran, refund, atau memiliki anak akun.
  - `CreatePayment` membuat baris pembayaran terlebih dahulu lalu jurnal memakai `reference_id=payment.id`; pencarian jurnal lama tetap mendukung `entry_number`.
  - `CreateProduct` kini transaksional dan menginisialisasi stok nol untuk setiap gudang dengan constraint `(product_id, warehouse_id)`.
- **Fixed**
  - Memperbaiki query update status retur yang memicu error tipe parameter PostgreSQL (`inconsistent types deduced for parameter $1`) dengan cast eksplisit.
  - Memperbaiki `CreateProduct` setelah migrasi multi-gudang yang sebelumnya gagal karena `ON CONFLICT (product_id)` tidak lagi sesuai constraint dan `warehouse_id` belum diisi.
  - Menghapus duplikasi route `POST /api/v1/auth/login` dan file migrasi lama `migrations/audit_logs.up.sql` yang tidak bernomor.

### 2026-12-30 — Approval pembayaran, perlindungan hapus dokumen, dan neraca berbasis approval

- **Added**
  - Migration `000010_payment_approval.up.sql` & `.down.sql`: kolom `status`, `approved_by`, `approved_at` pada `payments` (default `pending`, data lama di-backfill menjadi `approved`), constraint status, serta permission `finance:approve` (admin & manager).
  - Endpoint `PATCH /api/v1/payments/{id}/status` untuk approval pembayaran (`finance:approve`).
- **Changed**
  - `POST /api/v1/payments` kini membuat pembayaran berstatus `pending` dan **belum** mengubah `accounts_payable/accounts_receivable` atau membuat jurnal.
  - Efek keuangan pembayaran (update AP/AR + jurnal `JE-PMT-*`) hanya diproses saat pembayaran di-approve; karena neraca membaca `journal_entries`, nilai pembayaran baru masuk neraca setelah approval.
  - Pembayaran `approved` tidak dapat diubah/dihapus; pembayaran `pending` masih dapat diubah metadata atau dihapus.
  - Goods receipt tidak dapat dihapus bila ada bukti pembayaran (pending maupun approved) pada AP terkait; sales order tidak dapat dihapus bila ada bukti pembayaran pada AR terkait.
- **Validation**
  - `go test ./... -count=1`, smoke test, integration test (termasuk skenario pending/approved payment dan blok hapus GR oleh bukti pembayaran) lulus.

### 2026-12-30 — Saldo awal stok (migrasi inventory)

- **Added**
  - Endpoint `POST /api/v1/inventory/opening-stocks` (`inventory:create`) untuk input saldo awal stok migrasi per produk+gudang.
  - Payload: `entry_date`, `notes`, `items[]` (`warehouse_id`, `product_id`, `quantity`, `unit_cost` opsional; default pakai `products.cost`).
  - Setiap item membuat/update baris inventory, mencatat `stock_movements` (`movement_type=in`, `reference_type=opening_stock`).
  - Jika total nilai > 0, otomatis membuat jurnal `JE-OBSTK-*` (Debit 1300 Persediaan, Kredit 3100 Owner Equity) agar nilai persediaan masuk neraca.
  - Frontend: menu/resource **Saldo Awal Stok** (`/r/opening-stock`) untuk input bulk.
  - Script utilitas `scripts/truncate_transactions.sql` untuk mengosongkan data transaksi (laporan jadi 0) tanpa menghapus master data.
- **Guard**
  - Ditolak jika produk+gudang sudah memiliki `stock_movements` atau qty inventory sudah tidak nol (mencegah duplikasi saldo awal).

### 2026-12-30 — Rumus HPP produk (harga beli + overhead) untuk harga jual & nilai persediaan

- **Added**
  - Migration `000011_product_hpp.up.sql` & `.down.sql`: kolom `products.purchase_cost`, `products.overhead_cost`, `products.margin_percent` (backfill `purchase_cost` dari `cost` lama).
  - Field HPP pada API produk: `purchase_cost`, `overhead_cost`, `margin_percent`.
- **Changed**
  - Rumus HPP diterapkan di backend (`product_repo.normalizeProductHPP`): **HPP (`cost`) = purchase_cost + overhead_cost**; **Harga jual (`price`) = HPP × (1 + margin_percent/100)** saat margin diisi.
  - Goods receipt tidak lagi menimpa HPP dengan harga beli saja; sekarang update `purchase_cost` lalu hitung ulang `cost = purchase_cost + overhead_cost` (overhead tetap dipertahankan).
  - `cost` tetap dipakai sebagai nilai HPP final untuk COGS/jurnal persediaan.
- **Validation**
  - `go test ./... -count=1` lulus; smoke API create/update produk menghitung HPP dan harga jual sesuai rumus.

### 2026-12-30 — Role bisnis baru + contoh user

- **Added**
  - Migration `000012_add_business_roles.up.sql` & `.down.sql`.
  - Role baru:
    - `finance` (Finance & Accounting / Keuangan)
    - `scm` (Supply Chain, Gudang & Pengadaan / SCM & Inventory)
    - `sales` (Sales & CRM / Penjualan)
    - `hr` (Human Resources / HR & Payroll)
  - Contoh user: `finance` / `finance123`, `scm` / `scm123`, `sales` / `sales123`, `hr` / `hr123`.
  - Mapping permission per role:
    - Finance: `finance:*`, `finance:approve`, `reports:read`, `audit:read`, read master/transaksi terkait.
    - SCM: `products:*`, `suppliers:*`, `purchases:*` (+approve), `inventory:*`, `reports:read`, read terkait.
    - Sales: `customers:*`, `sales:*` (+approve), `products:read`, `inventory:read`, `reports:read`, `suppliers:read`.
    - HR: `users:*`, `roles:*`, `reports:read`, `audit:read` (modul payroll/karyawan khusus belum tersedia di aplikasi).
- **Validation**
  - `gofmt`, `go test ./... -count=1`, `go build ./cmd/server`, migration `up`/`down`/`up` pada database terisolasi, unit/integration repository (`REPORT_TEST_DATABASE_URL`, `SALES_TEST_DATABASE_URL`), smoke test, dan integration test API lulus.

### 2026-12-29 — Integrasi retur ke laporan keuangan & menu Pengembalian Dana Retur

- **Added**
  - Migration `000008_add_return_refunds.up.sql` & `.down.sql`: akun COA `1210 Piutang Retur Pembelian` (Asset) dan `2110 Hutang Retur Penjualan` (Liability), kolom `refund_amount`/`refunded_amount`/`refund_status` di `purchase_returns` & `sales_returns`, serta tabel `return_refunds`.
  - Endpoint `/api/v1/return-refunds` (`finance_repo.go`, `handler/finance.go`, `router.go`) untuk mencatat pencairan/penerimaan dana refund per akun Kas/Bank (`11xx`).
  - Laporan baru `GET /api/v1/reports/returns` (`ReturnReport` di `report_repo.go` & `handler/report.go`).
  - Unit test `TestValidateReturnRefund` di `finance_repo_test.go`.
- **Changed**
  - Approval retur tidak lagi langsung memotong `1100 Cash`, melainkan memisahkan bagian yang mengurangi AP/AR dengan sisa `refund_amount` di akun `1210` / `2110` agar pengembalian dana diproses di menu terpisah.
  - `SalesReport`, `PurchaseReport`, `ProfitLossReport`, dan `CashFlowReport` kini menyertakan angka retur yang disetujui serta arus kas masuk/keluar dari `return_refunds`.
- **Validation**
  - `go test ./... -count=1` dan `go build ./cmd/server` lulus.

### 2026-12-29 — Workflow approval pada Retur Pembelian & Retur Penjualan

- **Added**
  - Migration `000007_add_return_approval.up.sql` & `.down.sql`: kolom `status` (`pending` | `approved` | `rejected`), `approved_by`, dan `approved_at` pada `purchase_returns` dan `sales_returns`.
  - Endpoint `PATCH /api/v1/purchase-returns/{id}/status` (`purchases:update`) dan `PATCH /api/v1/sales-returns/{id}/status` (`sales:update`).
  - Unit test `TestValidateReturnStatusTransition` di `purchase_repo_test.go`.
- **Changed**
  - `CreatePurchaseReturn` dan `CreateSalesReturn` kini membuat retur dengan status `pending` tanpa mengubah stok, AP/AR, atau jurnal terlebih dahulu.
  - Perubahan stok gudang, penyesuaian AP/AR, dan jurnal pembalik hanya dieksekusi sekali ketika retur diubah menjadi `approved`; jika `rejected`, stok dan akuntansi tidak berubah dan kuantiti order kembali tersedia untuk diretur ulang.
- **Validation**
  - `go test ./... -count=1` dan `go build ./cmd/server` lulus.

### 2026-12-29 — Retur Pembelian (PO) dan Retur Penjualan (SO)

- **Added**
  - Migration `000006_add_returns.up.sql` & `.down.sql`: tabel `purchase_returns`, `purchase_return_items`, `sales_returns`, `sales_return_items`, serta relaksasi constraint `chk_ap_amount` / `chk_ar_amount` (`>= 0`) agar retur penuh pada order belum lunas dapat memotong AP/AR sampai nol.
  - Endpoint `GET/POST /api/v1/purchase-returns`, `GET /api/v1/purchase-returns/{id}`, `GET/POST /api/v1/sales-returns`, dan `GET /api/v1/sales-returns/{id}` (`purchase_repo.go`, `sales_repo.go`, `handler/purchase.go`, `handler/sales.go`, `router.go`).
  - `PurchaseRepo.FindByID` kini ikut menyertakan `warehouse_id` & `warehouse_name` dari `goods_receipts` untuk auto-fill retur pembelian.
  - Unit test `TestValidateReturnQuantities` di `purchase_repo_test.go`.
- **Changed**
  - Retur pembelian memotong stok gudang (`stock_movements` tipe `out`), mengurangi AP (atau mencatat refund kas jika AP sudah lunas), serta membalik jurnal `1300 Inventory` dan `1400 Input Tax`.
  - Retur penjualan mengembalikan stok gudang (`stock_movements` tipe `in`), mengurangi AR (atau mencatat refund kas jika AR sudah lunas), serta membalik jurnal `4100 Sales Revenue`, `2200 Output Tax`, dan HPP (`1300`/`5100`).
- **Validation**
  - `go test ./... -count=1` dan `go build ./cmd/server` lulus.

### 2026-12-29 — COA bank konvensional untuk pembayaran

- **Added**
  - Migration `000005_add_bank_accounts.up.sql` & `.down.sql`: menambahkan akun COA `1110 Bank BCA`, `1120 Bank Mandiri`, `1130 Bank BRI`, `1140 Bank BNI`, dan `1150 Bank BSI` (Asset di bawah `1000 Assets`), serta kolom `account_id` pada tabel `payments`.
  - Unit test `finance_repo_test.go` untuk validasi akun kas/bank pada pembayaran.
- **Changed**
  - `CreatePayment`, `ListPayments`, dan `FindPaymentByID` di `finance_repo.go` kini mendukung pemilihan `account_id` (kas atau bank) dan memposting jurnal pembayaran langsung ke akun kas/bank yang dipilih (otomatis masuk ke Neraca per bank), dengan fallback ke bank `11xx` untuk metode non-tunai atau `1100 Cash` untuk tunai.
- **Validation**
  - `go test ./... -count=1` dan `go build ./cmd/server` lulus.

### 2026-12-29 — Pajak pembelian & penjualan dinamis masuk Neraca

- **Added**
  - Migration `000004_add_taxes.up.sql` & `.down.sql`: menambahkan akun COA `1400 Input Tax (PPN Masukan)` (Asset) dan `2200 Output Tax (PPN Keluaran)` (Liability), permission `finance:delete`, tabel `tax_rates` dengan `effective_from`/`effective_to`/`is_default`, serta kolom `tax_id`, `tax_rate`, `subtotal`, `tax_amount` di `purchase_orders`, `sales_orders`, dan `goods_receipts`.
  - CRUD `/api/v1/taxes` (`tax_repo.go`, `handler/tax.go`, `router.go`).
  - Unit test `tax_repo_test.go` untuk pembulatan pajak dan validasi tarif pajak.
- **Changed**
  - `PurchaseRepo` dan `SalesRepo` menghitung `subtotal`, `tax_amount`, dan `total_amount` berdasarkan tarif pajak yang dipilih atau tarif default aktif sesuai `order_date`.
  - `CreateGoodsReceipt` memposting Debit `1300` Inventory (`subtotal`), Debit `1400` Input Tax (`tax_amount`), dan Credit `2100` AP (`total_amount`).
  - `SalesRepo.UpdateStatus(..., "delivered")` memposting Debit `1200` AR (`total_amount`), Credit `4100` Sales Revenue (`subtotal`), dan Credit `2200` Output Tax (`tax_amount`). Kedua akun pajak otomatis masuk ke `BalanceSheetReport`.
- **Fixed**
  - `GET /api/v1/purchase-orders` kini mendukung filter opsional `?status=` untuk menyaring PO sesuai status workflow.
  - `SalesRepo.Update` kini melewati validasi ulang stok dan penulisan ulang `sales_order_items` bila `warehouse_id` serta item tidak berubah (misalnya saat hanya menambahkan/mengubah pajak).
- **Validation**
  - `go test ./... -count=1`, kompilasi `-tags=integration ./internal/repository`, dan `go build ./cmd/server` lulus.

### 2026-12-29 — Dukungan multi-gudang dan perbaikan validasi kuantiti

- **Added**
  - Migration `000003_add_warehouses.up.sql` & `.down.sql`: tabel `warehouses`, seed `WH-MAIN` (Gudang Utama), permission `inventory:update`/`inventory:delete`, kolom `warehouse_id` di `inventory` (`UNIQUE(product_id, warehouse_id)`), `stock_movements`, `goods_receipts` (`UNIQUE(po_id)`), dan `sales_orders`.
  - CRUD endpoint `/api/v1/warehouses` (`warehouse_repo.go`, `handler/warehouse.go`, `router.go`).
  - Filter `?warehouse_id=` pada list `inventory`, `inventory/movements`, `goods-receipts`, `sales-orders`, serta laporan `reports/inventory` dan `reports/stock-movements`.
  - Unit test `inventory_repo_test.go` dan `purchase_repo_test.go`.
- **Fixed**
  - Perhitungan `available_quantity` dan reservasi stok SO kini terisolasi per `warehouse_id`.
  - `CreateGoodsReceipt` mengunci baris PO (`FOR UPDATE`), memvalidasi `po_item_id`, kecocokan `product_id`, duplikasi baris, serta `0 < quantity_received <= ordered`, lalu menghitung AP dan jurnal persediaan dari nilai barang yang benar-benar diterima.
  - `PurchaseRepo.UpdateStatus` menolak perubahan langsung ke `received` tanpa Goods Receipt.
  - `CreateAdjustment` menolak `quantity == 0`, melakukan upsert baris `inventory` per `(product_id, warehouse_id)`, menerima `notes` maupun `reason`, dan mencegah pengurangan stok di bawah qty tereservasi.
  - `SalesRepo.Update` memvalidasi ulang item terhadap gudang baru bila `warehouse_id` berubah; `SalesRepo.UpdateStatus` mengecek ulang stok saat `draft -> confirmed` dan menggabungkan duplikat `product_id` saat `confirmed -> delivered`.
- **Validation**
  - `go test ./... -count=1`, kompilasi `-tags=integration ./internal/repository`, dan `go build ./cmd/server` lulus.
  - Migration SQL `up`/`down` dan tes integrasi PostgreSQL belum dieksekusi karena belum ada instance PostgreSQL uji yang dijalankan di sesi ini.

### 2026-12-28 — Validasi stok penjualan

- **Fixed**
  - Sales order menolak qty nol/negatif dan jumlah pesanan yang melebihi stok tersedia setelah reservasi draft/confirmed.
  - Delivery mengurangi stok dengan update bersyarat atomik agar permintaan bersamaan tidak membuat inventory minus.
- **Changed**
  - Endpoint inventory menambahkan `available_quantity`, yaitu stok fisik dikurangi kuantitas sales order aktif.
- **Validation**
  - Tes unit memeriksa batas stok, qty ganda per produk, dan qty tidak valid.
  - Tes integrasi PostgreSQL memeriksa reservasi bersamaan, stok tersedia, serta pengurangan stok atomik.
  - `go test ./... -count=1`, tiga tes integrasi PostgreSQL terpilih, dan build backend lulus.
  - `npm test` lulus 17/17 dan build frontend berhasil; peringatan ukuran chunk Vite yang sudah ada tetap muncul.

### 2026-12-28 — Perbaikan laporan neraca saldo awal

- **Fixed**
  - Balance sheet sekarang menghitung jurnal hanya sampai tanggal laporan dan menyertakan akun induk jika memiliki posting langsung.
  - Frontend mengirim `as_of_date` untuk neraca; laporan laba-rugi tetap memakai rentang tanggal.
- **Validation**
  - Integration test dengan PostgreSQL sementara memastikan posting akun induk terlihat, transaksi setelah tanggal neraca tidak dihitung, dan neraca tetap seimbang.
  - `go test ./... -count=1`, integration test khusus laporan, dan `go build` lulus.
  - `npm test` lulus; build frontend berhasil dan `git diff --check` bersih pada kedua repository.

### 2026-12-28 — Tambahan dokumentasi agent dan riwayat perubahan

- **Added**
  - `AGENTS.md` sebagai panduan arsitektur, aturan perubahan, verifikasi, dan pemeliharaan dokumen.
  - `CHANGELOG.md` sebagai catatan tunggal untuk setiap update project.
- **Changed**
  - Prosedur pengerjaan perubahan wajib mencatat fitur, bug fix, infrastructure, security, testing, dan dokumentasi.
- **Checklist**
  - Checklist pertama pada `AGENTS.md` telah diverifikasi: perubahan saat ini hanya mencakup dokumentasi dan tidak mengubah kode aplikasi.
  - Checklist kedua telah diverifikasi: pemeriksaan pola credential pada `AGENTS.md` dan `CHANGELOG.md` tidak menemukan secret atau password baru.
  - Checklist ketiga telah diverifikasi: tidak ada file Go yang berubah, sehingga `gofmt` tidak diperlukan.
  - Checklist keempat telah diverifikasi: `go test ./... -count=1`, integration test, smoke test, dan build server lulus.
  - Setelah smoke workflow procurement, sales, dan payment, P&L menunjukkan revenue 1.250.000, expenses 750.000, net profit 500.000; balance sheet menunjukkan assets 127.000.000 dan liabilities + equity 127.000.000 (`is_balanced: true`).
  - Pemeriksaan neraca pada `as_of_date=2020-01-01` menemukan defect: transaksi bertanggal 2026 ikut dihitung. Temuan dicatat untuk perbaikan terpisah; kode laporan belum diubah pada update validasi ini.
  - Checklist kelima tidak berlaku: tidak ada migration yang ditambahkan atau diubah pada update ini, sehingga tidak ada migration baru untuk menjalankan `up`/`down`.
  - Checklist keenam telah diverifikasi: smoke test dan integration test dijalankan pada stack uji sementara dan keduanya lulus.
  - Checklist ketujuh tidak berlaku: perubahan hanya pada dokumentasi panduan dan changelog; API serta setup tidak berubah sehingga README tidak perlu diperbarui.
  - Checklist kedelapan telah diverifikasi: seluruh hasil dan status checklist sampai tahap ini sudah tercatat di bagian `Unreleased`.
  - Checklist kesembilan telah diverifikasi: container stack evaluasi, binary di `/tmp/small-erp-server`, dan binary `./server` tidak tersisa.
  - Checklist kesepuluh telah diverifikasi: diff akhir hanya berisi dokumentasi yang dimaksud dan `git diff --check` bersih.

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
  - Neraca memasukkan jurnal masa depan meskipun `as_of_date` lebih awal dari tanggal transaksi.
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
