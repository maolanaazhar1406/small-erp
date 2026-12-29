package repository

import (
	"context"
	"fmt"
	"strings"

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
