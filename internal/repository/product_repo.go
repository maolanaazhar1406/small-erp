package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type ProductRepo struct {
	db *pgxpool.Pool
}

func NewProductRepo(db *pgxpool.Pool) *ProductRepo {
	return &ProductRepo{db: db}
}

// ---- Product Categories ----

func (r *ProductRepo) ListCategories(ctx context.Context, page, perPage int, q string) ([]model.ProductCategory, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM product_categories
		 WHERE ($1 = '' OR name ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT id, name, description, created_at, updated_at FROM product_categories
		 WHERE ($1 = '' OR name ILIKE '%' || $1 || '%')
		 ORDER BY id LIMIT $2 OFFSET $3`,
		q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var cats []model.ProductCategory
	for rows.Next() {
		var c model.ProductCategory
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, 0, err
		}
		cats = append(cats, c)
	}
	return cats, total, nil
}

func (r *ProductRepo) FindCategoryByID(ctx context.Context, id int) (*model.ProductCategory, error) {
	c := &model.ProductCategory{}
	err := r.db.QueryRow(ctx,
		`SELECT id, name, description, created_at, updated_at FROM product_categories WHERE id = $1`, id).Scan(
		&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *ProductRepo) CreateCategory(ctx context.Context, req model.CreateCategoryRequest) (*model.ProductCategory, error) {
	var id int
	err := r.db.QueryRow(ctx,
		`INSERT INTO product_categories (name, description) VALUES ($1, $2) RETURNING id`,
		req.Name, req.Description).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create category: %w", err)
	}
	return r.FindCategoryByID(ctx, id)
}

func (r *ProductRepo) UpdateCategory(ctx context.Context, id int, req model.CreateCategoryRequest) (*model.ProductCategory, error) {
	_, err := r.db.Exec(ctx,
		`UPDATE product_categories SET name = $1, description = $2, updated_at = NOW() WHERE id = $3`,
		req.Name, req.Description, id)
	if err != nil {
		return nil, err
	}
	return r.FindCategoryByID(ctx, id)
}

func (r *ProductRepo) DeleteCategory(ctx context.Context, id int) error {
	_, err := r.db.Exec(ctx, `DELETE FROM product_categories WHERE id = $1`, id)
	return err
}

// ---- Units ----

func (r *ProductRepo) ListUnits(ctx context.Context, page, perPage int, q string) ([]model.Unit, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM units
		 WHERE ($1 = '' OR name ILIKE '%' || $1 || '%' OR abbreviation ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT id, name, abbreviation, created_at, updated_at FROM units
		 WHERE ($1 = '' OR name ILIKE '%' || $1 || '%' OR abbreviation ILIKE '%' || $1 || '%')
		 ORDER BY id LIMIT $2 OFFSET $3`,
		q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var units []model.Unit
	for rows.Next() {
		var u model.Unit
		if err := rows.Scan(&u.ID, &u.Name, &u.Abbreviation, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, err
		}
		units = append(units, u)
	}
	return units, total, nil
}

func (r *ProductRepo) FindUnitByID(ctx context.Context, id int) (*model.Unit, error) {
	u := &model.Unit{}
	err := r.db.QueryRow(ctx,
		`SELECT id, name, abbreviation, created_at, updated_at FROM units WHERE id = $1`, id).Scan(
		&u.ID, &u.Name, &u.Abbreviation, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (r *ProductRepo) CreateUnit(ctx context.Context, req model.CreateUnitRequest) (*model.Unit, error) {
	var id int
	err := r.db.QueryRow(ctx,
		`INSERT INTO units (name, abbreviation) VALUES ($1, $2) RETURNING id`,
		req.Name, req.Abbreviation).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create unit: %w", err)
	}
	return r.FindUnitByID(ctx, id)
}

func (r *ProductRepo) UpdateUnit(ctx context.Context, id int, req model.CreateUnitRequest) (*model.Unit, error) {
	_, err := r.db.Exec(ctx,
		`UPDATE units SET name = $1, abbreviation = $2, updated_at = NOW() WHERE id = $3`,
		req.Name, req.Abbreviation, id)
	if err != nil {
		return nil, err
	}
	return r.FindUnitByID(ctx, id)
}

func (r *ProductRepo) DeleteUnit(ctx context.Context, id int) error {
	_, err := r.db.Exec(ctx, `DELETE FROM units WHERE id = $1`, id)
	return err
}

func normalizeProductHPP(purchaseCost, overheadCost, marginPercent, cost, price float64) (float64, float64, float64, float64, float64) {
	hpp := cost
	if purchaseCost > 0 || overheadCost > 0 {
		hpp = roundMoney(purchaseCost + overheadCost)
	}
	sell := price
	if marginPercent > 0 {
		sell = roundMoney(hpp * (1 + marginPercent/100))
	}
	return purchaseCost, overheadCost, marginPercent, hpp, sell
}

// ---- Products ----

func (r *ProductRepo) ListProducts(ctx context.Context, page, perPage int, q string) ([]model.Product, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM products p
		 WHERE ($1 = '' OR p.code ILIKE '%' || $1 || '%' OR p.name ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT p.id, p.code, p.name, p.description, p.category_id, COALESCE(c.name, ''), p.unit_id, COALESCE(u.name, ''),
		        p.price, p.cost, COALESCE(p.purchase_cost,0), COALESCE(p.overhead_cost,0), COALESCE(p.margin_percent,0),
		        p.min_stock, p.is_active, p.created_at, p.updated_at
		 FROM products p
		 LEFT JOIN product_categories c ON p.category_id = c.id
		 LEFT JOIN units u ON p.unit_id = u.id
		 WHERE ($1 = '' OR p.code ILIKE '%' || $1 || '%' OR p.name ILIKE '%' || $1 || '%')
		 ORDER BY p.id LIMIT $2 OFFSET $3`, q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var products []model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Description, &p.CategoryID, &p.CategoryName,
			&p.UnitID, &p.UnitName, &p.Price, &p.Cost, &p.PurchaseCost, &p.OverheadCost, &p.MarginPercent,
			&p.MinStock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, err
		}
		products = append(products, p)
	}
	return products, total, nil
}

func (r *ProductRepo) FindProductByID(ctx context.Context, id int) (*model.Product, error) {
	p := &model.Product{}
	err := r.db.QueryRow(ctx,
		`SELECT p.id, p.code, p.name, p.description, p.category_id, COALESCE(c.name, ''), p.unit_id, COALESCE(u.name, ''),
		        p.price, p.cost, COALESCE(p.purchase_cost,0), COALESCE(p.overhead_cost,0), COALESCE(p.margin_percent,0),
		        p.min_stock, p.is_active, p.created_at, p.updated_at
		 FROM products p
		 LEFT JOIN product_categories c ON p.category_id = c.id
		 LEFT JOIN units u ON p.unit_id = u.id
		 WHERE p.id = $1`, id).Scan(
		&p.ID, &p.Code, &p.Name, &p.Description, &p.CategoryID, &p.CategoryName,
		&p.UnitID, &p.UnitName, &p.Price, &p.Cost, &p.PurchaseCost, &p.OverheadCost, &p.MarginPercent,
		&p.MinStock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *ProductRepo) CreateProduct(ctx context.Context, req model.CreateProductRequest) (*model.Product, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	purchaseCost, overheadCost, marginPercent, hpp, sell := normalizeProductHPP(req.PurchaseCost, req.OverheadCost, req.MarginPercent, req.Cost, req.Price)
	if sell == 0 && req.Price > 0 {
		sell = req.Price
	}
	if hpp == 0 && req.Cost > 0 {
		hpp = req.Cost
	}
	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO products (code, name, description, category_id, unit_id, price, cost, purchase_cost, overhead_cost, margin_percent, min_stock)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		req.Code, req.Name, req.Description, req.CategoryID, req.UnitID, sell, hpp, purchaseCost, overheadCost, marginPercent, req.MinStock).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create product: %w", err)
	}

	// Initialize inventory records for every warehouse
	if _, err = tx.Exec(ctx,
		`INSERT INTO inventory (product_id, warehouse_id, quantity)
		 SELECT $1, w.id, 0 FROM warehouses w
		 ON CONFLICT (product_id, warehouse_id) DO NOTHING`, id); err != nil {
		return nil, fmt.Errorf("failed to init inventory: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindProductByID(ctx, id)
}

func (r *ProductRepo) UpdateProduct(ctx context.Context, id int, req model.UpdateProductRequest) (*model.Product, error) {
	current, err := r.FindProductByID(ctx, id)
	if err != nil {
		return nil, err
	}

	name := current.Name
	if req.Name != "" {
		name = req.Name
	}
	description := current.Description
	if req.Description != "" {
		description = req.Description
	}
	categoryID := current.CategoryID
	if req.CategoryID != nil {
		categoryID = req.CategoryID
	}
	unitID := current.UnitID
	if req.UnitID != nil {
		unitID = req.UnitID
	}
	isActive := current.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	minStock := current.MinStock
	if req.MinStock != nil {
		minStock = *req.MinStock
	}

	purchaseCost := current.PurchaseCost
	if req.PurchaseCost != nil {
		purchaseCost = *req.PurchaseCost
	}
	overheadCost := current.OverheadCost
	if req.OverheadCost != nil {
		overheadCost = *req.OverheadCost
	}
	marginPercent := current.MarginPercent
	if req.MarginPercent != nil {
		marginPercent = *req.MarginPercent
	}
	hpp := current.Cost
	if req.Cost != nil {
		hpp = *req.Cost
	}
	sell := current.Price
	if req.Price != nil {
		sell = *req.Price
	}

	// Recalculate HPP from components when components are provided.
	if req.PurchaseCost != nil || req.OverheadCost != nil || req.MarginPercent != nil || req.Cost != nil || req.Price != nil {
		_, _, _, hppCalc, sellCalc := normalizeProductHPP(purchaseCost, overheadCost, marginPercent, hpp, sell)
		if req.PurchaseCost != nil || req.OverheadCost != nil {
			hpp = hppCalc
		}
		if req.MarginPercent != nil {
			sell = sellCalc
		}
		// Explicit cost/price overrides win.
		if req.Cost != nil {
			hpp = *req.Cost
		}
		if req.Price != nil {
			sell = *req.Price
		}
	}

	_, err = r.db.Exec(ctx,
		`UPDATE products
		 SET name=$1, description=$2, category_id=$3, unit_id=$4, price=$5, cost=$6,
		     purchase_cost=$7, overhead_cost=$8, margin_percent=$9, min_stock=$10, is_active=$11, updated_at=NOW()
		 WHERE id=$12`,
		name, description, categoryID, unitID, sell, hpp, purchaseCost, overheadCost, marginPercent, minStock, isActive, id)
	if err != nil {
		return nil, err
	}
	return r.FindProductByID(ctx, id)
}

func (r *ProductRepo) DeleteProduct(ctx context.Context, id int) error {
	// Cek apakah produk sudah memiliki transaksi
	type txCheck struct {
		table string
		col   string
	}
	checks := []txCheck{
		{"purchase_order_items", "product_id"},
		{"sales_order_items", "product_id"},
		{"goods_receipt_items", "product_id"},
		{"stock_movements", "product_id"},
	}
	for _, c := range checks {
		var count int
		err := r.db.QueryRow(ctx,
			`SELECT COUNT(*) FROM `+c.table+` WHERE `+c.col+` = $1`, id).Scan(&count)
		if err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("cannot delete product: it has existing transactions in %s", c.table)
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Hapus inventory awal (qty=0, belum ada transaksi)
	if _, err = tx.Exec(ctx, `DELETE FROM inventory WHERE product_id = $1`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM products WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
