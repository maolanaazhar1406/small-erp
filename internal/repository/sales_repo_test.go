package repository

import (
	"strings"
	"testing"

	"github.com/user/small-erp/internal/model"
)

func TestValidateSalesOrderStockAllowsQuantitiesWithinAvailableStock(t *testing.T) {
	err := validateSalesOrderStock([]model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 3},
		{ProductID: 2, Quantity: 2},
	}, map[int]float64{1: 3, 2: 2})
	if err != nil {
		t.Fatalf("expected sale within stock to be accepted, got %v", err)
	}
}

func TestValidateSalesOrderStockAggregatesDuplicateProductLines(t *testing.T) {
	err := validateSalesOrderStock([]model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 3},
		{ProductID: 1, Quantity: 2},
	}, map[int]float64{1: 4})
	if err == nil || !strings.Contains(err.Error(), "available 4.00, requested 5.00") {
		t.Fatalf("expected aggregated stock validation error, got %v", err)
	}
}

func TestValidateSalesOrderStockRejectsZeroOrNegativeQuantity(t *testing.T) {
	for _, quantity := range []float64{0, -1} {
		err := validateSalesOrderStock([]model.CreateSalesOrderItemRequest{
			{ProductID: 1, Quantity: quantity},
		}, map[int]float64{1: 10})
		if err == nil {
			t.Errorf("expected quantity %.2f to be rejected", quantity)
		}
	}
}

func TestValidateSalesOrderStockTreatsMissingInventoryAsUnavailable(t *testing.T) {
	err := validateSalesOrderStock([]model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 1},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "available 0.00") {
		t.Fatalf("expected missing inventory to be rejected, got %v", err)
	}
}

func TestSalesOrderItemsEqualDetectsUnchangedVsChangedItems(t *testing.T) {
	base := []model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 10, UnitPrice: 13000000},
	}
	same := []model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 10, UnitPrice: 13000000},
	}
	diffQty := []model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 11, UnitPrice: 13000000},
	}

	if !salesOrderItemsEqual(base, same) {
		t.Fatal("expected identical items to be detected as equal")
	}
	if salesOrderItemsEqual(base, diffQty) {
		t.Fatal("expected modified item quantity to be detected as changed")
	}
}
