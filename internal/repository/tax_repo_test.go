package repository

import (
	"strings"
	"testing"
)

func TestCalculateTaxTotalsRoundsToTwoDecimals(t *testing.T) {
	tax, total := calculateTaxTotals(100000, 11)
	if tax != 11000 || total != 111000 {
		t.Fatalf("got tax=%.2f total=%.2f, want 11000.00 / 111000.00", tax, total)
	}

	// 12% VAT on 333.33 = 39.9996 -> 40.00, total = 373.33
	tax, total = calculateTaxTotals(333.33, 12)
	if tax != 40.00 || total != 373.33 {
		t.Fatalf("got tax=%.2f total=%.2f, want 40.00 / 373.33", tax, total)
	}

	// 0% tax
	tax, total = calculateTaxTotals(50000, 0)
	if tax != 0 || total != 50000 {
		t.Fatalf("got tax=%.2f total=%.2f, want 0 / 50000", tax, total)
	}
}

func TestValidateTaxRateFields(t *testing.T) {
	if err := validateTaxRateFields("PPN-12", "PPN 12%", "both", 12, "2025-01-01", ""); err != nil {
		t.Fatalf("expected valid tax rate, got %v", err)
	}
	if err := validateTaxRateFields("PPN-11", "PPN 11%", "sales", 11, "2024-01-01", "2024-12-31"); err != nil {
		t.Fatalf("expected valid bounded tax rate, got %v", err)
	}

	cases := []struct {
		name      string
		code      string
		label     string
		taxType   string
		rate      float64
		from      string
		to        string
		wantError string
	}{
		{"empty code", "", "PPN", "both", 11, "2025-01-01", "", "code"},
		{"invalid type", "P1", "PPN", "other", 11, "2025-01-01", "", "tax_type"},
		{"negative rate", "P1", "PPN", "both", -1, "2025-01-01", "", "rate"},
		{"over 100 rate", "P1", "PPN", "both", 105, "2025-01-01", "", "rate"},
		{"bad from date", "P1", "PPN", "both", 11, "2025-99-01", "", "effective_from"},
		{"end before start", "P1", "PPN", "both", 11, "2025-01-01", "2024-12-31", "before"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTaxRateFields(tc.code, tc.label, tc.taxType, tc.rate, tc.from, tc.to)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got err=%v, want substring %q", err, tc.wantError)
			}
		})
	}
}
