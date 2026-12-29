package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type PurchaseRepo struct {
	db *pgxpool.Pool
}

func NewPurchaseRepo(db *pgxpool.Pool) *PurchaseRepo {
	return &PurchaseRepo{db: db}
}

type poItemSnapshot struct {
	ProductID int
	Quantity  float64
	UnitPrice float64
}

func validatePurchaseItems(items []model.CreatePurchaseOrderItemRequest) error {
	if len(items) == 0 {
		return fmt.Errorf("at least one item is required")
	}
	for _, item := range items {
		if item.ProductID <= 0 {
			return fmt.Errorf("product is required")
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("quantity for product %d must be greater than zero", item.ProductID)
		}
		if item.UnitPrice < 0 {
			return fmt.Errorf("unit price for product %d cannot be negative", item.ProductID)
		}
	}
	return nil
}

func validateGoodsReceiptItems(items []model.CreateGoodsReceiptItemRequest, poItems map[int]poItemSnapshot) (float64, error) {
	if len(items) == 0 {
		return 0, fmt.Errorf("at least one item is required")
	}
	seen := make(map[int]bool, len(items))
	var totalReceivedAmount float64
	for _, item := range items {
		if item.POItemID <= 0 {
			return 0, fmt.Errorf("po_item_id is required")
		}
		if item.ProductID <= 0 {
			return 0, fmt.Errorf("product_id is required")
		}
		if item.QuantityReceived <= 0 {
			return 0, fmt.Errorf("quantity_received for product %d must be greater than zero", item.ProductID)
		}
		if seen[item.POItemID] {
			return 0, fmt.Errorf("duplicate po_item_id %d in goods receipt", item.POItemID)
		}
		seen[item.POItemID] = true

		poItem, ok := poItems[item.POItemID]
		if !ok {
			return 0, fmt.Errorf("po_item_id %d does not belong to this purchase order", item.POItemID)
		}
		if poItem.ProductID != item.ProductID {
			return 0, fmt.Errorf("product_id %d does not match purchase order item %d", item.ProductID, item.POItemID)
		}
		if item.QuantityReceived > poItem.Quantity {
			return 0, fmt.Errorf("quantity_received %.2f exceeds ordered quantity %.2f for po_item_id %d",
				item.QuantityReceived, poItem.Quantity, item.POItemID)
		}
		totalReceivedAmount += item.QuantityReceived * poItem.UnitPrice
	}
	return totalReceivedAmount, nil
}

func (r *PurchaseRepo) generatePONumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM purchase_orders`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("PO-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *PurchaseRepo) List(ctx context.Context, page, perPage int, q, status string) ([]model.PurchaseOrder, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM purchase_orders po JOIN suppliers s ON po.supplier_id = s.id
		 WHERE ($1 = '' OR po.po_number ILIKE '%' || $1 || '%' OR s.name ILIKE '%' || $1 || '%')
		   AND ($2 = '' OR po.status = $2)`, q, status).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT po.id, po.po_number, po.supplier_id, s.name, po.tax_id, COALESCE(t.name, ''),
		        po.tax_rate, po.subtotal, po.tax_amount, po.order_date, po.status,
		        po.total_amount, po.notes, po.created_by, po.created_at, po.updated_at
		 FROM purchase_orders po
		 JOIN suppliers s ON po.supplier_id = s.id
		 LEFT JOIN tax_rates t ON po.tax_id = t.id
		 WHERE ($1 = '' OR po.po_number ILIKE '%' || $1 || '%' OR s.name ILIKE '%' || $1 || '%')
		   AND ($2 = '' OR po.status = $2)
		 ORDER BY po.id DESC LIMIT $3 OFFSET $4`, q, status, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var orders []model.PurchaseOrder
	for rows.Next() {
		var o model.PurchaseOrder
		var orderDate time.Time
		if err := rows.Scan(&o.ID, &o.PONumber, &o.SupplierID, &o.SupplierName,
			&o.TaxID, &o.TaxName, &o.TaxRate, &o.Subtotal, &o.TaxAmount,
			&orderDate, &o.Status, &o.TotalAmount, &o.Notes, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, 0, err
		}
		o.OrderDate = orderDate.Format("2006-01-02")
		orders = append(orders, o)
	}
	return orders, total, nil
}

func (r *PurchaseRepo) FindByID(ctx context.Context, id int) (*model.PurchaseOrder, error) {
	o := &model.PurchaseOrder{}
	var orderDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT po.id, po.po_number, po.supplier_id, s.name, po.tax_id, COALESCE(t.name, ''),
		        po.tax_rate, po.subtotal, po.tax_amount, po.order_date, po.status,
		        po.total_amount, po.notes, po.created_by, po.created_at, po.updated_at
		 FROM purchase_orders po
		 JOIN suppliers s ON po.supplier_id = s.id
		 LEFT JOIN tax_rates t ON po.tax_id = t.id
		 WHERE po.id = $1`, id).Scan(
		&o.ID, &o.PONumber, &o.SupplierID, &o.SupplierName,
		&o.TaxID, &o.TaxName, &o.TaxRate, &o.Subtotal, &o.TaxAmount,
		&orderDate, &o.Status, &o.TotalAmount, &o.Notes, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.OrderDate = orderDate.Format("2006-01-02")

	rows, err := r.db.Query(ctx,
		`SELECT poi.id, poi.po_id, poi.product_id, p.name, poi.quantity, poi.unit_price, poi.total_price
		 FROM purchase_order_items poi JOIN products p ON poi.product_id = p.id
		 WHERE poi.po_id = $1 ORDER BY poi.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item model.PurchaseOrderItem
		if err := rows.Scan(&item.ID, &item.POID, &item.ProductID, &item.ProductName,
			&item.Quantity, &item.UnitPrice, &item.TotalPrice); err != nil {
			return nil, err
		}
		o.Items = append(o.Items, item)
	}
	return o, nil
}

func (r *PurchaseRepo) Create(ctx context.Context, req model.CreatePurchaseOrderRequest, userID int) (*model.PurchaseOrder, error) {
	if err := validatePurchaseItems(req.Items); err != nil {
		return nil, err
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	resolvedTaxID, taxRate, err := resolveTaxForOrder(ctx, tx, req.TaxID, req.OrderDate, "purchase")
	if err != nil {
		return nil, err
	}

	poNumber, err := r.generatePONumber(ctx)
	if err != nil {
		return nil, err
	}

	var subtotal float64
	for _, item := range req.Items {
		subtotal += item.Quantity * item.UnitPrice
	}
	subtotal = roundMoney(subtotal)
	taxAmount, totalAmount := calculateTaxTotals(subtotal, taxRate)

	var poID int
	err = tx.QueryRow(ctx,
		`INSERT INTO purchase_orders (po_number, supplier_id, tax_id, tax_rate, subtotal, tax_amount, order_date, status, total_amount, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 'draft', $8, $9, $10) RETURNING id`,
		poNumber, req.SupplierID, resolvedTaxID, taxRate, subtotal, taxAmount, req.OrderDate, totalAmount, req.Notes, userID).Scan(&poID)
	if err != nil {
		return nil, fmt.Errorf("failed to create PO: %w", err)
	}

	for _, item := range req.Items {
		_, err = tx.Exec(ctx,
			`INSERT INTO purchase_order_items (po_id, product_id, quantity, unit_price, total_price)
			 VALUES ($1, $2, $3, $4, $5)`,
			poID, item.ProductID, item.Quantity, item.UnitPrice, roundMoney(item.Quantity*item.UnitPrice))
		if err != nil {
			return nil, fmt.Errorf("failed to create PO item: %w", err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, poID)
}

func (r *PurchaseRepo) Update(ctx context.Context, id int, req model.UpdatePurchaseOrderRequest) (*model.PurchaseOrder, error) {
	if len(req.Items) > 0 {
		if err := validatePurchaseItems(req.Items); err != nil {
			return nil, err
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status string
	var currentOrderDate time.Time
	var currentTaxID *int
	var currentTaxRate float64
	var currentSubtotal float64
	err = tx.QueryRow(ctx,
		`SELECT status, order_date, tax_id, tax_rate, subtotal FROM purchase_orders WHERE id = $1 FOR UPDATE`, id).
		Scan(&status, &currentOrderDate, &currentTaxID, &currentTaxRate, &currentSubtotal)
	if err != nil {
		return nil, err
	}
	if status != "draft" {
		return nil, fmt.Errorf("can only update purchase orders in draft status")
	}

	effectiveOrderDate := currentOrderDate.Format("2006-01-02")
	if req.OrderDate != "" {
		effectiveOrderDate = req.OrderDate
	}

	resolvedTaxID := currentTaxID
	taxRate := currentTaxRate
	if req.TaxID != nil {
		resolvedTaxID, taxRate, err = resolveTaxForOrder(ctx, tx, req.TaxID, effectiveOrderDate, "purchase")
		if err != nil {
			return nil, err
		}
	}

	if req.SupplierID != 0 || req.OrderDate != "" || req.Notes != "" || req.TaxID != nil {
		query := `UPDATE purchase_orders SET updated_at = NOW(), tax_id = $1, tax_rate = $2`
		args := []interface{}{resolvedTaxID, taxRate}
		argIdx := 3
		if req.SupplierID != 0 {
			query += fmt.Sprintf(", supplier_id = $%d", argIdx)
			args = append(args, req.SupplierID)
			argIdx++
		}
		if req.OrderDate != "" {
			query += fmt.Sprintf(", order_date = $%d", argIdx)
			args = append(args, req.OrderDate)
			argIdx++
		}
		if req.Notes != "" {
			query += fmt.Sprintf(", notes = $%d", argIdx)
			args = append(args, req.Notes)
			argIdx++
		}
		query += fmt.Sprintf(" WHERE id = $%d", argIdx)
		args = append(args, id)
		_, err = tx.Exec(ctx, query, args...)
		if err != nil {
			return nil, err
		}
	}

	subtotal := currentSubtotal
	if len(req.Items) > 0 {
		_, err = tx.Exec(ctx, `DELETE FROM purchase_order_items WHERE po_id = $1`, id)
		if err != nil {
			return nil, err
		}

		subtotal = 0
		for _, item := range req.Items {
			total := roundMoney(item.Quantity * item.UnitPrice)
			subtotal += total
			_, err = tx.Exec(ctx,
				`INSERT INTO purchase_order_items (po_id, product_id, quantity, unit_price, total_price) VALUES ($1, $2, $3, $4, $5)`,
				id, item.ProductID, item.Quantity, item.UnitPrice, total)
			if err != nil {
				return nil, err
			}
		}
		subtotal = roundMoney(subtotal)
	}

	taxAmount, totalAmount := calculateTaxTotals(subtotal, taxRate)
	_, err = tx.Exec(ctx,
		`UPDATE purchase_orders SET subtotal = $1, tax_amount = $2, total_amount = $3, updated_at = NOW() WHERE id = $4`,
		subtotal, taxAmount, totalAmount, id)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *PurchaseRepo) UpdateStatus(ctx context.Context, id int, status string) error {
	if status == "received" {
		return fmt.Errorf("use goods receipt to mark a purchase order as received")
	}

	var currentStatus string
	err := r.db.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id = $1`, id).Scan(&currentStatus)
	if err != nil {
		return err
	}

	validTransitions := map[string][]string{
		"draft":     {"confirmed", "cancelled"},
		"confirmed": {"cancelled"},
	}

	allowed, ok := validTransitions[currentStatus]
	if !ok {
		return fmt.Errorf("cannot transition from status '%s'", currentStatus)
	}

	valid := false
	for _, s := range allowed {
		if s == status {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("invalid status transition from '%s' to '%s'", currentStatus, status)
	}

	_, err = r.db.Exec(ctx, `UPDATE purchase_orders SET status = $1, updated_at = NOW() WHERE id = $2`, status, id)
	return err
}

// ---- Goods Receipt ----

func (r *PurchaseRepo) generateGRNumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM goods_receipts`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("GR-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *PurchaseRepo) ListGoodsReceipts(ctx context.Context, page, perPage int, q string, warehouseID int) ([]model.GoodsReceipt, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM goods_receipts gr
		 JOIN purchase_orders po ON gr.po_id = po.id
		 WHERE ($1 = '' OR gr.gr_number ILIKE '%' || $1 || '%' OR po.po_number ILIKE '%' || $1 || '%')
		   AND ($2 = 0 OR gr.warehouse_id = $2)`, q, warehouseID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT gr.id, gr.gr_number, gr.po_id, po.po_number, gr.warehouse_id, w.name, gr.receipt_date,
		        gr.subtotal, gr.tax_amount, gr.total_amount, gr.notes, gr.created_by, gr.created_at
		 FROM goods_receipts gr
		 JOIN purchase_orders po ON gr.po_id = po.id
		 JOIN warehouses w ON gr.warehouse_id = w.id
		 WHERE ($1 = '' OR gr.gr_number ILIKE '%' || $1 || '%' OR po.po_number ILIKE '%' || $1 || '%')
		   AND ($2 = 0 OR gr.warehouse_id = $2)
		 ORDER BY gr.id DESC LIMIT $3 OFFSET $4`, q, warehouseID, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var receipts []model.GoodsReceipt
	for rows.Next() {
		var gr model.GoodsReceipt
		var receiptDate time.Time
		if err := rows.Scan(&gr.ID, &gr.GRNumber, &gr.POID, &gr.PONumber, &gr.WarehouseID, &gr.WarehouseName,
			&receiptDate, &gr.Subtotal, &gr.TaxAmount, &gr.TotalAmount, &gr.Notes, &gr.CreatedBy, &gr.CreatedAt); err != nil {
			return nil, 0, err
		}
		gr.ReceiptDate = receiptDate.Format("2006-01-02")
		receipts = append(receipts, gr)
	}
	return receipts, total, nil
}

func (r *PurchaseRepo) FindGoodsReceiptByID(ctx context.Context, id int) (*model.GoodsReceipt, error) {
	gr := &model.GoodsReceipt{}
	var receiptDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT gr.id, gr.gr_number, gr.po_id, po.po_number, gr.warehouse_id, w.name, gr.receipt_date,
		        gr.subtotal, gr.tax_amount, gr.total_amount, gr.notes, gr.created_by, gr.created_at
		 FROM goods_receipts gr
		 JOIN purchase_orders po ON gr.po_id = po.id
		 JOIN warehouses w ON gr.warehouse_id = w.id
		 WHERE gr.id = $1`, id).Scan(
		&gr.ID, &gr.GRNumber, &gr.POID, &gr.PONumber, &gr.WarehouseID, &gr.WarehouseName,
		&receiptDate, &gr.Subtotal, &gr.TaxAmount, &gr.TotalAmount, &gr.Notes, &gr.CreatedBy, &gr.CreatedAt)
	if err != nil {
		return nil, err
	}
	gr.ReceiptDate = receiptDate.Format("2006-01-02")

	rows, err := r.db.Query(ctx,
		`SELECT gri.id, gri.gr_id, gri.po_item_id, gri.product_id, p.name, gri.quantity_received
		 FROM goods_receipt_items gri JOIN products p ON gri.product_id = p.id
		 WHERE gri.gr_id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item model.GoodsReceiptItem
		if err := rows.Scan(&item.ID, &item.GRID, &item.POItemID, &item.ProductID, &item.ProductName, &item.QuantityReceived); err != nil {
			return nil, err
		}
		gr.Items = append(gr.Items, item)
	}
	return gr, nil
}

func (r *PurchaseRepo) CreateGoodsReceipt(ctx context.Context, req model.CreateGoodsReceiptRequest, userID int) (*model.GoodsReceipt, error) {
	if req.WarehouseID <= 0 {
		return nil, fmt.Errorf("warehouse is required")
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var whExists int
	if err = tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1`, req.WarehouseID).Scan(&whExists); err != nil {
		return nil, fmt.Errorf("warehouse not found")
	}

	var poStatus string
	var supplierID int
	var poTaxRate float64
	err = tx.QueryRow(ctx,
		`SELECT status, supplier_id, tax_rate FROM purchase_orders WHERE id = $1 FOR UPDATE`, req.POID).
		Scan(&poStatus, &supplierID, &poTaxRate)
	if err != nil {
		return nil, fmt.Errorf("purchase order not found: %w", err)
	}
	if poStatus != "confirmed" {
		return nil, fmt.Errorf("purchase order must be in 'confirmed' status to receive goods, current: '%s'", poStatus)
	}

	var existingGR int
	err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM goods_receipts WHERE po_id = $1`, req.POID).Scan(&existingGR)
	if err != nil {
		return nil, err
	}
	if existingGR > 0 {
		return nil, fmt.Errorf("goods receipt already exists for this purchase order")
	}

	rows, err := tx.Query(ctx,
		`SELECT id, product_id, quantity, unit_price FROM purchase_order_items WHERE po_id = $1`, req.POID)
	if err != nil {
		return nil, err
	}
	poItems := make(map[int]poItemSnapshot)
	for rows.Next() {
		var id int
		var snap poItemSnapshot
		if err := rows.Scan(&id, &snap.ProductID, &snap.Quantity, &snap.UnitPrice); err != nil {
			rows.Close()
			return nil, err
		}
		poItems[id] = snap
	}
	rows.Close()

	receivedSubtotal, err := validateGoodsReceiptItems(req.Items, poItems)
	if err != nil {
		return nil, err
	}
	receivedSubtotal = roundMoney(receivedSubtotal)
	receivedTax, receivedTotal := calculateTaxTotals(receivedSubtotal, poTaxRate)

	grNumber, err := r.generateGRNumber(ctx)
	if err != nil {
		return nil, err
	}

	var grID int
	err = tx.QueryRow(ctx,
		`INSERT INTO goods_receipts (gr_number, po_id, warehouse_id, receipt_date, subtotal, tax_amount, total_amount, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		grNumber, req.POID, req.WarehouseID, req.ReceiptDate, receivedSubtotal, receivedTax, receivedTotal, req.Notes, userID).Scan(&grID)
	if err != nil {
		return nil, fmt.Errorf("failed to create goods receipt: %w", err)
	}

	for _, item := range req.Items {
		_, err = tx.Exec(ctx,
			`INSERT INTO goods_receipt_items (gr_id, po_item_id, product_id, quantity_received)
			 VALUES ($1, $2, $3, $4)`,
			grID, item.POItemID, item.ProductID, item.QuantityReceived)
		if err != nil {
			return nil, fmt.Errorf("failed to create GR item: %w", err)
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO inventory (product_id, warehouse_id, quantity, last_updated)
			 VALUES ($1, $2, $3, NOW())
			 ON CONFLICT (product_id, warehouse_id) DO UPDATE
			 SET quantity = inventory.quantity + $3, last_updated = NOW()`,
			item.ProductID, req.WarehouseID, item.QuantityReceived)
		if err != nil {
			return nil, fmt.Errorf("failed to update inventory: %w", err)
		}

		poItem := poItems[item.POItemID]
		_, err = tx.Exec(ctx,
			`UPDATE products SET cost = $1, updated_at = NOW() WHERE id = $2`,
			poItem.UnitPrice, item.ProductID)
		if err != nil {
			return nil, fmt.Errorf("failed to update product cost: %w", err)
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO stock_movements (product_id, warehouse_id, movement_type, quantity, reference_type, reference_id, notes, created_by)
			 VALUES ($1, $2, 'in', $3, 'goods_receipt', $4, $5, $6)`,
			item.ProductID, req.WarehouseID, item.QuantityReceived, grID, fmt.Sprintf("Goods receipt %s", grNumber), userID)
		if err != nil {
			return nil, fmt.Errorf("failed to record stock movement: %w", err)
		}
	}

	_, err = tx.Exec(ctx, `UPDATE purchase_orders SET status = 'received', updated_at = NOW() WHERE id = $1`, req.POID)
	if err != nil {
		return nil, err
	}

	// Create Accounts Payable for received goods + input tax
	_, err = tx.Exec(ctx,
		`INSERT INTO accounts_payable (supplier_id, po_id, amount, status, due_date)
		 VALUES ($1, $2, $3, 'unpaid', $4)`,
		supplierID, req.POID, receivedTotal, req.ReceiptDate)
	if err != nil {
		return nil, fmt.Errorf("failed to create AP: %w", err)
	}

	// Journal entry: Debit Inventory (1300) + Debit Input Tax (1400), Credit AP (2100)
	var jeID int
	jeNumber := fmt.Sprintf("JE-GR-%04d", grID)
	err = tx.QueryRow(ctx,
		`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
		 VALUES ($1, $2, $3, 'goods_receipt', $4, $5) RETURNING id`,
		jeNumber, req.ReceiptDate, fmt.Sprintf("Goods receipt %s", grNumber), grID, userID).Scan(&jeID)
	if err != nil {
		return nil, fmt.Errorf("failed to create journal entry: %w", err)
	}

	var inventoryAccID int
	if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1300'`).Scan(&inventoryAccID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description)
		 VALUES ($1, $2, $3, 0, $4)`,
		jeID, inventoryAccID, receivedSubtotal, "Inventory received"); err != nil {
		return nil, err
	}

	if receivedTax > 0 {
		var inputTaxAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1400'`).Scan(&inputTaxAccID); err != nil {
			return nil, fmt.Errorf("input tax account (1400) not found: %w", err)
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description)
			 VALUES ($1, $2, $3, 0, $4)`,
			jeID, inputTaxAccID, receivedTax, "Input VAT (PPN Masukan)"); err != nil {
			return nil, err
		}
	}

	var apAccID int
	if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '2100'`).Scan(&apAccID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description)
		 VALUES ($1, $2, 0, $3, $4)`,
		jeID, apAccID, receivedTotal, "Accounts payable recorded"); err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindGoodsReceiptByID(ctx, grID)
}
