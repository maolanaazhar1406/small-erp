-- ============================================================
-- MOVE ERP TABLES FROM public TO DEDICATED SCHEMA erp
-- ============================================================
-- Tabel aplikasi tidak lagi dicampur di schema public.
-- Schema public disisakan untuk objek sistem/extension.
-- Schema hr disiapkan terpisah untuk modul HRIS pada migrasi berikutnya.
--
-- Semua referensi ditulis eksplisit agar migrasi tidak bergantung pada
-- search_path session.

CREATE SCHEMA IF NOT EXISTS erp;

ALTER TABLE public.roles SET SCHEMA erp;
ALTER TABLE public.permissions SET SCHEMA erp;
ALTER TABLE public.role_permissions SET SCHEMA erp;
ALTER TABLE public.users SET SCHEMA erp;

ALTER TABLE public.product_categories SET SCHEMA erp;
ALTER TABLE public.units SET SCHEMA erp;
ALTER TABLE public.products SET SCHEMA erp;
ALTER TABLE public.customers SET SCHEMA erp;
ALTER TABLE public.suppliers SET SCHEMA erp;
ALTER TABLE public.warehouses SET SCHEMA erp;
ALTER TABLE public.tax_rates SET SCHEMA erp;

ALTER TABLE public.purchase_orders SET SCHEMA erp;
ALTER TABLE public.purchase_order_items SET SCHEMA erp;
ALTER TABLE public.goods_receipts SET SCHEMA erp;
ALTER TABLE public.goods_receipt_items SET SCHEMA erp;
ALTER TABLE public.purchase_returns SET SCHEMA erp;
ALTER TABLE public.purchase_return_items SET SCHEMA erp;

ALTER TABLE public.inventory SET SCHEMA erp;
ALTER TABLE public.stock_movements SET SCHEMA erp;

ALTER TABLE public.sales_orders SET SCHEMA erp;
ALTER TABLE public.sales_order_items SET SCHEMA erp;
ALTER TABLE public.sales_returns SET SCHEMA erp;
ALTER TABLE public.sales_return_items SET SCHEMA erp;
ALTER TABLE public.return_refunds SET SCHEMA erp;

ALTER TABLE public.chart_of_accounts SET SCHEMA erp;
ALTER TABLE public.journal_entries SET SCHEMA erp;
ALTER TABLE public.journal_entry_lines SET SCHEMA erp;
ALTER TABLE public.accounts_payable SET SCHEMA erp;
ALTER TABLE public.accounts_receivable SET SCHEMA erp;
ALTER TABLE public.payments SET SCHEMA erp;

ALTER TABLE public.audit_logs SET SCHEMA erp;
