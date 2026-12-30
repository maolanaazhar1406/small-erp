package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// documentNumberColumns whitelists tables/columns that can use nextDocumentNumber.
// Keeping the whitelist prevents any SQL identifier injection.
var documentNumberColumns = map[string]map[string]bool{
	"purchase_orders":  {"po_number": true},
	"goods_receipts":   {"gr_number": true},
	"purchase_returns": {"pr_number": true},
	"sales_orders":     {"so_number": true},
	"sales_returns":    {"sr_number": true},
	"journal_entries":  {"entry_number": true},
	"payments":         {"payment_number": true},
	"return_refunds":   {"refund_number": true},
}

// nextDocumentNumber produces <prefix><NNNN> safely under concurrent transactions.
// It serializes generation per table+prefix using a transaction-scoped advisory lock
// and continues from the highest numeric suffix already stored for that prefix.
func nextDocumentNumber(ctx context.Context, tx pgx.Tx, table, column, prefix string, now time.Time) (string, error) {
	if !documentNumberColumns[table][column] {
		return "", fmt.Errorf("unsupported document number target %s.%s", table, column)
	}
	prefix = fmt.Sprintf("%s-%s-", prefix, now.Format("20060102"))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, table+":"+prefix); err != nil {
		return "", fmt.Errorf("failed to lock document number: %w", err)
	}

	var maxSuffix int
	query := fmt.Sprintf(
		`SELECT COALESCE(MAX(CAST(SUBSTRING(%s FROM '([0-9]+)$') AS INTEGER)), 0)
		 FROM %s WHERE %s LIKE $1`, column, table, column,
	)
	if err := tx.QueryRow(ctx, query, prefix+"%").Scan(&maxSuffix); err != nil {
		return "", fmt.Errorf("failed to generate document number: %w", err)
	}
	return fmt.Sprintf("%s%04d", strings.ToUpper(prefix), maxSuffix+1), nil
}
