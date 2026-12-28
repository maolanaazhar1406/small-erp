//go:build integration

package repository

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBalanceSheetIncludesParentPostingsAndExcludesFutureEntries(t *testing.T) {
	databaseURL := os.Getenv("REPORT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("REPORT_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to report test database: %v", err)
	}
	defer adminPool.Close()

	schema := fmt.Sprintf("report_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	defer func() {
		if _, err := adminPool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop isolated schema: %v", err)
		}
	}()

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse report test database URL: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect to isolated report schema: %v", err)
	}
	defer db.Close()

	for _, statement := range []string{
		`CREATE TABLE chart_of_accounts (
			id SERIAL PRIMARY KEY,
			code TEXT NOT NULL,
			name TEXT NOT NULL,
			account_type TEXT NOT NULL,
			parent_id INTEGER
		)`,
		`CREATE TABLE journal_entries (
			id SERIAL PRIMARY KEY,
			entry_date DATE NOT NULL
		)`,
		`CREATE TABLE journal_entry_lines (
			id SERIAL PRIMARY KEY,
			journal_entry_id INTEGER NOT NULL REFERENCES journal_entries(id),
			account_id INTEGER NOT NULL REFERENCES chart_of_accounts(id),
			debit NUMERIC(15, 2) NOT NULL DEFAULT 0,
			credit NUMERIC(15, 2) NOT NULL DEFAULT 0
		)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatalf("create isolated report schema: %v", err)
		}
	}

	var assetID, liabilityID int
	if err := db.QueryRow(ctx,
		`INSERT INTO chart_of_accounts (code, name, account_type)
		 VALUES ('1000', 'Assets', 'asset') RETURNING id`).Scan(&assetID); err != nil {
		t.Fatalf("create parent asset account: %v", err)
	}
	if err := db.QueryRow(ctx,
		`INSERT INTO chart_of_accounts (code, name, account_type)
		 VALUES ('2000', 'Liabilities', 'liability') RETURNING id`).Scan(&liabilityID); err != nil {
		t.Fatalf("create parent liability account: %v", err)
	}

	insertJournal := func(entryDate string, assetDebit, liabilityCredit float64) {
		t.Helper()
		var journalID int
		if err := db.QueryRow(ctx,
			`INSERT INTO journal_entries (entry_date) VALUES ($1) RETURNING id`, entryDate,
		).Scan(&journalID); err != nil {
			t.Fatalf("create test journal: %v", err)
		}
		if _, err := db.Exec(ctx,
			`INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit)
			 VALUES ($1, $2, $3, 0), ($1, $4, 0, $5)`,
			journalID, assetID, assetDebit, liabilityID, liabilityCredit,
		); err != nil {
			t.Fatalf("create test journal lines: %v", err)
		}
	}

	insertJournal("2026-01-01", 100, 100)
	insertJournal("2026-12-29", 50, 50)

	raw, err := NewReportRepo(db).BalanceSheetReport(ctx, "2026-12-28")
	if err != nil {
		t.Fatalf("generate balance sheet: %v", err)
	}
	report := raw.(map[string]interface{})
	assets := report["assets"].([]AccountBalanceRow)
	liabilities := report["liabilities"].([]AccountBalanceRow)

	assertRow := func(rows []AccountBalanceRow, code string, debit, credit float64) {
		t.Helper()
		for _, row := range rows {
			if row.AccountCode == code {
				if row.Debit != debit || row.Credit != credit {
					t.Fatalf("%s totals = debit %.2f / credit %.2f, want %.2f / %.2f",
						code, row.Debit, row.Credit, debit, credit)
				}
				return
			}
		}
		t.Fatalf("posted parent account %s is missing from report", code)
	}

	assertRow(assets, "1000", 100, 0)
	assertRow(liabilities, "2000", 0, 100)
	if report["total_assets"] != float64(100) || report["total_liabilities"] != float64(100) {
		t.Fatalf("report totals include future or omit parent postings: assets=%v liabilities=%v",
			report["total_assets"], report["total_liabilities"])
	}
	if report["is_balanced"] != true {
		t.Fatalf("balanced opening entry should produce a balanced report: %v", report["is_balanced"])
	}
}
