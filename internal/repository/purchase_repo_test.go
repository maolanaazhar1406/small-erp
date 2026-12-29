package repository

import (
	"strings"
	"testing"

	"github.com/user/small-erp/internal/model"
)

func TestValidatePurchaseItems(t *testing.T) {
	if err := validatePurchaseItems([]model.CreatePurchaseOrderItemRequest{
		{ProductID: 1, Quantity: 2, UnitPrice: 1000},
	}); err != nil {
		t.Fatalf("expected valid PO item, got %v", err)
	}
	if err := validatePurchaseItems(nil); err == nil {
		t.Fatal("expected empty items to fail")
	}
	if err := validatePurchaseItems([]model.CreatePurchaseOrderItemRequest{
		{ProductID: 1, Quantity: 0, UnitPrice: 1000},
	}); err == nil {
		t.Fatal("expected zero quantity to fail")
	}
	if err := validatePurchaseItems([]model.CreatePurchaseOrderItemRequest{
		{ProductID: 1, Quantity: 1, UnitPrice: -10},
	}); err == nil {
		t.Fatal("expected negative unit price to fail")
	}
}

func TestValidateGoodsReceiptItemsComputesActualReceivedValue(t *testing.T) {
	poItems := map[int]poItemSnapshot{
		10: {ProductID: 1, Quantity: 5, UnitPrice: 100},
		11: {ProductID: 2, Quantity: 4, UnitPrice: 50},
	}

	// Partial receipt: 3 * 100 + 4 * 50 = 500
	total, err := validateGoodsReceiptItems([]model.CreateGoodsReceiptItemRequest{
		{POItemID: 10, ProductID: 1, QuantityReceived: 3},
		{POItemID: 11, ProductID: 2, QuantityReceived: 4},
	}, poItems)
	if err != nil {
		t.Fatalf("expected valid partial receipt, got %v", err)
	}
	if total != 500 {
		t.Fatalf("got total %.2f, want 500.00", total)
	}
}

func TestValidateGoodsReceiptItemsRejectsInvalidReferencesAndOverReceipts(t *testing.T) {
	poItems := map[int]poItemSnapshot{
		10: {ProductID: 1, Quantity: 5, UnitPrice: 100},
	}

	// Exceeds ordered quantity
	if _, err := validateGoodsReceiptItems([]model.CreateGoodsReceiptItemRequest{
		{POItemID: 10, ProductID: 1, QuantityReceived: 6},
	}, poItems); err == nil || !strings.Contains(err.Error(), "exceeds ordered quantity") {
		t.Fatalf("expected over-receipt error, got %v", err)
	}

	// Wrong product for po_item_id
	if _, err := validateGoodsReceiptItems([]model.CreateGoodsReceiptItemRequest{
		{POItemID: 10, ProductID: 2, QuantityReceived: 1},
	}, poItems); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected product mismatch error, got %v", err)
	}

	// Unknown po_item_id
	if _, err := validateGoodsReceiptItems([]model.CreateGoodsReceiptItemRequest{
		{POItemID: 99, ProductID: 1, QuantityReceived: 1},
	}, poItems); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("expected foreign po_item_id error, got %v", err)
	}

	// Duplicate po_item_id
	if _, err := validateGoodsReceiptItems([]model.CreateGoodsReceiptItemRequest{
		{POItemID: 10, ProductID: 1, QuantityReceived: 2},
		{POItemID: 10, ProductID: 1, QuantityReceived: 2},
	}, poItems); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate po_item_id error, got %v", err)
	}
}
