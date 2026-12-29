package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type WarehouseRepo struct {
	db *pgxpool.Pool
}

func NewWarehouseRepo(db *pgxpool.Pool) *WarehouseRepo {
	return &WarehouseRepo{db: db}
}

func (r *WarehouseRepo) List(ctx context.Context, page, perPage int, q string) ([]model.Warehouse, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM warehouses
		 WHERE ($1 = '' OR code ILIKE '%' || $1 || '%' OR name ILIKE '%' || $1 || '%' OR COALESCE(address, '') ILIKE '%' || $1 || '%')`,
		q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT id, code, name, COALESCE(address, ''), COALESCE(description, ''), is_active, created_at, updated_at
		 FROM warehouses
		 WHERE ($1 = '' OR code ILIKE '%' || $1 || '%' OR name ILIKE '%' || $1 || '%' OR COALESCE(address, '') ILIKE '%' || $1 || '%')
		 ORDER BY name LIMIT $2 OFFSET $3`,
		q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var warehouses []model.Warehouse
	for rows.Next() {
		var w model.Warehouse
		if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.Address, &w.Description, &w.IsActive, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, 0, err
		}
		warehouses = append(warehouses, w)
	}
	return warehouses, total, nil
}

func (r *WarehouseRepo) FindByID(ctx context.Context, id int) (*model.Warehouse, error) {
	w := &model.Warehouse{}
	err := r.db.QueryRow(ctx,
		`SELECT id, code, name, COALESCE(address, ''), COALESCE(description, ''), is_active, created_at, updated_at
		 FROM warehouses WHERE id = $1`, id).Scan(
		&w.ID, &w.Code, &w.Name, &w.Address, &w.Description, &w.IsActive, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (r *WarehouseRepo) Create(ctx context.Context, req model.CreateWarehouseRequest) (*model.Warehouse, error) {
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	var id int
	err := r.db.QueryRow(ctx,
		`INSERT INTO warehouses (code, name, address, description)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		code, name, strings.TrimSpace(req.Address), strings.TrimSpace(req.Description)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("warehouse code '%s' already exists", code)
		}
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *WarehouseRepo) Update(ctx context.Context, id int, req model.UpdateWarehouseRequest) (*model.Warehouse, error) {
	query := `UPDATE warehouses SET updated_at = NOW()`
	args := []interface{}{}
	argIdx := 1

	if strings.TrimSpace(req.Code) != "" {
		query += fmt.Sprintf(", code = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Code))
		argIdx++
	}
	if strings.TrimSpace(req.Name) != "" {
		query += fmt.Sprintf(", name = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Name))
		argIdx++
	}
	if req.Address != "" {
		query += fmt.Sprintf(", address = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Address))
		argIdx++
	}
	if req.Description != "" {
		query += fmt.Sprintf(", description = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Description))
		argIdx++
	}
	if req.IsActive != nil {
		query += fmt.Sprintf(", is_active = $%d", argIdx)
		args = append(args, *req.IsActive)
		argIdx++
	}

	query += fmt.Sprintf(" WHERE id = $%d", argIdx)
	args = append(args, id)

	tag, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("warehouse code '%s' already exists", strings.TrimSpace(req.Code))
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("warehouse not found")
	}
	return r.FindByID(ctx, id)
}

func (r *WarehouseRepo) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM warehouses WHERE id = $1`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return fmt.Errorf("cannot delete warehouse with existing transactions")
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("warehouse not found")
	}
	return nil
}
