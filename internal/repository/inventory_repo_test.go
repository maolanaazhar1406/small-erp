package repository

import (
	"strings"
	"testing"
)

func TestValidateStockAdjustmentAllowsValidDelta(t *testing.T) {
	if err := validateStockAdjustment(10, 4, -5); err != nil {
		t.Fatalf("expected adjustment within unreserved stock to pass, got %v", err)
	}
	if err := validateStockAdjustment(0, 0, 10); err != nil {
		t.Fatalf("expected positive adjustment to pass, got %v", err)
	}
}

func TestValidateStockAdjustmentRejectsZeroDelta(t *testing.T) {
	err := validateStockAdjustment(10, 0, 0)
	if err == nil || !strings.Contains(err.Error(), "zero") {
		t.Fatalf("expected zero adjustment error, got %v", err)
	}
}

func TestValidateStockAdjustmentRejectsNegativeResult(t *testing.T) {
	err := validateStockAdjustment(5, 0, -6)
	if err == nil || !strings.Contains(err.Error(), "insufficient stock") {
		t.Fatalf("expected insufficient stock error, got %v", err)
	}
}

func TestValidateStockAdjustmentRejectsReducingBelowReserved(t *testing.T) {
	err := validateStockAdjustment(10, 7, -4)
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected reserved quantity protection error, got %v", err)
	}
}
