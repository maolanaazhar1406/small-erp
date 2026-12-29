package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ReportRepo struct {
	db *pgxpool.Pool
}

func NewReportRepo(db *pgxpool.Pool) *ReportRepo {
	return &ReportRepo{db: db}
}

type SalesReportRow struct {
	SONumber     string  `json:"so_number"`
	CustomerName string  `json:"customer_name"`
	OrderDate    string  `json:"order_date"`
	Status       string  `json:"status"`
	TotalAmount  float64 `json:"total_amount"`
}

type PurchaseReportRow struct {
	PONumber     string  `json:"po_number"`
	SupplierName string  `json:"supplier_name"`
	OrderDate    string  `json:"order_date"`
	Status       string  `json:"status"`
	TotalAmount  float64 `json:"total_amount"`
}

type InventoryReportRow struct {
	ProductCode   string  `json:"product_code"`
	ProductName   string  `json:"product_name"`
	CategoryName  string  `json:"category_name"`
	WarehouseID   int     `json:"warehouse_id"`
	WarehouseName string  `json:"warehouse_name"`
	Quantity      float64 `json:"quantity"`
	Available     float64 `json:"available_quantity"`
	Cost          float64 `json:"cost"`
	TotalValue    float64 `json:"total_value"`
}

type AccountBalanceRow struct {
	AccountCode string  `json:"account_code"`
	AccountName string  `json:"account_name"`
	AccountType string  `json:"account_type"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Balance     float64 `json:"balance"`
}

func (r *ReportRepo) SalesReport(ctx context.Context, startDate, endDate string) ([]SalesReportRow, map[string]interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT so.so_number, c.name, so.order_date::text, so.status, so.total_amount
		 FROM sales_orders so JOIN customers c ON so.customer_id = c.id
		 WHERE so.order_date BETWEEN $1 AND $2
		 ORDER BY so.order_date DESC`, startDate, endDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var report []SalesReportRow
	var totalSales float64
	var count int
	for rows.Next() {
		var row SalesReportRow
		if err := rows.Scan(&row.SONumber, &row.CustomerName, &row.OrderDate, &row.Status, &row.TotalAmount); err != nil {
			return nil, nil, err
		}
		totalSales += row.TotalAmount
		count++
		report = append(report, row)
	}

	var totalReturns float64
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(total_amount), 0) FROM sales_returns
		 WHERE status = 'approved' AND return_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&totalReturns)

	summary := map[string]interface{}{
		"total_sales":   totalSales,
		"sales_returns": totalReturns,
		"net_sales":     totalSales - totalReturns,
		"total_orders":  count,
		"period_start":  startDate,
		"period_end":    endDate,
	}
	return report, summary, nil
}

func (r *ReportRepo) PurchaseReport(ctx context.Context, startDate, endDate string) ([]PurchaseReportRow, map[string]interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT po.po_number, s.name, po.order_date::text, po.status, po.total_amount
		 FROM purchase_orders po JOIN suppliers s ON po.supplier_id = s.id
		 WHERE po.order_date BETWEEN $1 AND $2
		 ORDER BY po.order_date DESC`, startDate, endDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var report []PurchaseReportRow
	var totalPurchases float64
	var count int
	for rows.Next() {
		var row PurchaseReportRow
		if err := rows.Scan(&row.PONumber, &row.SupplierName, &row.OrderDate, &row.Status, &row.TotalAmount); err != nil {
			return nil, nil, err
		}
		totalPurchases += row.TotalAmount
		count++
		report = append(report, row)
	}

	var totalReturns float64
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(total_amount), 0) FROM purchase_returns
		 WHERE status = 'approved' AND return_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&totalReturns)

	summary := map[string]interface{}{
		"total_purchases":  totalPurchases,
		"purchase_returns": totalReturns,
		"net_purchases":    totalPurchases - totalReturns,
		"total_orders":     count,
		"period_start":     startDate,
		"period_end":       endDate,
	}
	return report, summary, nil
}

func (r *ReportRepo) InventoryReport(ctx context.Context, warehouseID int) ([]InventoryReportRow, map[string]interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT p.code, p.name, COALESCE(pc.name, 'Uncategorized'), i.warehouse_id, w.name, i.quantity,
		        GREATEST(i.quantity - COALESCE((
		            SELECT SUM(soi.quantity)
		            FROM sales_order_items soi
		            JOIN sales_orders so ON so.id = soi.so_id
		            WHERE soi.product_id = i.product_id
		              AND so.warehouse_id = i.warehouse_id
		              AND so.status IN ('draft', 'confirmed')
		        ), 0), 0) AS available_quantity,
		        p.cost, i.quantity * p.cost
		 FROM inventory i
		 JOIN products p ON i.product_id = p.id
		 JOIN warehouses w ON i.warehouse_id = w.id
		 LEFT JOIN product_categories pc ON p.category_id = pc.id
		 WHERE ($1 = 0 OR i.warehouse_id = $1)
		 ORDER BY w.name, p.name`, warehouseID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var report []InventoryReportRow
	var totalValue float64
	var totalItems int
	for rows.Next() {
		var row InventoryReportRow
		if err := rows.Scan(&row.ProductCode, &row.ProductName, &row.CategoryName, &row.WarehouseID, &row.WarehouseName, &row.Quantity, &row.Available, &row.Cost, &row.TotalValue); err != nil {
			return nil, nil, err
		}
		totalValue += row.TotalValue
		totalItems++
		report = append(report, row)
	}

	summary := map[string]interface{}{
		"total_items": totalItems,
		"total_value": totalValue,
	}
	return report, summary, nil
}

func (r *ReportRepo) StockMovementReport(ctx context.Context, startDate, endDate string, warehouseID int) (interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT p.code, p.name, w.name, sm.movement_type, sm.quantity, COALESCE(sm.reference_type, ''),
		        COALESCE(sm.notes, ''), sm.created_at::text
		 FROM stock_movements sm
		 JOIN products p ON sm.product_id = p.id
		 JOIN warehouses w ON sm.warehouse_id = w.id
		 WHERE sm.created_at BETWEEN $1::timestamp AND ($2::timestamp + interval '1 day')
		   AND ($3 = 0 OR sm.warehouse_id = $3)
		 ORDER BY sm.created_at DESC`, startDate, endDate, warehouseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var movements []map[string]interface{}
	for rows.Next() {
		var code, name, warehouseName, mType, notes, refType, createdAt string
		var qty float64
		if err := rows.Scan(&code, &name, &warehouseName, &mType, &qty, &refType, &notes, &createdAt); err != nil {
			return nil, err
		}
		movements = append(movements, map[string]interface{}{
			"product_code":   code,
			"product_name":   name,
			"warehouse_name": warehouseName,
			"movement_type":  mType,
			"quantity":       qty,
			"reference_type": refType,
			"notes":          notes,
			"created_at":     createdAt,
		})
	}
	return movements, nil
}

func (r *ReportRepo) APReport(ctx context.Context) (interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT s.name, ap.amount, ap.paid_amount, ap.amount - ap.paid_amount as outstanding, ap.status, COALESCE(ap.due_date::text, '')
		 FROM accounts_payable ap JOIN suppliers s ON ap.supplier_id = s.id
		 ORDER BY ap.status, ap.due_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var report []map[string]interface{}
	var totalOutstanding float64
	for rows.Next() {
		var name, status, dueDate string
		var amount, paid, outstanding float64
		if err := rows.Scan(&name, &amount, &paid, &outstanding, &status, &dueDate); err != nil {
			return nil, err
		}
		totalOutstanding += outstanding
		report = append(report, map[string]interface{}{
			"supplier":    name,
			"amount":      amount,
			"paid":        paid,
			"outstanding": outstanding,
			"status":      status,
			"due_date":    dueDate,
		})
	}
	return map[string]interface{}{
		"details":           report,
		"total_outstanding": totalOutstanding,
	}, nil
}

func (r *ReportRepo) ARReport(ctx context.Context) (interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT c.name, ar.amount, ar.paid_amount, ar.amount - ar.paid_amount as outstanding, ar.status, COALESCE(ar.due_date::text, '')
		 FROM accounts_receivable ar JOIN customers c ON ar.customer_id = c.id
		 ORDER BY ar.status, ar.due_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var report []map[string]interface{}
	var totalOutstanding float64
	for rows.Next() {
		var name, status, dueDate string
		var amount, paid, outstanding float64
		if err := rows.Scan(&name, &amount, &paid, &outstanding, &status, &dueDate); err != nil {
			return nil, err
		}
		totalOutstanding += outstanding
		report = append(report, map[string]interface{}{
			"customer":    name,
			"amount":      amount,
			"paid":        paid,
			"outstanding": outstanding,
			"status":      status,
			"due_date":    dueDate,
		})
	}
	return map[string]interface{}{
		"details":           report,
		"total_outstanding": totalOutstanding,
	}, nil
}

func (r *ReportRepo) CashFlowReport(ctx context.Context, startDate, endDate string) (interface{}, error) {
	// Cash inflows (AR payments received)
	var cashIn float64
	err := r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM payments
		 WHERE payment_type = 'receivable' AND payment_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&cashIn)
	if err != nil {
		return nil, err
	}

	// Cash outflows (AP payments made)
	var cashOut float64
	err = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM payments
		 WHERE payment_type = 'payable' AND payment_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&cashOut)
	if err != nil {
		return nil, err
	}

	var prRefundIn, srRefundOut float64
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM return_refunds
		 WHERE return_type = 'purchase_return' AND refund_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&prRefundIn)
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM return_refunds
		 WHERE return_type = 'sales_return' AND refund_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&srRefundOut)

	totalIn := cashIn + prRefundIn
	totalOut := cashOut + srRefundOut

	return map[string]interface{}{
		"period_start":              startDate,
		"period_end":                endDate,
		"ar_payment_inflow":         cashIn,
		"purchase_return_refund_in": prRefundIn,
		"ap_payment_outflow":        cashOut,
		"sales_return_refund_out":   srRefundOut,
		"cash_inflow":               totalIn,
		"cash_outflow":              totalOut,
		"net_cash_flow":             totalIn - totalOut,
	}, nil
}

// ProfitLossReport calculates Revenue - COGS - Operating Expenses
func (r *ReportRepo) ProfitLossReport(ctx context.Context, startDate, endDate string) (interface{}, error) {
	// Revenue: sum credits - debits for revenue accounts (4xxx)
	var revenue float64
	err := r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(jel.credit - jel.debit), 0)
		 FROM journal_entry_lines jel
		 JOIN journal_entries je ON jel.journal_entry_id = je.id
		 JOIN chart_of_accounts coa ON jel.account_id = coa.id
		 WHERE coa.account_type = 'revenue'
		 AND je.entry_date BETWEEN $1 AND $2`, startDate, endDate).Scan(&revenue)
	if err != nil {
		return nil, err
	}

	// COGS and expenses: sum debits - credits for expense accounts (5xxx)
	var expenses float64
	err = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(jel.debit - jel.credit), 0)
		 FROM journal_entry_lines jel
		 JOIN journal_entries je ON jel.journal_entry_id = je.id
		 JOIN chart_of_accounts coa ON jel.account_id = coa.id
		 WHERE coa.account_type = 'expense'
		 AND je.entry_date BETWEEN $1 AND $2`, startDate, endDate).Scan(&expenses)
	if err != nil {
		return nil, err
	}

	var salesReturns, purchaseReturns float64
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(subtotal), 0) FROM sales_returns
		 WHERE status = 'approved' AND return_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&salesReturns)
	_ = r.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(subtotal), 0) FROM purchase_returns
		 WHERE status = 'approved' AND return_date BETWEEN $1 AND $2`,
		startDate, endDate).Scan(&purchaseReturns)

	return map[string]interface{}{
		"period_start":              startDate,
		"period_end":                endDate,
		"revenue":                   revenue,
		"approved_sales_returns":    salesReturns,
		"approved_purchase_returns": purchaseReturns,
		"expenses":                  expenses,
		"net_profit":                revenue - expenses,
		"profit_margin": func() float64 {
			if revenue > 0 {
				return (revenue - expenses) / revenue * 100
			}
			return 0
		}(),
	}, nil
}

// BalanceSheetReport based on accounting equation: Assets = Liabilities + Equity
func (r *ReportRepo) BalanceSheetReport(ctx context.Context, asOfDate string) (interface{}, error) {
	// Include parent accounts only when they have direct postings. Keeping
	// postings in a date-filtered subquery also prevents future entries from
	// leaking into this point-in-time report.
	rows, err := r.db.Query(ctx,
		`WITH posted_lines AS (
		    SELECT jel.account_id, jel.debit, jel.credit
		    FROM journal_entry_lines jel
		    JOIN journal_entries je ON je.id = jel.journal_entry_id
		    WHERE je.entry_date <= $1
		 )
		 SELECT coa.code, coa.name, coa.account_type,
		        COALESCE(SUM(pl.debit), 0) as total_debit,
		        COALESCE(SUM(pl.credit), 0) as total_credit
		 FROM chart_of_accounts coa
		 LEFT JOIN posted_lines pl ON coa.id = pl.account_id
		 WHERE coa.parent_id IS NOT NULL OR pl.account_id IS NOT NULL
		 GROUP BY coa.id, coa.code, coa.name, coa.account_type
		 ORDER BY coa.code`, asOfDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var assets, liabilities, equity []AccountBalanceRow
	var totalAssets, totalLiabilities, totalEquity float64

	for rows.Next() {
		var row AccountBalanceRow
		if err := rows.Scan(&row.AccountCode, &row.AccountName, &row.AccountType, &row.Debit, &row.Credit); err != nil {
			return nil, err
		}

		switch row.AccountType {
		case "asset":
			row.Balance = row.Debit - row.Credit // Assets have debit-normal balance
			totalAssets += row.Balance
			assets = append(assets, row)
		case "liability":
			row.Balance = row.Credit - row.Debit // Liabilities have credit-normal balance
			totalLiabilities += row.Balance
			liabilities = append(liabilities, row)
		case "equity":
			row.Balance = row.Credit - row.Debit // Equity has credit-normal balance
			totalEquity += row.Balance
			equity = append(equity, row)
		case "revenue":
			// Net income goes to equity
			totalEquity += row.Credit - row.Debit
		case "expense":
			// Expenses reduce equity
			totalEquity -= row.Debit - row.Credit
		}
	}

	return map[string]interface{}{
		"as_of_date":                   asOfDate,
		"assets":                       assets,
		"total_assets":                 totalAssets,
		"liabilities":                  liabilities,
		"total_liabilities":            totalLiabilities,
		"equity":                       equity,
		"total_equity":                 totalEquity,
		"total_liabilities_and_equity": totalLiabilities + totalEquity,
		"is_balanced":                  fmt.Sprintf("%.2f", totalAssets) == fmt.Sprintf("%.2f", totalLiabilities+totalEquity),
	}, nil
}

func (r *ReportRepo) ReturnReport(ctx context.Context, startDate, endDate string) (interface{}, map[string]interface{}, error) {
	rows, err := r.db.Query(ctx,
		`SELECT 'purchase_return' AS return_type, pr.pr_number AS return_number, po.po_number AS order_number,
		        s.name AS party_name, w.name AS warehouse_name, pr.return_date::text, pr.status,
		        pr.subtotal, pr.tax_amount, pr.total_amount, pr.refund_amount, pr.refunded_amount, pr.refund_status
		 FROM purchase_returns pr
		 JOIN purchase_orders po ON pr.po_id = po.id
		 JOIN suppliers s ON po.supplier_id = s.id
		 JOIN warehouses w ON pr.warehouse_id = w.id
		 WHERE pr.return_date BETWEEN $1 AND $2
		 UNION ALL
		 SELECT 'sales_return' AS return_type, sr.sr_number AS return_number, so.so_number AS order_number,
		        c.name AS party_name, w.name AS warehouse_name, sr.return_date::text, sr.status,
		        sr.subtotal, sr.tax_amount, sr.total_amount, sr.refund_amount, sr.refunded_amount, sr.refund_status
		 FROM sales_returns sr
		 JOIN sales_orders so ON sr.so_id = so.id
		 JOIN customers c ON so.customer_id = c.id
		 JOIN warehouses w ON sr.warehouse_id = w.id
		 WHERE sr.return_date BETWEEN $1 AND $2
		 ORDER BY 6 DESC, 2 DESC`, startDate, endDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var details []map[string]interface{}
	var approvedPRTotal, approvedSRTotal, pendingRefundOut, pendingRefundIn float64
	for rows.Next() {
		var rType, rNum, oNum, party, wh, rDate, status, refStatus string
		var sub, tax, total, refAmt, refdAmt float64
		if err := rows.Scan(&rType, &rNum, &oNum, &party, &wh, &rDate, &status,
			&sub, &tax, &total, &refAmt, &refdAmt, &refStatus); err != nil {
			return nil, nil, err
		}
		if status == "approved" {
			if rType == "purchase_return" {
				approvedPRTotal += total
				pendingRefundIn += refAmt - refdAmt
			} else {
				approvedSRTotal += total
				pendingRefundOut += refAmt - refdAmt
			}
		}
		details = append(details, map[string]interface{}{
			"return_type":     rType,
			"return_number":   rNum,
			"order_number":    oNum,
			"party_name":      party,
			"warehouse_name":  wh,
			"return_date":     rDate,
			"status":          status,
			"subtotal":        sub,
			"tax_amount":      tax,
			"total_amount":    total,
			"refund_amount":   refAmt,
			"refunded_amount": refdAmt,
			"refund_status":   refStatus,
		})
	}

	summary := map[string]interface{}{
		"period_start":               startDate,
		"period_end":                 endDate,
		"total_purchase_returns":     approvedPRTotal,
		"total_sales_returns":        approvedSRTotal,
		"pending_purchase_refund_in": pendingRefundIn,
		"pending_sales_refund_out":   pendingRefundOut,
	}
	return details, summary, nil
}
