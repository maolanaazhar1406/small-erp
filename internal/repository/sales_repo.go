package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type SalesRepo struct {
	db *pgxpool.Pool
}

func NewSalesRepo(db *pgxpool.Pool) *SalesRepo {
	return &SalesRepo{db: db}
}

func (r *SalesRepo) generateSONumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM sales_orders`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SO-%s-%04d", time.Now().Format("20060102"), count), nil
}

func validateSalesOrderStock(items []model.CreateSalesOrderItemRequest, available map[int]float64) error {
	required := make(map[int]float64)
	for _, item := range items {
		if item.ProductID <= 0 {
			return fmt.Errorf("product is required")
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("quantity for product %d must be greater than zero", item.ProductID)
		}
		required[item.ProductID] += item.Quantity
	}

	for productID, quantity := range required {
		if quantity > available[productID] {
			return fmt.Errorf("insufficient available stock for product %d: available %.2f, requested %.2f",
				productID, available[productID], quantity)
		}
	}
	return nil
}

func deductInventory(ctx context.Context, tx pgx.Tx, warehouseID, productID int, quantity float64) error {
	if quantity <= 0 {
		return fmt.Errorf("quantity for product %d must be greater than zero", productID)
	}
	var remaining float64
	err := tx.QueryRow(ctx,
		`UPDATE inventory SET quantity = quantity - $1, last_updated = NOW()
		 WHERE warehouse_id = $2 AND product_id = $3 AND quantity >= $1
		 RETURNING quantity`,
		quantity, warehouseID, productID).Scan(&remaining)
	if errors.Is(err, pgx.ErrNoRows) {
		var currentQty float64
		if stockErr := tx.QueryRow(ctx,
			`SELECT quantity FROM inventory WHERE warehouse_id = $1 AND product_id = $2`,
			warehouseID, productID).Scan(&currentQty); stockErr != nil {
			return fmt.Errorf("product %d not found in warehouse %d inventory", productID, warehouseID)
		}
		return fmt.Errorf("insufficient stock for product %d in warehouse %d: available %.2f, required %.2f",
			productID, warehouseID, currentQty, quantity)
	}
	return err
}

func validateAndLockSalesOrderStock(ctx context.Context, tx pgx.Tx, warehouseID int, items []model.CreateSalesOrderItemRequest, excludeOrderID int) error {
	if warehouseID <= 0 {
		return fmt.Errorf("warehouse is required")
	}

	productIDs := make(map[int]struct{})
	for _, item := range items {
		productIDs[item.ProductID] = struct{}{}
	}
	orderedProductIDs := make([]int, 0, len(productIDs))
	for productID := range productIDs {
		orderedProductIDs = append(orderedProductIDs, productID)
	}
	sort.Ints(orderedProductIDs)

	availableByProduct := make(map[int]float64, len(productIDs))
	for _, productID := range orderedProductIDs {
		if productID <= 0 {
			return fmt.Errorf("product is required")
		}
		var onHand, reserved float64
		err := tx.QueryRow(ctx,
			`SELECT quantity FROM inventory WHERE warehouse_id = $1 AND product_id = $2 FOR UPDATE`,
			warehouseID, productID).Scan(&onHand)
		if errors.Is(err, pgx.ErrNoRows) {
			availableByProduct[productID] = 0
			continue
		}
		if err != nil {
			return fmt.Errorf("failed to check stock for product %d: %w", productID, err)
		}

		err = tx.QueryRow(ctx,
			`SELECT COALESCE(SUM(soi.quantity), 0)
			 FROM sales_order_items soi
			 JOIN sales_orders so ON so.id = soi.so_id
			 WHERE soi.product_id = $1
			   AND so.warehouse_id = $2
			   AND so.status IN ('draft', 'confirmed')
			   AND so.id <> $3`,
			productID, warehouseID, excludeOrderID).Scan(&reserved)
		if err != nil {
			return fmt.Errorf("failed to check reserved stock for product %d: %w", productID, err)
		}

		available := onHand - reserved
		if available < 0 {
			available = 0
		}
		availableByProduct[productID] = available
	}
	return validateSalesOrderStock(items, availableByProduct)
}

func (r *SalesRepo) List(ctx context.Context, page, perPage int, q string, warehouseID int) ([]model.SalesOrder, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM sales_orders so
		 JOIN customers c ON so.customer_id = c.id
		 WHERE ($1 = '' OR so.so_number ILIKE '%' || $1 || '%' OR c.name ILIKE '%' || $1 || '%')
		   AND ($2 = 0 OR so.warehouse_id = $2)`, q, warehouseID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT so.id, so.so_number, so.customer_id, c.name, so.warehouse_id, w.name,
		        so.tax_id, COALESCE(t.name, ''), so.tax_rate, so.subtotal, so.tax_amount,
		        so.order_date, so.status, so.total_amount, so.notes, so.created_by, so.created_at, so.updated_at
		 FROM sales_orders so
		 JOIN customers c ON so.customer_id = c.id
		 JOIN warehouses w ON so.warehouse_id = w.id
		 LEFT JOIN tax_rates t ON so.tax_id = t.id
		 WHERE ($1 = '' OR so.so_number ILIKE '%' || $1 || '%' OR c.name ILIKE '%' || $1 || '%')
		   AND ($2 = 0 OR so.warehouse_id = $2)
		 ORDER BY so.id DESC LIMIT $3 OFFSET $4`, q, warehouseID, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var orders []model.SalesOrder
	for rows.Next() {
		var o model.SalesOrder
		var orderDate time.Time
		if err := rows.Scan(&o.ID, &o.SONumber, &o.CustomerID, &o.CustomerName, &o.WarehouseID, &o.WarehouseName,
			&o.TaxID, &o.TaxName, &o.TaxRate, &o.Subtotal, &o.TaxAmount,
			&orderDate, &o.Status, &o.TotalAmount, &o.Notes, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, 0, err
		}
		o.OrderDate = orderDate.Format("2006-01-02")
		orders = append(orders, o)
	}
	return orders, total, nil
}

func (r *SalesRepo) FindByID(ctx context.Context, id int) (*model.SalesOrder, error) {
	o := &model.SalesOrder{}
	var orderDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT so.id, so.so_number, so.customer_id, c.name, so.warehouse_id, w.name,
		        so.tax_id, COALESCE(t.name, ''), so.tax_rate, so.subtotal, so.tax_amount,
		        so.order_date, so.status, so.total_amount, so.notes, so.created_by, so.created_at, so.updated_at
		 FROM sales_orders so
		 JOIN customers c ON so.customer_id = c.id
		 JOIN warehouses w ON so.warehouse_id = w.id
		 LEFT JOIN tax_rates t ON so.tax_id = t.id
		 WHERE so.id = $1`, id).Scan(
		&o.ID, &o.SONumber, &o.CustomerID, &o.CustomerName, &o.WarehouseID, &o.WarehouseName,
		&o.TaxID, &o.TaxName, &o.TaxRate, &o.Subtotal, &o.TaxAmount,
		&orderDate, &o.Status, &o.TotalAmount, &o.Notes, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.OrderDate = orderDate.Format("2006-01-02")

	rows, err := r.db.Query(ctx,
		`SELECT soi.id, soi.so_id, soi.product_id, p.name, soi.quantity, soi.unit_price, soi.total_price
		 FROM sales_order_items soi JOIN products p ON soi.product_id = p.id
		 WHERE soi.so_id = $1 ORDER BY soi.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item model.SalesOrderItem
		if err := rows.Scan(&item.ID, &item.SOID, &item.ProductID, &item.ProductName,
			&item.Quantity, &item.UnitPrice, &item.TotalPrice); err != nil {
			return nil, err
		}
		o.Items = append(o.Items, item)
	}
	return o, nil
}

func (r *SalesRepo) Create(ctx context.Context, req model.CreateSalesOrderRequest, userID int) (*model.SalesOrder, error) {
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

	if err := validateAndLockSalesOrderStock(ctx, tx, req.WarehouseID, req.Items, 0); err != nil {
		return nil, err
	}

	resolvedTaxID, taxRate, err := resolveTaxForOrder(ctx, tx, req.TaxID, req.OrderDate, "sales")
	if err != nil {
		return nil, err
	}

	soNumber, err := r.generateSONumber(ctx)
	if err != nil {
		return nil, err
	}

	var subtotal float64
	for _, item := range req.Items {
		if item.UnitPrice < 0 {
			return nil, fmt.Errorf("unit price for product %d cannot be negative", item.ProductID)
		}
		subtotal += item.Quantity * item.UnitPrice
	}
	subtotal = roundMoney(subtotal)
	taxAmount, totalAmount := calculateTaxTotals(subtotal, taxRate)

	var soID int
	err = tx.QueryRow(ctx,
		`INSERT INTO sales_orders (so_number, customer_id, warehouse_id, tax_id, tax_rate, subtotal, tax_amount, order_date, status, total_amount, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft', $9, $10, $11) RETURNING id`,
		soNumber, req.CustomerID, req.WarehouseID, resolvedTaxID, taxRate, subtotal, taxAmount, req.OrderDate, totalAmount, req.Notes, userID).Scan(&soID)
	if err != nil {
		return nil, fmt.Errorf("failed to create SO: %w", err)
	}

	for _, item := range req.Items {
		_, err = tx.Exec(ctx,
			`INSERT INTO sales_order_items (so_id, product_id, quantity, unit_price, total_price)
			 VALUES ($1, $2, $3, $4, $5)`,
			soID, item.ProductID, item.Quantity, item.UnitPrice, roundMoney(item.Quantity*item.UnitPrice))
		if err != nil {
			return nil, fmt.Errorf("failed to create SO item: %w", err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, soID)
}

func salesOrderItemsEqual(existing, next []model.CreateSalesOrderItemRequest) bool {
	if len(existing) != len(next) {
		return false
	}
	for i := range existing {
		if existing[i].ProductID != next[i].ProductID ||
			existing[i].Quantity != next[i].Quantity ||
			existing[i].UnitPrice != next[i].UnitPrice {
			return false
		}
	}
	return true
}

func (r *SalesRepo) Update(ctx context.Context, id int, req model.UpdateSalesOrderRequest) (*model.SalesOrder, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status string
	var currentWarehouseID int
	var currentOrderDate time.Time
	var currentTaxID *int
	var currentTaxRate float64
	var currentSubtotal float64
	err = tx.QueryRow(ctx,
		`SELECT status, warehouse_id, order_date, tax_id, tax_rate, subtotal FROM sales_orders WHERE id = $1 FOR UPDATE`, id).
		Scan(&status, &currentWarehouseID, &currentOrderDate, &currentTaxID, &currentTaxRate, &currentSubtotal)
	if err != nil {
		return nil, err
	}
	if status != "draft" {
		return nil, fmt.Errorf("can only update sales orders in draft status")
	}

	effectiveWarehouseID := currentWarehouseID
	if req.WarehouseID > 0 {
		var whExists int
		if err = tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1`, req.WarehouseID).Scan(&whExists); err != nil {
			return nil, fmt.Errorf("warehouse not found")
		}
		effectiveWarehouseID = req.WarehouseID
	}

	effectiveOrderDate := currentOrderDate.Format("2006-01-02")
	if req.OrderDate != "" {
		effectiveOrderDate = req.OrderDate
	}

	resolvedTaxID := currentTaxID
	taxRate := currentTaxRate
	if req.TaxID != nil {
		resolvedTaxID, taxRate, err = resolveTaxForOrder(ctx, tx, req.TaxID, effectiveOrderDate, "sales")
		if err != nil {
			return nil, err
		}
	}

	itemsChanged := false
	rows, err := tx.Query(ctx,
		`SELECT product_id, quantity, unit_price FROM sales_order_items WHERE so_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	var existingItems []model.CreateSalesOrderItemRequest
	for rows.Next() {
		var it model.CreateSalesOrderItemRequest
		if err := rows.Scan(&it.ProductID, &it.Quantity, &it.UnitPrice); err != nil {
			rows.Close()
			return nil, err
		}
		existingItems = append(existingItems, it)
	}
	rows.Close()

	warehouseChanged := effectiveWarehouseID != currentWarehouseID
	if len(req.Items) > 0 {
		for _, item := range req.Items {
			if item.UnitPrice < 0 {
				return nil, fmt.Errorf("unit price for product %d cannot be negative", item.ProductID)
			}
		}
		itemsChanged = !salesOrderItemsEqual(existingItems, req.Items)
		if itemsChanged || warehouseChanged {
			if err := validateAndLockSalesOrderStock(ctx, tx, effectiveWarehouseID, req.Items, id); err != nil {
				return nil, err
			}
		}
	} else if warehouseChanged && len(existingItems) > 0 {
		if err := validateAndLockSalesOrderStock(ctx, tx, effectiveWarehouseID, existingItems, id); err != nil {
			return nil, err
		}
	}

	if req.CustomerID != 0 || req.WarehouseID > 0 || req.OrderDate != "" || req.Notes != "" || req.TaxID != nil {
		query := `UPDATE sales_orders SET updated_at = NOW(), tax_id = $1, tax_rate = $2`
		args := []interface{}{resolvedTaxID, taxRate}
		argIdx := 3
		if req.CustomerID != 0 {
			query += fmt.Sprintf(", customer_id = $%d", argIdx)
			args = append(args, req.CustomerID)
			argIdx++
		}
		if req.WarehouseID > 0 {
			query += fmt.Sprintf(", warehouse_id = $%d", argIdx)
			args = append(args, req.WarehouseID)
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
	if itemsChanged {
		_, err = tx.Exec(ctx, `DELETE FROM sales_order_items WHERE so_id = $1`, id)
		if err != nil {
			return nil, err
		}

		subtotal = 0
		for _, item := range req.Items {
			total := roundMoney(item.Quantity * item.UnitPrice)
			subtotal += total
			_, err = tx.Exec(ctx,
				`INSERT INTO sales_order_items (so_id, product_id, quantity, unit_price, total_price) VALUES ($1, $2, $3, $4, $5)`,
				id, item.ProductID, item.Quantity, item.UnitPrice, total)
			if err != nil {
				return nil, err
			}
		}
		subtotal = roundMoney(subtotal)
	}

	taxAmount, totalAmount := calculateTaxTotals(subtotal, taxRate)
	_, err = tx.Exec(ctx,
		`UPDATE sales_orders SET subtotal = $1, tax_amount = $2, total_amount = $3, updated_at = NOW() WHERE id = $4`,
		subtotal, taxAmount, totalAmount, id)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *SalesRepo) UpdateStatus(ctx context.Context, id int, status string, userID int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	var warehouseID int
	err = tx.QueryRow(ctx, `SELECT status, warehouse_id FROM sales_orders WHERE id = $1 FOR UPDATE`, id).Scan(&currentStatus, &warehouseID)
	if err != nil {
		return err
	}

	validTransitions := map[string][]string{
		"draft":     {"confirmed", "cancelled"},
		"confirmed": {"delivered", "cancelled"},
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

	if status == "confirmed" {
		rows, err := tx.Query(ctx,
			`SELECT product_id, quantity, unit_price FROM sales_order_items WHERE so_id = $1`, id)
		if err != nil {
			return err
		}
		var items []model.CreateSalesOrderItemRequest
		for rows.Next() {
			var it model.CreateSalesOrderItemRequest
			if err := rows.Scan(&it.ProductID, &it.Quantity, &it.UnitPrice); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := validateAndLockSalesOrderStock(ctx, tx, warehouseID, items, id); err != nil {
			return err
		}
	}

	if status == "delivered" {
		rows, err := tx.Query(ctx,
			`SELECT soi.product_id, SUM(soi.quantity), p.cost
			 FROM sales_order_items soi
			 JOIN products p ON soi.product_id = p.id
			 WHERE soi.so_id = $1
			 GROUP BY soi.product_id, p.cost
			 ORDER BY soi.product_id`, id)
		if err != nil {
			return err
		}

		type soItem struct {
			ProductID int
			Quantity  float64
			Cost      float64
		}
		var items []soItem
		for rows.Next() {
			var item soItem
			if err := rows.Scan(&item.ProductID, &item.Quantity, &item.Cost); err != nil {
				rows.Close()
				return err
			}
			items = append(items, item)
		}
		rows.Close()

		var totalCOGS float64
		for _, item := range items {
			if err = deductInventory(ctx, tx, warehouseID, item.ProductID, item.Quantity); err != nil {
				return err
			}

			_, err = tx.Exec(ctx,
				`INSERT INTO stock_movements (product_id, warehouse_id, movement_type, quantity, reference_type, reference_id, notes, created_by)
				 VALUES ($1, $2, 'out', $3, 'sales_order', $4, 'Goods issued for sales', $5)`,
				item.ProductID, warehouseID, item.Quantity, id, userID)
			if err != nil {
				return err
			}

			totalCOGS += item.Quantity * item.Cost
		}

		var subtotal, taxAmount, totalAmount float64
		var customerID int
		var orderDate time.Time
		var soNumber string
		err = tx.QueryRow(ctx,
			`SELECT customer_id, subtotal, tax_amount, total_amount, order_date, so_number FROM sales_orders WHERE id = $1`, id).
			Scan(&customerID, &subtotal, &taxAmount, &totalAmount, &orderDate, &soNumber)
		if err != nil {
			return err
		}
		// Fallback for legacy rows created before tax columns existed
		if subtotal == 0 && totalAmount > 0 {
			subtotal = totalAmount
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO accounts_receivable (customer_id, so_id, amount, status, due_date)
			 VALUES ($1, $2, $3, 'unpaid', $4)`,
			customerID, id, totalAmount, orderDate)
		if err != nil {
			return fmt.Errorf("failed to create AR: %w", err)
		}

		var jeID int
		jeNumber := fmt.Sprintf("JE-SO-%04d", id)
		err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
			 VALUES ($1, $2, $3, 'sales_order', $4, $5) RETURNING id`,
			jeNumber, orderDate, fmt.Sprintf("Sales delivery %s", soNumber), id, userID).Scan(&jeID)
		if err != nil {
			return err
		}

		var arAccID, revenueAccID, cogsAccID, invAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1200'`).Scan(&arAccID); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '4100'`).Scan(&revenueAccID); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '5100'`).Scan(&cogsAccID); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1300'`).Scan(&invAccID); err != nil {
			return err
		}

		// Debit AR (1200) for total invoice (subtotal + output tax)
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, 'Accounts receivable')`,
			jeID, arAccID, totalAmount); err != nil {
			return err
		}
		// Credit Sales Revenue (4100) for net subtotal
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, 'Sales revenue')`,
			jeID, revenueAccID, subtotal); err != nil {
			return err
		}
		// Credit Output Tax (2200) when tax > 0
		if taxAmount > 0 {
			var outputTaxAccID int
			if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '2200'`).Scan(&outputTaxAccID); err != nil {
				return fmt.Errorf("output tax account (2200) not found: %w", err)
			}
			if _, err = tx.Exec(ctx,
				`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, 'Output VAT (PPN Keluaran)')`,
				jeID, outputTaxAccID, taxAmount); err != nil {
				return err
			}
		}

		if totalCOGS > 0 {
			if _, err = tx.Exec(ctx,
				`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, 'Cost of goods sold')`,
				jeID, cogsAccID, totalCOGS); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx,
				`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, 'Inventory reduction')`,
				jeID, invAccID, totalCOGS); err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(ctx, `UPDATE sales_orders SET status = $1, updated_at = NOW() WHERE id = $2`, status, id)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
