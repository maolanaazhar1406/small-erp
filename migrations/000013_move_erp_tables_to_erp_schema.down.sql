-- ============================================================
-- ROLLBACK: MOVE ERP TABLES BACK TO public
-- ============================================================

ALTER TABLE erp.roles SET SCHEMA public;
ALTER TABLE erp.permissions SET SCHEMA public;
ALTER TABLE erp.role_permissions SET SCHEMA public;
ALTER TABLE erp.users SET SCHEMA public;

ALTER TABLE erp.product_categories SET SCHEMA public;
ALTER TABLE erp.units SET SCHEMA public;
ALTER TABLE erp.products SET SCHEMA public;
ALTER TABLE erp.customers SET SCHEMA public;
ALTER TABLE erp.suppliers SET SCHEMA public;
ALTER TABLE erp.warehouses SET SCHEMA public;
ALTER TABLE erp.tax_rates SET SCHEMA public;

ALTER TABLE erp.purchase_orders SET SCHEMA public;
ALTER TABLE erp.purchase_order_items SET SCHEMA public;
ALTER TABLE erp.goods_receipts SET SCHEMA public;
ALTER TABLE erp.goods_receipt_items SET SCHEMA public;
ALTER TABLE erp.purchase_returns SET SCHEMA public;
ALTER TABLE erp.purchase_return_items SET SCHEMA public;

ALTER TABLE erp.inventory SET SCHEMA public;
ALTER TABLE erp.stock_movements SET SCHEMA public;

ALTER TABLE erp.sales_orders SET SCHEMA public;
ALTER TABLE erp.sales_order_items SET SCHEMA public;
ALTER TABLE erp.sales_returns SET SCHEMA public;
ALTER TABLE erp.sales_return_items SET SCHEMA public;
ALTER TABLE erp.return_refunds SET SCHEMA public;

ALTER TABLE erp.chart_of_accounts SET SCHEMA public;
ALTER TABLE erp.journal_entries SET SCHEMA public;
ALTER TABLE erp.journal_entry_lines SET SCHEMA public;
ALTER TABLE erp.accounts_payable SET SCHEMA public;
ALTER TABLE erp.accounts_receivable SET SCHEMA public;
ALTER TABLE erp.payments SET SCHEMA public;

ALTER TABLE erp.audit_logs SET SCHEMA public;

DROP SCHEMA IF EXISTS erp;
