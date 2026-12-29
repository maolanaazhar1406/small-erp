package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type FinanceRepo struct {
	db *pgxpool.Pool
}

func NewFinanceRepo(db *pgxpool.Pool) *FinanceRepo {
	return &FinanceRepo{db: db}
}

// ---- Chart of Accounts ----

func (r *FinanceRepo) ListAccounts(ctx context.Context) ([]model.ChartOfAccount, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, code, name, account_type, parent_id, is_active, created_at, updated_at
		 FROM chart_of_accounts ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []model.ChartOfAccount
	for rows.Next() {
		var a model.ChartOfAccount
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.AccountType, &a.ParentID, &a.IsActive, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, nil
}

func (r *FinanceRepo) FindAccountByID(ctx context.Context, id int) (*model.ChartOfAccount, error) {
	a := &model.ChartOfAccount{}
	err := r.db.QueryRow(ctx,
		`SELECT id, code, name, account_type, parent_id, is_active, created_at, updated_at
		 FROM chart_of_accounts WHERE id = $1`, id).Scan(
		&a.ID, &a.Code, &a.Name, &a.AccountType, &a.ParentID, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (r *FinanceRepo) CreateAccount(ctx context.Context, req model.CreateAccountRequest) (*model.ChartOfAccount, error) {
	var id int
	err := r.db.QueryRow(ctx,
		`INSERT INTO chart_of_accounts (code, name, account_type, parent_id) VALUES ($1, $2, $3, $4) RETURNING id`,
		req.Code, req.Name, req.AccountType, req.ParentID).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create account: %w", err)
	}
	return r.FindAccountByID(ctx, id)
}

func (r *FinanceRepo) UpdateAccount(ctx context.Context, id int, req model.UpdateAccountRequest) (*model.ChartOfAccount, error) {
	query := `UPDATE chart_of_accounts SET updated_at = NOW()`
	args := []interface{}{}
	argIdx := 1

	if req.Name != "" {
		query += fmt.Sprintf(", name = $%d", argIdx)
		args = append(args, req.Name)
		argIdx++
	}
	if req.IsActive != nil {
		query += fmt.Sprintf(", is_active = $%d", argIdx)
		args = append(args, *req.IsActive)
		argIdx++
	}

	query += fmt.Sprintf(" WHERE id = $%d", argIdx)
	args = append(args, id)

	_, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return r.FindAccountByID(ctx, id)
}

// ---- Journal Entries ----

func (r *FinanceRepo) generateJENumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM journal_entries`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("JE-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *FinanceRepo) ListJournalEntries(ctx context.Context, page, perPage int, q string) ([]model.JournalEntry, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM journal_entries
		 WHERE ($1 = '' OR entry_number ILIKE '%' || $1 || '%' OR COALESCE(description, '') ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT id, entry_number, entry_date, COALESCE(description, ''), COALESCE(reference_type, ''),
		        COALESCE(reference_id, 0), COALESCE(created_by, 0), created_at
		 FROM journal_entries
		 WHERE ($1 = '' OR entry_number ILIKE '%' || $1 || '%' OR COALESCE(description, '') ILIKE '%' || $1 || '%')
		 ORDER BY id DESC LIMIT $2 OFFSET $3`, q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var entries []model.JournalEntry
	for rows.Next() {
		var e model.JournalEntry
		var entryDate time.Time
		if err := rows.Scan(&e.ID, &e.EntryNumber, &entryDate, &e.Description,
			&e.ReferenceType, &e.ReferenceID, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		e.EntryDate = entryDate.Format("2006-01-02")
		entries = append(entries, e)
	}
	return entries, total, nil
}

func (r *FinanceRepo) FindJournalEntryByID(ctx context.Context, id int) (*model.JournalEntry, error) {
	e := &model.JournalEntry{}
	var entryDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT id, entry_number, entry_date, COALESCE(description, ''), COALESCE(reference_type, ''),
		        COALESCE(reference_id, 0), COALESCE(created_by, 0), created_at
		 FROM journal_entries WHERE id = $1`, id).Scan(
		&e.ID, &e.EntryNumber, &entryDate, &e.Description,
		&e.ReferenceType, &e.ReferenceID, &e.CreatedBy, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	e.EntryDate = entryDate.Format("2006-01-02")

	rows, err := r.db.Query(ctx,
		`SELECT jel.id, jel.journal_entry_id, jel.account_id, coa.code, coa.name, jel.debit, jel.credit, COALESCE(jel.description, '')
		 FROM journal_entry_lines jel JOIN chart_of_accounts coa ON jel.account_id = coa.id
		 WHERE jel.journal_entry_id = $1 ORDER BY jel.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var l model.JournalEntryLine
		if err := rows.Scan(&l.ID, &l.JournalEntryID, &l.AccountID, &l.AccountCode, &l.AccountName,
			&l.Debit, &l.Credit, &l.Description); err != nil {
			return nil, err
		}
		e.Lines = append(e.Lines, l)
	}
	return e, nil
}

func (r *FinanceRepo) CreateJournalEntry(ctx context.Context, req model.CreateJournalEntryRequest, userID int) (*model.JournalEntry, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Validate: total debits must equal total credits
	var totalDebit, totalCredit float64
	for _, line := range req.Lines {
		totalDebit += line.Debit
		totalCredit += line.Credit
	}
	if fmt.Sprintf("%.2f", totalDebit) != fmt.Sprintf("%.2f", totalCredit) {
		return nil, fmt.Errorf("journal entry is unbalanced: debits (%.2f) != credits (%.2f)", totalDebit, totalCredit)
	}

	jeNumber, err := r.generateJENumber(ctx)
	if err != nil {
		return nil, err
	}

	var jeID int
	err = tx.QueryRow(ctx,
		`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		jeNumber, req.EntryDate, req.Description, req.ReferenceType, req.ReferenceID, userID).Scan(&jeID)
	if err != nil {
		return nil, fmt.Errorf("failed to create journal entry: %w", err)
	}

	for _, line := range req.Lines {
		_, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description)
			 VALUES ($1, $2, $3, $4, $5)`,
			jeID, line.AccountID, line.Debit, line.Credit, line.Description)
		if err != nil {
			return nil, fmt.Errorf("failed to create JE line: %w", err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindJournalEntryByID(ctx, jeID)
}

// ---- Opening Balance ----

func (r *FinanceRepo) generateOBNumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) + 1 FROM journal_entries WHERE reference_type = 'opening_balance'`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("OB-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *FinanceRepo) CreateOpeningBalance(ctx context.Context, req model.CreateOpeningBalanceRequest, userID int) (*model.OpeningBalanceResponse, error) {
	if len(req.Lines) == 0 {
		return nil, fmt.Errorf("minimal 1 baris diperlukan")
	}
	if req.EntryDate == "" {
		return nil, fmt.Errorf("tanggal wajib diisi")
	}

	var totalDebit, totalCredit float64
	for _, l := range req.Lines {
		if l.Debit < 0 || l.Credit < 0 {
			return nil, fmt.Errorf("nilai debit/kredit tidak boleh negatif")
		}
		if l.Debit > 0 && l.Credit > 0 {
			return nil, fmt.Errorf("setiap baris hanya boleh memiliki debit ATAU kredit, bukan keduanya")
		}
		totalDebit += l.Debit
		totalCredit += l.Credit
	}
	if fmt.Sprintf("%.2f", totalDebit) != fmt.Sprintf("%.2f", totalCredit) {
		return nil, fmt.Errorf("saldo awal tidak seimbang: total debit (%.2f) != total kredit (%.2f)", totalDebit, totalCredit)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	obNumber, err := r.generateOBNumber(ctx)
	if err != nil {
		return nil, err
	}

	desc := req.Description
	if desc == "" {
		desc = "Opening balance / Saldo awal"
	}

	var jeID int
	err = tx.QueryRow(ctx,
		`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, created_by)
		 VALUES ($1, $2, $3, 'opening_balance', $4) RETURNING id`,
		obNumber, req.EntryDate, desc, userID).Scan(&jeID)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat jurnal saldo awal: %w", err)
	}

	for _, l := range req.Lines {
		_, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description)
			 VALUES ($1, $2, $3, $4, 'Saldo awal')`,
			jeID, l.AccountID, l.Debit, l.Credit)
		if err != nil {
			return nil, fmt.Errorf("gagal menyimpan baris jurnal: %w", err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}

	je, err := r.FindJournalEntryByID(ctx, jeID)
	if err != nil {
		return nil, err
	}

	return &model.OpeningBalanceResponse{
		ID:          je.ID,
		EntryNumber: je.EntryNumber,
		EntryDate:   je.EntryDate,
		Description: je.Description,
		Lines:       je.Lines,
		TotalDebit:  totalDebit,
		TotalCredit: totalCredit,
		IsBalanced:  true,
		CreatedAt:   je.CreatedAt.Format(time.RFC3339),
	}, nil
}

func (r *FinanceRepo) ListOpeningBalances(ctx context.Context, page, perPage int) ([]model.OpeningBalanceSummary, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM journal_entries WHERE reference_type = 'opening_balance'`).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT je.id, je.entry_number, je.entry_date::text, COALESCE(je.description,''),
		        COALESCE(SUM(jel.debit),0), COALESCE(SUM(jel.credit),0), COUNT(jel.id)
		 FROM journal_entries je
		 LEFT JOIN journal_entry_lines jel ON je.id = jel.journal_entry_id
		 WHERE je.reference_type = 'opening_balance'
		 GROUP BY je.id, je.entry_number, je.entry_date, je.description
		 ORDER BY je.id DESC LIMIT $1 OFFSET $2`, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []model.OpeningBalanceSummary
	for rows.Next() {
		var s model.OpeningBalanceSummary
		if err := rows.Scan(&s.ID, &s.EntryNumber, &s.EntryDate, &s.Description,
			&s.TotalDebit, &s.TotalCredit, &s.LineCount); err != nil {
			return nil, 0, err
		}
		s.IsBalanced = fmt.Sprintf("%.2f", s.TotalDebit) == fmt.Sprintf("%.2f", s.TotalCredit)
		list = append(list, s)
	}
	return list, total, nil
}

// ---- Accounts Payable ----

func (r *FinanceRepo) ListAP(ctx context.Context, page, perPage int, q string) ([]model.AccountPayable, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM accounts_payable ap
		 JOIN suppliers s ON ap.supplier_id = s.id
		 LEFT JOIN purchase_orders po ON ap.po_id = po.id
		 WHERE ($1 = '' OR s.name ILIKE '%' || $1 || '%' OR COALESCE(po.po_number, '') ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT ap.id, ap.supplier_id, s.name, ap.po_id, COALESCE(po.po_number, '') as po_number,
		        ap.amount, ap.paid_amount, ap.status, COALESCE(ap.due_date::text, ''), ap.created_at, ap.updated_at
		 FROM accounts_payable ap
		 JOIN suppliers s ON ap.supplier_id = s.id
		 LEFT JOIN purchase_orders po ON ap.po_id = po.id
		 WHERE ($1 = '' OR s.name ILIKE '%' || $1 || '%' OR COALESCE(po.po_number, '') ILIKE '%' || $1 || '%')
		 ORDER BY ap.id DESC LIMIT $2 OFFSET $3`, q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var aps []model.AccountPayable
	for rows.Next() {
		var a model.AccountPayable
		if err := rows.Scan(&a.ID, &a.SupplierID, &a.SupplierName, &a.POID, &a.PONumber,
			&a.Amount, &a.PaidAmount, &a.Status, &a.DueDate, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, 0, err
		}
		aps = append(aps, a)
	}
	return aps, total, nil
}

// ---- Accounts Receivable ----

func (r *FinanceRepo) ListAR(ctx context.Context, page, perPage int, q string) ([]model.AccountReceivable, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM accounts_receivable ar
		 JOIN customers c ON ar.customer_id = c.id
		 LEFT JOIN sales_orders so ON ar.so_id = so.id
		 WHERE ($1 = '' OR c.name ILIKE '%' || $1 || '%' OR COALESCE(so.so_number, '') ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT ar.id, ar.customer_id, c.name, ar.so_id, COALESCE(so.so_number, '') as so_number,
		        ar.amount, ar.paid_amount, ar.status, COALESCE(ar.due_date::text, ''), ar.created_at, ar.updated_at
		 FROM accounts_receivable ar
		 JOIN customers c ON ar.customer_id = c.id
		 LEFT JOIN sales_orders so ON ar.so_id = so.id
		 WHERE ($1 = '' OR c.name ILIKE '%' || $1 || '%' OR COALESCE(so.so_number, '') ILIKE '%' || $1 || '%')
		 ORDER BY ar.id DESC LIMIT $2 OFFSET $3`, q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var ars []model.AccountReceivable
	for rows.Next() {
		var a model.AccountReceivable
		if err := rows.Scan(&a.ID, &a.CustomerID, &a.CustomerName, &a.SOID, &a.SONumber,
			&a.Amount, &a.PaidAmount, &a.Status, &a.DueDate, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, 0, err
		}
		ars = append(ars, a)
	}
	return ars, total, nil
}

// ---- Payments ----

func (r *FinanceRepo) generatePaymentNumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM payments`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("PMT-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *FinanceRepo) ListPayments(ctx context.Context, page, perPage int, q string) ([]model.Payment, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM payments p
		 LEFT JOIN purchase_orders po ON p.reference_id = po.id AND p.payment_type = 'payable'
		 LEFT JOIN sales_orders so ON p.reference_id = so.id AND p.payment_type = 'receivable'
		 WHERE ($1 = '' OR p.payment_number ILIKE '%' || $1 || '%' OR p.payment_type ILIKE '%' || $1 || '%'
		        OR COALESCE(po.po_number, so.so_number, '') ILIKE '%' || $1 || '%')`, q).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT p.id, p.payment_number, p.payment_type, p.reference_id, COALESCE(po.po_number, so.so_number, '') AS number,
		        p.account_id, COALESCE(coa.code, ''), COALESCE(coa.name, ''),
		        p.amount, p.payment_date, p.payment_method,
		        COALESCE(p.notes, ''), COALESCE(p.created_by, 0), p.created_at
		 FROM payments p
		 LEFT JOIN purchase_orders po ON p.reference_id = po.id AND p.payment_type = 'payable'
		 LEFT JOIN sales_orders so ON p.reference_id = so.id AND p.payment_type = 'receivable'
		 LEFT JOIN chart_of_accounts coa ON p.account_id = coa.id
		 WHERE ($1 = '' OR p.payment_number ILIKE '%' || $1 || '%' OR p.payment_type ILIKE '%' || $1 || '%'
		        OR COALESCE(po.po_number, so.so_number, '') ILIKE '%' || $1 || '%')
		 ORDER BY p.id DESC LIMIT $2 OFFSET $3`, q, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var payments []model.Payment
	for rows.Next() {
		var p model.Payment
		var paymentDate time.Time
		if err := rows.Scan(&p.ID, &p.PaymentNumber, &p.PaymentType, &p.ReferenceID, &p.ReferenceNumber,
			&p.AccountID, &p.AccountCode, &p.AccountName, &p.Amount,
			&paymentDate, &p.PaymentMethod, &p.Notes, &p.CreatedBy, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		p.PaymentDate = paymentDate.Format("2006-01-02")
		payments = append(payments, p)
	}
	return payments, total, nil
}

func (r *FinanceRepo) FindPaymentByID(ctx context.Context, id int) (*model.Payment, error) {
	p := &model.Payment{}
	var paymentDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT p.id, p.payment_number, p.payment_type, p.reference_id, COALESCE(po.po_number, so.so_number, '') AS number,
		        p.account_id, COALESCE(coa.code, ''), COALESCE(coa.name, ''),
		        p.amount, p.payment_date, p.payment_method,
		        COALESCE(p.notes, ''), COALESCE(p.created_by, 0), p.created_at
		 FROM payments p
		 LEFT JOIN purchase_orders po ON p.reference_id = po.id AND p.payment_type = 'payable'
		 LEFT JOIN sales_orders so ON p.reference_id = so.id AND p.payment_type = 'receivable'
		 LEFT JOIN chart_of_accounts coa ON p.account_id = coa.id
		 WHERE p.id = $1`, id).Scan(
		&p.ID, &p.PaymentNumber, &p.PaymentType, &p.ReferenceID, &p.ReferenceNumber,
		&p.AccountID, &p.AccountCode, &p.AccountName, &p.Amount,
		&paymentDate, &p.PaymentMethod, &p.Notes, &p.CreatedBy, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	p.PaymentDate = paymentDate.Format("2006-01-02")
	return p, nil
}

func validatePaymentAccount(accountType string, isActive bool) error {
	if !isActive {
		return fmt.Errorf("selected payment account is inactive")
	}
	if accountType != "asset" {
		return fmt.Errorf("payment account must be an asset account (cash or bank)")
	}
	return nil
}

func resolvePaymentAccount(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}, accountID *int, paymentMethod string) (int, string, error) {
	if accountID != nil && *accountID > 0 {
		var name, accType string
		var active bool
		err := db.QueryRow(ctx,
			`SELECT name, account_type, is_active FROM chart_of_accounts WHERE id = $1`, *accountID).
			Scan(&name, &accType, &active)
		if err != nil {
			return 0, "", fmt.Errorf("payment account not found")
		}
		if err := validatePaymentAccount(accType, active); err != nil {
			return 0, "", err
		}
		return *accountID, name, nil
	}

	// Fallback when account_id is omitted: cash -> 1100, non-cash -> first active bank (1110..1199) or 1100
	var id int
	var name string
	if paymentMethod != "cash" {
		err := db.QueryRow(ctx,
			`SELECT id, name FROM chart_of_accounts
			 WHERE account_type = 'asset' AND is_active = TRUE AND code LIKE '11%' AND code <> '1100'
			 ORDER BY code LIMIT 1`).Scan(&id, &name)
		if err == nil {
			return id, name, nil
		}
	}
	if err := db.QueryRow(ctx,
		`SELECT id, name FROM chart_of_accounts WHERE code = '1100'`).Scan(&id, &name); err != nil {
		return 0, "", fmt.Errorf("cash account (1100) not found: %w", err)
	}
	return id, name, nil
}

func (r *FinanceRepo) CreatePayment(ctx context.Context, req model.CreatePaymentRequest, userID int) (*model.Payment, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	paymentAccountID, paymentAccountName, err := resolvePaymentAccount(ctx, tx, req.AccountID, req.PaymentMethod)
	if err != nil {
		return nil, err
	}

	paymentNumber, err := r.generatePaymentNumber(ctx)
	if err != nil {
		return nil, err
	}

	if req.PaymentType == "payable" {
		// Update AP
		var currentPaid, amount float64
		err = tx.QueryRow(ctx, `SELECT amount, paid_amount FROM accounts_payable WHERE id = $1`, req.ReferenceID).Scan(&amount, &currentPaid)
		if err != nil {
			return nil, fmt.Errorf("accounts payable not found: %w", err)
		}

		newPaid := currentPaid + req.Amount
		if newPaid > amount {
			return nil, fmt.Errorf("payment amount (%.2f) exceeds remaining balance (%.2f)", req.Amount, amount-currentPaid)
		}

		status := "partial"
		if fmt.Sprintf("%.2f", newPaid) == fmt.Sprintf("%.2f", amount) {
			status = "paid"
		}

		_, err = tx.Exec(ctx,
			`UPDATE accounts_payable SET paid_amount = $1, status = $2, updated_at = NOW() WHERE id = $3`,
			newPaid, status, req.ReferenceID)
		if err != nil {
			return nil, err
		}

		// Journal entry: Debit AP (2100), Credit Cash (1100)
		var jeID int
		jeNumber := fmt.Sprintf("JE-PMT-%s", paymentNumber)
		err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
			 VALUES ($1, $2, $3, 'payment', 0, $4) RETURNING id`,
			jeNumber, req.PaymentDate, fmt.Sprintf("Payment %s for AP", paymentNumber), userID).Scan(&jeID)
		if err != nil {
			return nil, err
		}

		var apAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '2100'`).Scan(&apAccID); err != nil {
			return nil, err
		}

		_, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, 'AP payment')`, jeID, apAccID, req.Amount)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, $4)`, jeID, paymentAccountID, req.Amount, fmt.Sprintf("Paid via %s", paymentAccountName))
		if err != nil {
			return nil, err
		}

	} else if req.PaymentType == "receivable" {
		// Update AR
		var currentPaid, amount float64
		err = tx.QueryRow(ctx, `SELECT amount, paid_amount FROM accounts_receivable WHERE id = $1`, req.ReferenceID).Scan(&amount, &currentPaid)
		if err != nil {
			return nil, fmt.Errorf("accounts receivable not found: %w", err)
		}

		newPaid := currentPaid + req.Amount
		if newPaid > amount {
			return nil, fmt.Errorf("payment amount (%.2f) exceeds remaining balance (%.2f)", req.Amount, amount-currentPaid)
		}

		status := "partial"
		if fmt.Sprintf("%.2f", newPaid) == fmt.Sprintf("%.2f", amount) {
			status = "paid"
		}

		_, err = tx.Exec(ctx,
			`UPDATE accounts_receivable SET paid_amount = $1, status = $2, updated_at = NOW() WHERE id = $3`,
			newPaid, status, req.ReferenceID)
		if err != nil {
			return nil, err
		}

		// Journal entry: Debit Cash (1100), Credit AR (1200)
		var jeID int
		jeNumber := fmt.Sprintf("JE-PMT-%s", paymentNumber)
		err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
			 VALUES ($1, $2, $3, 'payment', 0, $4) RETURNING id`,
			jeNumber, req.PaymentDate, fmt.Sprintf("Payment %s for AR", paymentNumber), userID).Scan(&jeID)
		if err != nil {
			return nil, err
		}

		var arAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1200'`).Scan(&arAccID); err != nil {
			return nil, err
		}

		_, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, $4)`, jeID, paymentAccountID, req.Amount, fmt.Sprintf("Received via %s", paymentAccountName))
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, 'AR payment')`, jeID, arAccID, req.Amount)
		if err != nil {
			return nil, err
		}

	} else {
		return nil, fmt.Errorf("invalid payment type: must be 'payable' or 'receivable'")
	}

	var pmtID int
	err = tx.QueryRow(ctx,
		`INSERT INTO payments (payment_number, payment_type, reference_id, account_id, amount, payment_date, payment_method, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		paymentNumber, req.PaymentType, req.ReferenceID, paymentAccountID, req.Amount, req.PaymentDate, req.PaymentMethod, req.Notes, userID).Scan(&pmtID)
	if err != nil {
		return nil, fmt.Errorf("failed to create payment: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindPaymentByID(ctx, pmtID)
}

// ---- Return Refunds ----

func validateReturnRefund(returnStatus string, refundableAmount, refundedAmount, amount float64) (float64, string, error) {
	if returnStatus != "approved" {
		return 0, "", fmt.Errorf("return must be approved before processing refund (current status: %s)", returnStatus)
	}
	if amount <= 0 {
		return 0, "", fmt.Errorf("refund amount must be greater than zero")
	}
	remaining := roundMoney(refundableAmount - refundedAmount)
	if remaining <= 0 {
		return 0, "", fmt.Errorf("this return has no remaining refundable balance")
	}
	if amount > remaining {
		return 0, "", fmt.Errorf("refund amount (%.2f) exceeds remaining refundable balance (%.2f)", amount, remaining)
	}
	newRefunded := roundMoney(refundedAmount + amount)
	status := "partial"
	if newRefunded >= refundableAmount {
		status = "paid"
	}
	return newRefunded, status, nil
}

func (r *FinanceRepo) generateRefundNumber(ctx context.Context) (string, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM return_refunds`).Scan(&count)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("RFD-%s-%04d", time.Now().Format("20060102"), count), nil
}

func (r *FinanceRepo) ListReturnRefunds(ctx context.Context, page, perPage int, q, returnType string) ([]model.ReturnRefund, int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM return_refunds rr
		 LEFT JOIN purchase_returns pr ON rr.reference_id = pr.id AND rr.return_type = 'purchase_return'
		 LEFT JOIN sales_returns sr ON rr.reference_id = sr.id AND rr.return_type = 'sales_return'
		 WHERE ($1 = '' OR rr.refund_number ILIKE '%' || $1 || '%'
		        OR COALESCE(pr.pr_number, sr.sr_number, '') ILIKE '%' || $1 || '%')
		   AND ($2 = '' OR rr.return_type = $2)`, q, returnType).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	rows, err := r.db.Query(ctx,
		`SELECT rr.id, rr.refund_number, rr.return_type, rr.reference_id,
		        COALESCE(pr.pr_number, sr.sr_number, '') AS return_number,
		        COALESCE(sup.name, cust.name, '') AS party_name,
		        rr.account_id, COALESCE(coa.code, ''), COALESCE(coa.name, ''),
		        rr.amount, rr.refund_date, rr.refund_method,
		        COALESCE(rr.notes, ''), COALESCE(rr.created_by, 0), rr.created_at
		 FROM return_refunds rr
		 LEFT JOIN purchase_returns pr ON rr.reference_id = pr.id AND rr.return_type = 'purchase_return'
		 LEFT JOIN purchase_orders po ON pr.po_id = po.id
		 LEFT JOIN suppliers sup ON po.supplier_id = sup.id
		 LEFT JOIN sales_returns sr ON rr.reference_id = sr.id AND rr.return_type = 'sales_return'
		 LEFT JOIN sales_orders so ON sr.so_id = so.id
		 LEFT JOIN customers cust ON so.customer_id = cust.id
		 LEFT JOIN chart_of_accounts coa ON rr.account_id = coa.id
		 WHERE ($1 = '' OR rr.refund_number ILIKE '%' || $1 || '%'
		        OR COALESCE(pr.pr_number, sr.sr_number, '') ILIKE '%' || $1 || '%')
		   AND ($2 = '' OR rr.return_type = $2)
		 ORDER BY rr.id DESC LIMIT $3 OFFSET $4`, q, returnType, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []model.ReturnRefund
	for rows.Next() {
		var rr model.ReturnRefund
		var refundDate time.Time
		if err := rows.Scan(&rr.ID, &rr.RefundNumber, &rr.ReturnType, &rr.ReferenceID, &rr.ReferenceNumber,
			&rr.PartyName, &rr.AccountID, &rr.AccountCode, &rr.AccountName,
			&rr.Amount, &refundDate, &rr.RefundMethod, &rr.Notes, &rr.CreatedBy, &rr.CreatedAt); err != nil {
			return nil, 0, err
		}
		rr.RefundDate = refundDate.Format("2006-01-02")
		list = append(list, rr)
	}
	return list, total, nil
}

func (r *FinanceRepo) FindReturnRefundByID(ctx context.Context, id int) (*model.ReturnRefund, error) {
	rr := &model.ReturnRefund{}
	var refundDate time.Time
	err := r.db.QueryRow(ctx,
		`SELECT rr.id, rr.refund_number, rr.return_type, rr.reference_id,
		        COALESCE(pr.pr_number, sr.sr_number, '') AS return_number,
		        COALESCE(sup.name, cust.name, '') AS party_name,
		        rr.account_id, COALESCE(coa.code, ''), COALESCE(coa.name, ''),
		        rr.amount, rr.refund_date, rr.refund_method,
		        COALESCE(rr.notes, ''), COALESCE(rr.created_by, 0), rr.created_at
		 FROM return_refunds rr
		 LEFT JOIN purchase_returns pr ON rr.reference_id = pr.id AND rr.return_type = 'purchase_return'
		 LEFT JOIN purchase_orders po ON pr.po_id = po.id
		 LEFT JOIN suppliers sup ON po.supplier_id = sup.id
		 LEFT JOIN sales_returns sr ON rr.reference_id = sr.id AND rr.return_type = 'sales_return'
		 LEFT JOIN sales_orders so ON sr.so_id = so.id
		 LEFT JOIN customers cust ON so.customer_id = cust.id
		 LEFT JOIN chart_of_accounts coa ON rr.account_id = coa.id
		 WHERE rr.id = $1`, id).Scan(
		&rr.ID, &rr.RefundNumber, &rr.ReturnType, &rr.ReferenceID, &rr.ReferenceNumber,
		&rr.PartyName, &rr.AccountID, &rr.AccountCode, &rr.AccountName,
		&rr.Amount, &refundDate, &rr.RefundMethod, &rr.Notes, &rr.CreatedBy, &rr.CreatedAt)
	if err != nil {
		return nil, err
	}
	rr.RefundDate = refundDate.Format("2006-01-02")
	return rr, nil
}

func (r *FinanceRepo) CreateReturnRefund(ctx context.Context, req model.CreateReturnRefundRequest, userID int) (*model.ReturnRefund, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	refundMethod := req.RefundMethod
	if refundMethod == "" {
		refundMethod = "bank_transfer"
	}

	accountID, accountName, err := resolvePaymentAccount(ctx, tx, req.AccountID, refundMethod)
	if err != nil {
		return nil, err
	}

	refundNumber, err := r.generateRefundNumber(ctx)
	if err != nil {
		return nil, err
	}

	var jeID int
	jeNumber := fmt.Sprintf("JE-RFD-%s", refundNumber)

	switch req.ReturnType {
	case "purchase_return":
		var retStatus, prNumber string
		var refundable, refunded float64
		err = tx.QueryRow(ctx,
			`SELECT status, pr_number, refund_amount, refunded_amount FROM purchase_returns WHERE id = $1 FOR UPDATE`,
			req.ReferenceID).Scan(&retStatus, &prNumber, &refundable, &refunded)
		if err != nil {
			return nil, fmt.Errorf("purchase return not found: %w", err)
		}
		newRefunded, newStatus, err := validateReturnRefund(retStatus, refundable, refunded, req.Amount)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`UPDATE purchase_returns SET refunded_amount = $1, refund_status = $2 WHERE id = $3`,
			newRefunded, newStatus, req.ReferenceID); err != nil {
			return nil, err
		}

		if err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
			 VALUES ($1, $2, $3, 'return_refund', $4, $5) RETURNING id`,
			jeNumber, req.RefundDate, fmt.Sprintf("Refund received for %s", prNumber), req.ReferenceID, userID).Scan(&jeID); err != nil {
			return nil, err
		}

		var recAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '1210'`).Scan(&recAccID); err != nil {
			return nil, fmt.Errorf("purchase return receivable account (1210) not found: %w", err)
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, $4)`,
			jeID, accountID, req.Amount, fmt.Sprintf("Refund received via %s", accountName)); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, 'Purchase return receivable settled')`,
			jeID, recAccID, req.Amount); err != nil {
			return nil, err
		}

	case "sales_return":
		var retStatus, srNumber string
		var refundable, refunded float64
		err = tx.QueryRow(ctx,
			`SELECT status, sr_number, refund_amount, refunded_amount FROM sales_returns WHERE id = $1 FOR UPDATE`,
			req.ReferenceID).Scan(&retStatus, &srNumber, &refundable, &refunded)
		if err != nil {
			return nil, fmt.Errorf("sales return not found: %w", err)
		}
		newRefunded, newStatus, err := validateReturnRefund(retStatus, refundable, refunded, req.Amount)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`UPDATE sales_returns SET refunded_amount = $1, refund_status = $2 WHERE id = $3`,
			newRefunded, newStatus, req.ReferenceID); err != nil {
			return nil, err
		}

		if err = tx.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_number, entry_date, description, reference_type, reference_id, created_by)
			 VALUES ($1, $2, $3, 'return_refund', $4, $5) RETURNING id`,
			jeNumber, req.RefundDate, fmt.Sprintf("Refund paid for %s", srNumber), req.ReferenceID, userID).Scan(&jeID); err != nil {
			return nil, err
		}

		var payAccID int
		if err = tx.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE code = '2110'`).Scan(&payAccID); err != nil {
			return nil, fmt.Errorf("sales return payable account (2110) not found: %w", err)
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, $3, 0, 'Sales return payable settled')`,
			jeID, payAccID, req.Amount); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, description) VALUES ($1, $2, 0, $3, $4)`,
			jeID, accountID, req.Amount, fmt.Sprintf("Refund paid via %s", accountName)); err != nil {
			return nil, err
		}

	default:
		return nil, fmt.Errorf("invalid return_type: must be 'purchase_return' or 'sales_return'")
	}

	var rrID int
	err = tx.QueryRow(ctx,
		`INSERT INTO return_refunds (refund_number, return_type, reference_id, account_id, amount, refund_date, refund_method, notes, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		refundNumber, req.ReturnType, req.ReferenceID, accountID, req.Amount, req.RefundDate, refundMethod, req.Notes, userID).Scan(&rrID)
	if err != nil {
		return nil, fmt.Errorf("failed to create return refund: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindReturnRefundByID(ctx, rrID)
}
