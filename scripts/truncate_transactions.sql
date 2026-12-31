-- Truncate semua data transaksi agar nilai laporan menjadi 0.
-- AMAN: tidak menghapus master data (users, roles, permissions, COA, produk, kategori,
-- satuan, pelanggan, supplier, gudang, pajak) dan tidak mengubah schema_migrations.
--
-- Jalankan:
--   psql "$DATABASE_URL" -f scripts/truncate_transactions.sql
-- atau via docker:
--   docker exec -i small-erp-db-1 psql -U erp_user -d erp_db < scripts/truncate_transactions.sql

SET search_path TO erp, public;

BEGIN;

-- Detail/child tables dulu, lalu header transaksi.
TRUNCATE TABLE
    journal_entry_lines,
    journal_entries,
    return_refunds,
    payments,
    accounts_receivable,
    accounts_payable,
    sales_return_items,
    sales_returns,
    purchase_return_items,
    purchase_returns,
    goods_receipt_items,
    goods_receipts,
    sales_order_items,
    sales_orders,
    purchase_order_items,
    purchase_orders,
    stock_movements,
    audit_logs
RESTART IDENTITY;

-- Reset saldo stok ke 0 (baris inventory dipertahankan agar relasi produk-gudang tetap ada).
UPDATE inventory
SET quantity = 0,
    last_updated = NOW();

COMMIT;

-- Verifikasi ringkas (opsional).
SELECT 'journal_entries' AS table_name, COUNT(*) AS rows FROM journal_entries
UNION ALL SELECT 'payments', COUNT(*) FROM payments
UNION ALL SELECT 'accounts_payable', COUNT(*) FROM accounts_payable
UNION ALL SELECT 'accounts_receivable', COUNT(*) FROM accounts_receivable
UNION ALL SELECT 'purchase_orders', COUNT(*) FROM purchase_orders
UNION ALL SELECT 'goods_receipts', COUNT(*) FROM goods_receipts
UNION ALL SELECT 'sales_orders', COUNT(*) FROM sales_orders
UNION ALL SELECT 'stock_movements', COUNT(*) FROM stock_movements
UNION ALL SELECT 'inventory_nonzero', COUNT(*) FROM inventory WHERE quantity <> 0
ORDER BY table_name;
