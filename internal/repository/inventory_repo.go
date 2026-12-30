package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type InventoryRepo struct {
	db *pgxpool.Pool
}

func NewInventoryRepo(db *pgxpool.Pool) *InventoryRepo {
	return &InventoryRepo{db: db}
}

func validateStockAdjustment(currentQty, reservedQty, delta float64) error {
	if delta == 0 {
		return fmt.Errorf("adjustment quantity cannot be zero")
	}
	newQty := currentQty + delta
	if newQty < 0 {
		return fmt.Errorf("insufficient stock: current %.2f, adjustment %.2f", currentQty, delta)
	}
	if newQty < reservedQty {
		return fmt.Errorf("cannot reduce stock below reserved quantity: reserved %.2f, resulting %.2f", reservedQty, newQty)
	}
	return nil
}

func (r *InventoryRepo) List(ctx context.Context, page, perPage, warehouseID int) ([]model.Inventory, int, error) {
	countQuery := `SELECT COUNT(*) FROM inventory i`
	listQuery := `SELECT i.id, i.product_id, p.code, p.name, i.warehouse_id, w.name, i.quantity,
		        GREATEST(i.quantity - COALESCE((
		            SELECT SUM(soi.quantity)
		            FROM sales_order_items soi
		            JOIN sales_orders so ON so.id = soi.so_id
		            WHERE soi.product_id = i.product_id
		              AND so.warehouse_id = i.warehouse_id
		              AND so.status IN ('draft', 'confirmed')
		        ), 0), 0) AS available_quantity,
		        i.last_updated
		 FROM inventory i
		 JOIN products p ON i.product_id = p.id
		 JOIN warehouses w ON i.warehouse_id = w.id`

	args := []interface{}{}
	argIdx := 1
	if warehouseID > 0 {
		countQuery += fmt.Sprintf(` WHERE i.warehouse_id = $%d`, argIdx)
		listQuery += fmt.Sprintf(` WHERE i.warehouse_id = $%d`, argIdx)
		args = append(args, warehouseID)
		argIdx++
	}

	var total int
	err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	listQuery += fmt.Sprintf(` ORDER BY w.name, p.name LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, perPage, offset)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var inventory []model.Inventory
	for rows.Next() {
		var inv model.Inventory
		if err := rows.Scan(&inv.ID, &inv.ProductID, &inv.ProductCode, &inv.ProductName,
			&inv.WarehouseID, &inv.WarehouseName, &inv.Quantity, &inv.Available, &inv.LastUpdated); err != nil {
			return nil, 0, err
		}
		inventory = append(inventory, inv)
	}
	return inventory, total, nil
}

func (r *InventoryRepo) GetByProductAndWarehouse(ctx context.Context, productID, warehouseID int) (*model.Inventory, error) {
	inv := &model.Inventory{}
	err := r.db.QueryRow(ctx,
		`SELECT i.id, i.product_id, p.code, p.name, i.warehouse_id, w.name, i.quantity,
		        GREATEST(i.quantity - COALESCE((
		            SELECT SUM(soi.quantity)
		            FROM sales_order_items soi
		            JOIN sales_orders so ON so.id = soi.so_id
		            WHERE soi.product_id = i.product_id
		              AND so.warehouse_id = i.warehouse_id
		              AND so.status IN ('draft', 'confirmed')
		        ), 0), 0) AS available_quantity,
		        i.last_updated
		 FROM inventory i
		 JOIN products p ON i.product_id = p.id
		 JOIN warehouses w ON i.warehouse_id = w.id
		 WHERE i.product_id = $1 AND i.warehouse_id = $2`, productID, warehouseID).Scan(
		&inv.ID, &inv.ProductID, &inv.ProductCode, &inv.ProductName,
		&inv.WarehouseID, &inv.WarehouseName, &inv.Quantity, &inv.Available, &inv.LastUpdated)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (r *InventoryRepo) ListMovements(ctx context.Context, page, perPage, productID, warehouseID int) ([]model.StockMovement, int, error) {
	countQuery := `SELECT COUNT(*) FROM stock_movements sm`
	listQuery := `SELECT sm.id, sm.product_id, p.name, sm.warehouse_id, w.name, sm.movement_type, sm.quantity,
		COALESCE(sm.reference_type, ''), COALESCE(sm.reference_id, 0), COALESCE(sm.notes, ''),
		COALESCE(sm.created_by, 0), sm.created_at
		FROM stock_movements sm
		JOIN products p ON sm.product_id = p.id
		JOIN warehouses w ON sm.warehouse_id = w.id`

	var where []string
	args := []interface{}{}
	argIdx := 1

	if productID > 0 {
		where = append(where, fmt.Sprintf(`sm.product_id = $%d`, argIdx))
		args = append(args, productID)
		argIdx++
	}
	if warehouseID > 0 {
		where = append(where, fmt.Sprintf(`sm.warehouse_id = $%d`, argIdx))
		args = append(args, warehouseID)
		argIdx++
	}
	if len(where) > 0 {
		clause := ` WHERE ` + strings.Join(where, " AND ")
		countQuery += clause
		listQuery += clause
	}

	var total int
	err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	listQuery += fmt.Sprintf(` ORDER BY sm.created_at DESC LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, perPage, offset)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var movements []model.StockMovement
	for rows.Next() {
		var m model.StockMovement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.ProductName, &m.WarehouseID, &m.WarehouseName,
			&m.MovementType, &m.Quantity, &m.ReferenceType, &m.ReferenceID, &m.Notes, &m.CreatedBy, &m.CreatedAt); err != nil {
			return nil, 0, err
		}
		movements = append(movements, m)
	}
	return movements, total, nil
}

func (r *InventoryRepo) CreateAdjustment(ctx context.Context, req model.StockAdjustmentRequest, userID int) (*model.Inventory, error) {
	if req.WarehouseID <= 0 {
		return nil, fmt.Errorf("warehouse is required")
	}
	if req.ProductID <= 0 {
		return nil, fmt.Errorf("product is required")
	}
	if req.Quantity == 0 {
		return nil, fmt.Errorf("adjustment quantity cannot be zero")
	}

	notes := strings.TrimSpace(req.Notes)
	if notes == "" {
		notes = strings.TrimSpace(req.Reason)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var exists int
	if err = tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1`, req.WarehouseID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("warehouse not found")
	}
	if err = tx.QueryRow(ctx, `SELECT 1 FROM products WHERE id = $1`, req.ProductID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("product not found")
	}

	// Ensure inventory row exists for (product_id, warehouse_id) before locking
	_, err = tx.Exec(ctx,
		`INSERT INTO inventory (product_id, warehouse_id, quantity, last_updated)
		 VALUES ($1, $2, 0, NOW())
		 ON CONFLICT (product_id, warehouse_id) DO NOTHING`,
		req.ProductID, req.WarehouseID)
	if err != nil {
		return nil, err
	}

	var currentQty float64
	err = tx.QueryRow(ctx,
		`SELECT quantity FROM inventory WHERE product_id = $1 AND warehouse_id = $2 FOR UPDATE`,
		req.ProductID, req.WarehouseID).Scan(&currentQty)
	if err != nil {
		return nil, fmt.Errorf("failed to lock inventory: %w", err)
	}

	var reservedQty float64
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(soi.quantity), 0)
		 FROM sales_order_items soi
		 JOIN sales_orders so ON so.id = soi.so_id
		 WHERE soi.product_id = $1
		   AND so.warehouse_id = $2
		   AND so.status IN ('draft', 'confirmed')`,
		req.ProductID, req.WarehouseID).Scan(&reservedQty)
	if err != nil {
		return nil, fmt.Errorf("failed to check reserved stock: %w", err)
	}

	if err = validateStockAdjustment(currentQty, reservedQty, req.Quantity); err != nil {
		return nil, err
	}

	newQty := currentQty + req.Quantity
	_, err = tx.Exec(ctx,
		`UPDATE inventory SET quantity = $1, last_updated = NOW()
		 WHERE product_id = $2 AND warehouse_id = $3`,
		newQty, req.ProductID, req.WarehouseID)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO stock_movements (product_id, warehouse_id, movement_type, quantity, reference_type, notes, created_by)
		 VALUES ($1, $2, 'adjustment', $3, 'adjustment', $4, $5)`,
		req.ProductID, req.WarehouseID, req.Quantity, notes, userID)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.GetByProductAndWarehouse(ctx, req.ProductID, req.WarehouseID)
}

func (r *InventoryRepo) CreateOpeningStock(ctx context.Context, req model.CreateOpeningStockRequest, userID int) (map[string]interface{}, error) {
	if req.EntryDate == "" {
		return nil, fmt.Errorf("entry_date is required")
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("at least one item is required")
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	type resultItem struct {
		WarehouseID int     `json:"warehouse_id"`
		ProductID   int     `json:"product_id"`
		Quantity    float64 `json:"quantity"`
		UnitCost    float64 `json:"unit_cost"`
		TotalCost   float64 `json:"total_cost"`
	}
	var results []resultItem
	var totalValue float64

	for _, item := range req.Items {
		if item.WarehouseID <= 0 {
			return nil, fmt.Errorf("warehouse_id is required")
		}
		if item.ProductID <= 0 {
			return nil, fmt.Errorf("product_id is required")
		}
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("quantity must be greater than 0")
		}

		var whExists int
		if err = tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1`, item.WarehouseID).Scan(&whExists); err != nil {
			return nil, fmt.Errorf("warehouse not found")
		}
		var productCost float64
		if err = tx.QueryRow(ctx, `SELECT COALESCE(cost,0) FROM products WHERE id = $1`, item.ProductID).Scan(&productCost); err != nil {
			return nil, fmt.Errorf("product not found")
		}
		unitCost := item.UnitCost
		if unitCost <= 0 {
			unitCost = productCost
		}

		var existingMoves int
		if err = tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM stock_movements WHERE product_id = $1 AND warehouse_id = $2`,
			item.ProductID, item.WarehouseID).Scan(&existingMoves); err != nil {
			return nil, err
		}
		if existingMoves > 0 {
			return nil, fmt.Errorf("cannot create opening stock: product %d in warehouse %d already has stock movements", item.ProductID, item.WarehouseID)
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO inventory (product_id, warehouse_id, quantity, last_updated)
			 VALUES ($1, $2, 0, NOW())
			 ON CONFLICT (product_id, warehouse_id) DO NOTHING`,
			item.ProductID, item.WarehouseID)
		if err != nil {
			return nil, err
		}
		var currentQty float64
		if err = tx.QueryRow(ctx,
			`SELECT quantity FROM inventory WHERE product_id = $1 AND warehouse_id = $2 FOR UPDATE`,
			item.ProductID, item.WarehouseID).Scan(&currentQty); err != nil {
			return nil, err
		}
		if currentQty != 0 {
			return nil, fmt.Errorf("cannot create opening stock: product %d in warehouse %d already has quantity", item.ProductID, item.WarehouseID)
		}

		if _, err = tx.Exec(ctx,
			`UPDATE inventory SET quantity = $1, last_updated = NOW() WHERE product_id = $2 AND warehouse_id = $3`,
			item.Quantity, item.ProductID, item.WarehouseID); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO stock_movements (product_id, warehouse_id, movement_type, quantity, reference_type, notes, created_by)
			 VALUES ($1, $2, 'in', $3, 'opening_stock', $4, $5)`,
			item.ProductID, item.WarehouseID, item.Quantity, strings.TrimSpace(req.Notes), userID); err != nil {
			return nil, err
		}
		if unitCost > 0 {
			if _, err = tx.Exec(ctx, `UPDATE products SET cost = $1, updated_at = NOW() WHERE id = $2 AND (cost IS NULL OR cost = 0)`, unitCost, item.ProductID); err != nil {
				return nil, err
			}
		}

		lineTotal := roundMoney(item.Quantity * unitCost)
		totalValue += lineTotal
		results = append(results, resultItem{WarehouseID: item.WarehouseID, ProductID: item.ProductID, Quantity: item.Quantity, UnitCost: unitCost, TotalCost: lineTotal})
	}

	totalValue = roundMoney(totalValue)
	var journalID interface{}
	if totalValue > 0 {
		var jeID int
		jeNumber := fmt.Sprintf("JE-OBSTK-%d", time.Now().Unix())
		if err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, created_by)
			 VALUES ($1, $2, $3, 'opening_stock', $4) RETURNING id`,
			jeNumber, req.EntryDate, func() string {
				if strings.TrimSpace(req.Notes) != "" {
					return "Opening stock - " + strings.TrimSpace(req.Notes)
				}
				return "Opening stock"
			}(), userID).Scan(&jeID); err != nil {
			return nil, err
		}
		var invAccID, equityAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1300'`).Scan(&invAccID); err != nil {
			return nil, fmt.Errorf("inventory account (1300) not found: %w", err)
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '3100'`).Scan(&equityAccID); err != nil {
			return nil, fmt.Errorf("equity account (3100) not found: %w", err)
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1,$2,$3,0,'Opening inventory')`,
			jeID, invAccID, totalValue); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1,$2,0,$3,'Opening inventory offset')`,
			jeID, equityAccID, totalValue); err != nil {
			return nil, err
		}
		journalID = jeID
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"entry_date":  req.EntryDate,
		"notes":       req.Notes,
		"items_count": len(results),
		"total_value": totalValue,
		"journal_id":  journalID,
		"items":       results,
	}, nil
}

func (r *InventoryRepo) ListOpeningStocks(ctx context.Context, page, perPage int) ([]map[string]interface{}, int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE reference_type = 'opening_stock'`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT sm.id, sm.product_id, p.name, sm.warehouse_id, w.name, sm.quantity, COALESCE(p.cost,0), COALESCE(sm.notes,''), sm.created_at
		 FROM stock_movements sm
		 JOIN products p ON sm.product_id = p.id
		 JOIN warehouses w ON sm.warehouse_id = w.id
		 WHERE sm.reference_type = 'opening_stock'
		 ORDER BY sm.created_at DESC, sm.id DESC
		 LIMIT $1 OFFSET $2`, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, productID, warehouseID int
		var productName, warehouseName, notes string
		var qty, cost float64
		var createdAt time.Time
		if err := rows.Scan(&id, &productID, &productName, &warehouseID, &warehouseName, &qty, &cost, &notes, &createdAt); err != nil {
			return nil, 0, err
		}
		items = append(items, map[string]interface{}{
			"id":             id,
			"product_id":     productID,
			"product_name":   productName,
			"warehouse_id":   warehouseID,
			"warehouse_name": warehouseName,
			"quantity":       qty,
			"unit_cost":      cost,
			"total_cost":     roundMoney(qty * cost),
			"notes":          notes,
			"created_at":     createdAt,
		})
	}
	return items, total, nil
}

func (r *InventoryRepo) DeleteOpeningStock(ctx context.Context, movementID int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var productID, warehouseID int
	var qty float64
	var refType string
	var notes string
	var createdAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT product_id, warehouse_id, quantity, reference_type, COALESCE(notes,''), created_at
		 FROM stock_movements WHERE id = $1 FOR UPDATE`, movementID).
		Scan(&productID, &warehouseID, &qty, &refType, &notes, &createdAt)
	if err != nil {
		return err
	}
	if refType != "opening_stock" {
		return fmt.Errorf("only opening stock movements can be deleted")
	}

	var later int
	if err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM stock_movements WHERE product_id = $1 AND warehouse_id = $2 AND id <> $3`,
		productID, warehouseID, movementID).Scan(&later); err != nil {
		return err
	}
	if later > 0 {
		return fmt.Errorf("cannot delete opening stock because later stock movements exist")
	}

	tag, err := tx.Exec(ctx,
		`UPDATE inventory SET quantity = quantity - $1, last_updated = NOW()
		 WHERE product_id = $2 AND warehouse_id = $3 AND quantity >= $1`,
		qty, productID, warehouseID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("cannot reverse inventory for opening stock")
	}

	var unitCost float64
	_ = tx.QueryRow(ctx, `SELECT COALESCE(cost,0) FROM products WHERE id = $1`, productID).Scan(&unitCost)
	totalValue := roundMoney(qty * unitCost)
	if totalValue > 0 {
		var jeID int
		jeNumber := fmt.Sprintf("JE-OBSTK-REV-%d", movementID)
		if err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id)
			 VALUES ($1, $2, $3, 'opening_stock_reversal', $4) RETURNING id`,
			jeNumber, createdAt.Format("2006-01-02"), fmt.Sprintf("Reversal opening stock movement #%d", movementID), movementID).Scan(&jeID); err != nil {
			return err
		}
		var invAccID, equityAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1300'`).Scan(&invAccID); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '3100'`).Scan(&equityAccID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1,$2,$3,0,'Reverse opening inventory')`, jeID, equityAccID, totalValue); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1,$2,0,$3,'Reverse opening inventory')`, jeID, invAccID, totalValue); err != nil {
			return err
		}
	}

	if _, err = tx.Exec(ctx, `DELETE FROM stock_movements WHERE id = $1`, movementID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
