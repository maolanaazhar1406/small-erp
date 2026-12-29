package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type TaxRepo struct {
	db *pgxpool.Pool
}

func NewTaxRepo(db *pgxpool.Pool) *TaxRepo {
	return &TaxRepo{db: db}
}

func roundMoney(val float64) float64 {
	return math.Round(val*100) / 100
}

func calculateTaxTotals(subtotal, taxRate float64) (float64, float64) {
	sub := roundMoney(subtotal)
	tax := roundMoney(sub * taxRate / 100)
	total := roundMoney(sub + tax)
	return tax, total
}

func validateTaxRateFields(code, name, taxType string, rate float64, effectiveFrom, effectiveTo string) error {
	if strings.TrimSpace(code) == "" {
		return fmt.Errorf("code is required")
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required")
	}
	if taxType != "both" && taxType != "purchase" && taxType != "sales" {
		return fmt.Errorf("tax_type must be 'both', 'purchase', or 'sales'")
	}
	if rate < 0 || rate > 100 {
		return fmt.Errorf("rate must be between 0 and 100")
	}
	fromDate, err := time.Parse("2006-01-02", effectiveFrom)
	if err != nil {
		return fmt.Errorf("effective_from must be a valid YYYY-MM-DD date")
	}
	if strings.TrimSpace(effectiveTo) != "" {
		toDate, err := time.Parse("2006-01-02", effectiveTo)
		if err != nil {
			return fmt.Errorf("effective_to must be a valid YYYY-MM-DD date")
		}
		if toDate.Before(fromDate) {
			return fmt.Errorf("effective_to cannot be before effective_from")
		}
	}
	return nil
}

// resolveTaxForOrder selects either the explicitly requested tax rate or the active
// default tax rate effective on orderDate for the given scope ("purchase" or "sales").
func resolveTaxForOrder(ctx context.Context, tx pgx.Tx, taxID *int, orderDate, scope string) (*int, float64, error) {
	if taxID != nil && *taxID > 0 {
		var rate float64
		var tType string
		var active bool
		err := tx.QueryRow(ctx,
			`SELECT rate, tax_type, is_active FROM tax_rates WHERE id = $1`, *taxID).
			Scan(&rate, &tType, &active)
		if err != nil {
			return nil, 0, fmt.Errorf("tax rate not found")
		}
		if !active {
			return nil, 0, fmt.Errorf("selected tax rate is inactive")
		}
		if tType != "both" && tType != scope {
			return nil, 0, fmt.Errorf("selected tax rate is not valid for %s", scope)
		}
		return taxID, rate, nil
	}

	var id int
	var rate float64
	err := tx.QueryRow(ctx,
		`SELECT id, rate FROM tax_rates
		 WHERE is_active = TRUE
		   AND is_default = TRUE
		   AND tax_type IN ('both', $1)
		   AND effective_from <= $2::date
		   AND (effective_to IS NULL OR effective_to >= $2::date)
		 ORDER BY effective_from DESC, id DESC
		 LIMIT 1`, scope, orderDate).Scan(&id, &rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return &id, rate, nil
}

func (r *TaxRepo) List(ctx context.Context, page, perPage int, q, taxType, activeDate string) ([]model.TaxRate, int, error) {
	where := []string{
		"($1 = '' OR code ILIKE '%' || $1 || '%' OR name ILIKE '%' || $1 || '%')",
		"($2 = '' OR tax_type = 'both' OR tax_type = $2)",
		"($3 = '' OR (is_active = TRUE AND effective_from <= $3::date AND (effective_to IS NULL OR effective_to >= $3::date)))",
	}
	clause := "WHERE " + strings.Join(where, " AND ")

	var total int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tax_rates `+clause, q, taxType, activeDate).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT id, code, name, tax_type, rate, effective_from::text, COALESCE(effective_to::text, ''),
		        is_default, is_active, created_at, updated_at
		 FROM tax_rates `+clause+`
		 ORDER BY is_default DESC, effective_from DESC, id DESC
		 LIMIT $4 OFFSET $5`,
		q, taxType, activeDate, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var taxes []model.TaxRate
	for rows.Next() {
		var t model.TaxRate
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.TaxType, &t.Rate, &t.EffectiveFrom,
			&t.EffectiveTo, &t.IsDefault, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, 0, err
		}
		taxes = append(taxes, t)
	}
	return taxes, total, nil
}

func (r *TaxRepo) FindByID(ctx context.Context, id int) (*model.TaxRate, error) {
	t := &model.TaxRate{}
	err := r.db.QueryRow(ctx,
		`SELECT id, code, name, tax_type, rate, effective_from::text, COALESCE(effective_to::text, ''),
		        is_default, is_active, created_at, updated_at
		 FROM tax_rates WHERE id = $1`, id).Scan(
		&t.ID, &t.Code, &t.Name, &t.TaxType, &t.Rate, &t.EffectiveFrom,
		&t.EffectiveTo, &t.IsDefault, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (r *TaxRepo) Create(ctx context.Context, req model.CreateTaxRateRequest) (*model.TaxRate, error) {
	taxType := strings.TrimSpace(req.TaxType)
	if taxType == "" {
		taxType = "both"
	}
	if err := validateTaxRateFields(req.Code, req.Name, taxType, req.Rate, req.EffectiveFrom, req.EffectiveTo); err != nil {
		return nil, err
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if req.IsDefault {
		if _, err = tx.Exec(ctx, `UPDATE tax_rates SET is_default = FALSE WHERE is_default = TRUE`); err != nil {
			return nil, err
		}
	}

	var effectiveTo interface{} = nil
	if strings.TrimSpace(req.EffectiveTo) != "" {
		effectiveTo = strings.TrimSpace(req.EffectiveTo)
	}

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO tax_rates (code, name, tax_type, rate, effective_from, effective_to, is_default, is_active)
		 VALUES ($1, $2, $3, $4, $5::date, $6::date, $7, $8) RETURNING id`,
		strings.TrimSpace(req.Code), strings.TrimSpace(req.Name), taxType, req.Rate,
		strings.TrimSpace(req.EffectiveFrom), effectiveTo, req.IsDefault, isActive).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("tax code '%s' already exists", strings.TrimSpace(req.Code))
		}
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *TaxRepo) Update(ctx context.Context, id int, req model.UpdateTaxRateRequest) (*model.TaxRate, error) {
	current, err := r.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("tax rate not found")
	}

	code := current.Code
	if strings.TrimSpace(req.Code) != "" {
		code = strings.TrimSpace(req.Code)
	}
	name := current.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}
	taxType := current.TaxType
	if strings.TrimSpace(req.TaxType) != "" {
		taxType = strings.TrimSpace(req.TaxType)
	}
	rate := current.Rate
	if req.Rate != nil {
		rate = *req.Rate
	}
	effectiveFrom := current.EffectiveFrom
	if strings.TrimSpace(req.EffectiveFrom) != "" {
		effectiveFrom = strings.TrimSpace(req.EffectiveFrom)
	}
	effectiveTo := current.EffectiveTo
	if req.EffectiveTo != nil {
		effectiveTo = strings.TrimSpace(*req.EffectiveTo)
	}
	isDefault := current.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	isActive := current.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	if err := validateTaxRateFields(code, name, taxType, rate, effectiveFrom, effectiveTo); err != nil {
		return nil, err
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if isDefault {
		if _, err = tx.Exec(ctx, `UPDATE tax_rates SET is_default = FALSE WHERE id <> $1 AND is_default = TRUE`, id); err != nil {
			return nil, err
		}
	}

	var effToVal interface{} = nil
	if effectiveTo != "" {
		effToVal = effectiveTo
	}

	_, err = tx.Exec(ctx,
		`UPDATE tax_rates
		 SET code = $1, name = $2, tax_type = $3, rate = $4, effective_from = $5::date,
		     effective_to = $6::date, is_default = $7, is_active = $8, updated_at = NOW()
		 WHERE id = $9`,
		code, name, taxType, rate, effectiveFrom, effToVal, isDefault, isActive, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("tax code '%s' already exists", code)
		}
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *TaxRepo) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM tax_rates WHERE id = $1`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return fmt.Errorf("cannot delete tax rate with existing transactions")
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("tax rate not found")
	}
	return nil
}
