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
