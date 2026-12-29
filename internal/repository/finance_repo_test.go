package repository

import (
	"strings"
	"testing"
)

func TestValidatePaymentAccount(t *testing.T) {
	if err := validatePaymentAccount("asset", true); err != nil {
		t.Fatalf("expected active asset account to pass, got %v", err)
	}

	if err := validatePaymentAccount("asset", false); err == nil || !strings.Contains(err.Error(), "inactive") {
		t.Fatalf("expected inactive account error, got %v", err)
	}

	for _, accType := range []string{"liability", "equity", "revenue", "expense"} {
		if err := validatePaymentAccount(accType, true); err == nil || !strings.Contains(err.Error(), "asset") {
			t.Fatalf("expected non-asset (%s) error, got %v", accType, err)
		}
	}
}

func TestValidateReturnRefund(t *testing.T) {
	newRefunded, status, err := validateReturnRefund("approved", 100000, 0, 40000)
	if err != nil {
		t.Fatalf("expected partial refund to pass, got %v", err)
	}
	if newRefunded != 40000 || status != "partial" {
		t.Fatalf("got newRefunded=%.2f status=%s, want 40000.00 / partial", newRefunded, status)
	}

	newRefunded, status, err = validateReturnRefund("approved", 100000, 40000, 60000)
	if err != nil {
		t.Fatalf("expected full remaining refund to pass, got %v", err)
	}
	if newRefunded != 100000 || status != "paid" {
		t.Fatalf("got newRefunded=%.2f status=%s, want 100000.00 / paid", newRefunded, status)
	}

	if _, _, err := validateReturnRefund("pending", 100000, 0, 50000); err == nil || !strings.Contains(err.Error(), "approved") {
		t.Fatalf("expected unapproved return error, got %v", err)
	}
	if _, _, err := validateReturnRefund("approved", 100000, 60000, 50000); err == nil || !strings.Contains(err.Error(), "exceeds remaining") {
		t.Fatalf("expected over-refund error, got %v", err)
	}
}
