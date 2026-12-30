//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"
)

func loginAs(t *testing.T, username, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	resp, err := http.Post(baseURL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(body))
	if err != nil {
		t.Fatalf("login %s failed: %v", username, err)
	}
	defer resp.Body.Close()
	result := parseJSON(t, resp)
	data, ok := result["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("login %s missing data: %v", username, result)
	}
	return data["token"].(string)
}

func doMethod(t *testing.T, method, path string, data interface{}, token string) *http.Response {
	t.Helper()
	if token == "" {
		token = loginAdmin(t)
	}
	client := &http.Client{}
	var body io.Reader
	if data != nil {
		b, _ := json.Marshal(data)
		body = bytes.NewBuffer(b)
	}
	req, _ := http.NewRequest(method, baseURL+path, body)
	req.Header.Set("Authorization", "Bearer "+token)
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	return resp
}

func doPatch(t *testing.T, path string, data interface{}) *http.Response {
	return doMethod(t, "PATCH", path, data, "")
}

func doDelete(t *testing.T, path string) *http.Response {
	return doMethod(t, "DELETE", path, nil, "")
}

func responseData(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	result := parseJSON(t, resp)
	data, ok := result["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("response missing data object: %v", result)
	}
	return data
}

func expectStatus(t *testing.T, resp *http.Response, expected int, label string) {
	t.Helper()
	if resp.StatusCode != expected {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s: expected %d, got %d: %s", label, expected, resp.StatusCode, string(body))
	}
}

func createDraftPOItem(t *testing.T, productID int, qty, price float64) (int, int) {
	t.Helper()
	resp := doPost(t, "/api/v1/purchase-orders", map[string]interface{}{
		"supplier_id": 1,
		"order_date":  time.Now().Format("2006-01-02"),
		"notes":       "Integration CRUD PO",
		"items": []map[string]interface{}{
			{"product_id": productID, "quantity": qty, "unit_price": price},
		},
	})
	expectStatus(t, resp, 201, "create PO")
	data := responseData(t, resp)
	items := data["items"].([]interface{})
	item := items[0].(map[string]interface{})
	return int(data["id"].(float64)), int(item["id"].(float64))
}

func createDraftPO(t *testing.T, qty, price float64) (int, int) {
	return createDraftPOItem(t, 1, qty, price)
}

func createConfirmedPOItem(t *testing.T, productID int, qty, price float64) (int, int) {
	t.Helper()
	poID, itemID := createDraftPOItem(t, productID, qty, price)
	resp := doPatch(t, fmt.Sprintf("/api/v1/purchase-orders/%d/status", poID), map[string]string{"status": "confirmed"})
	expectStatus(t, resp, 200, "confirm PO")
	return poID, itemID
}

func createConfirmedPO(t *testing.T, qty, price float64) (int, int) {
	return createConfirmedPOItem(t, 1, qty, price)
}

func createGRItem(t *testing.T, poID, poItemID, productID int, qty float64) int {
	t.Helper()
	resp := doPost(t, "/api/v1/goods-receipts", map[string]interface{}{
		"po_id":        poID,
		"warehouse_id": 1,
		"receipt_date": time.Now().Format("2006-01-02"),
		"notes":        "Integration GR",
		"items": []map[string]interface{}{
			{"po_item_id": poItemID, "product_id": productID, "quantity_received": qty},
		},
	})
	expectStatus(t, resp, 201, "create GR")
	return int(responseData(t, resp)["id"].(float64))
}

func createGR(t *testing.T, poID, poItemID int, qty float64) int {
	return createGRItem(t, poID, poItemID, 1, qty)
}

func stockProduct(t *testing.T, productID int, qty float64) {
	t.Helper()
	poID, itemID := createConfirmedPOItem(t, productID, qty, 1000)
	createGRItem(t, poID, itemID, productID, qty)
}

func stockQty(t *testing.T, productID int) float64 {
	t.Helper()
	resp := doGet(t, "/api/v1/inventory?per_page=100&warehouse_id=1")
	expectStatus(t, resp, 200, "list inventory")
	result := parseJSON(t, resp)
	rows, _ := result["data"].([]interface{})
	for _, row := range rows {
		item := row.(map[string]interface{})
		if int(item["product_id"].(float64)) == productID && int(item["warehouse_id"].(float64)) == 1 {
			return item["quantity"].(float64)
		}
	}
	return 0
}

func findAPByPO(t *testing.T, poID int) (map[string]interface{}, bool) {
	t.Helper()
	resp := doGet(t, "/api/v1/accounts-payable?per_page=100")
	expectStatus(t, resp, 200, "list AP")
	result := parseJSON(t, resp)
	rows, _ := result["data"].([]interface{})
	for _, row := range rows {
		item := row.(map[string]interface{})
		if pid, ok := item["po_id"].(float64); ok && int(pid) == poID {
			return item, true
		}
	}
	return nil, false
}

func TestPurchaseOrderUpdateDeleteAndPermissions(t *testing.T) {
	poID, _ := createDraftPO(t, 2, 5000)
	resp := doPut(t, fmt.Sprintf("/api/v1/purchase-orders/%d", poID), map[string]interface{}{
		"supplier_id": 1,
		"order_date":  time.Now().Format("2006-01-02"),
		"notes":       "Updated PO notes",
		"items": []map[string]interface{}{
			{"product_id": 1, "quantity": 3, "unit_price": 6000},
		},
	})
	expectStatus(t, resp, 200, "update draft PO")
	data := responseData(t, resp)
	if data["notes"] != "Updated PO notes" {
		t.Fatalf("PO notes not updated: %v", data["notes"])
	}
	if data["total_amount"].(float64) < 18000 {
		t.Fatalf("PO total not recalculated: %v", data["total_amount"])
	}

	staffToken := loginAs(t, "staff", "staff123")
	resp = doMethod(t, "DELETE", fmt.Sprintf("/api/v1/purchase-orders/%d", poID), nil, staffToken)
	expectStatus(t, resp, 403, "staff delete PO forbidden")

	managerToken := loginAs(t, "manager", "manager123")
	resp = doMethod(t, "DELETE", fmt.Sprintf("/api/v1/purchase-orders/%d", poID), nil, managerToken)
	expectStatus(t, resp, 200, "manager delete PO")

	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-orders/%d", poID))
	expectStatus(t, resp, 404, "deleted PO should not be found")
}

func TestSalesOrderCrudAndDeletePermissions(t *testing.T) {
	stockProduct(t, 2, 5)
	resp := doPost(t, "/api/v1/sales-orders", map[string]interface{}{
		"customer_id":  1,
		"warehouse_id": 1,
		"order_date":   time.Now().Format("2006-01-02"),
		"notes":        "Draft SO",
		"items": []map[string]interface{}{
			{"product_id": 2, "quantity": 1, "unit_price": 1000},
		},
	})
	expectStatus(t, resp, 201, "create SO")
	soID := int(responseData(t, resp)["id"].(float64))
	resp = doPut(t, fmt.Sprintf("/api/v1/sales-orders/%d", soID), map[string]interface{}{
		"customer_id":  1,
		"warehouse_id": 1,
		"order_date":   time.Now().Format("2006-01-02"),
		"notes":        "Updated SO",
		"items": []map[string]interface{}{
			{"product_id": 2, "quantity": 2, "unit_price": 1500},
		},
	})
	expectStatus(t, resp, 200, "update draft SO")
	if responseData(t, resp)["notes"] != "Updated SO" {
		t.Fatal("SO notes not updated")
	}
	staffToken := loginAs(t, "staff", "staff123")
	resp = doMethod(t, "DELETE", fmt.Sprintf("/api/v1/sales-orders/%d", soID), nil, staffToken)
	expectStatus(t, resp, 403, "staff delete SO forbidden")
	resp = doDelete(t, fmt.Sprintf("/api/v1/sales-orders/%d", soID))
	expectStatus(t, resp, 200, "admin delete SO")
	resp = doGet(t, fmt.Sprintf("/api/v1/sales-orders/%d", soID))
	expectStatus(t, resp, 404, "deleted SO should not be found")
}

func TestGoodsReceiptUpdateDeleteSyncsInventoryAndAP(t *testing.T) {
	before := stockQty(t, 1)
	poID, itemID := createConfirmedPO(t, 2, 10000)
	grID := createGR(t, poID, itemID, 2)
	if after := stockQty(t, 1); after != before+2 {
		t.Fatalf("stock should increase by 2: before=%.2f after=%.2f", before, after)
	}
	ap, ok := findAPByPO(t, poID)
	if !ok {
		t.Fatal("AP should exist after goods receipt")
	}
	apID := int(ap["id"].(float64))
	if ap["amount"].(float64) <= 0 {
		t.Fatalf("AP amount should be positive: %v", ap["amount"])
	}

	newDate := "2025-01-16"
	resp := doPut(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID), map[string]interface{}{
		"receipt_date": newDate,
		"notes":        "Updated GR notes",
	})
	expectStatus(t, resp, 200, "update GR")
	gr := responseData(t, resp)
	if gr["notes"] != "Updated GR notes" || gr["receipt_date"] != newDate {
		t.Fatalf("GR update not applied: %v", gr)
	}
	ap, ok = findAPByPO(t, poID)
	if !ok {
		t.Fatal("AP missing after GR update")
	}
	if int(ap["id"].(float64)) != apID || ap["due_date"] != newDate {
		t.Fatalf("AP due_date should sync with GR date, got %v", ap["due_date"])
	}

	resp = doDelete(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID))
	expectStatus(t, resp, 200, "delete GR")
	if after := stockQty(t, 1); after != before {
		t.Fatalf("stock should be restored after GR delete: before=%.2f after=%.2f", before, after)
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID))
	expectStatus(t, resp, 404, "deleted GR should not be found")
	if _, ok := findAPByPO(t, poID); ok {
		t.Fatal("AP should be removed after GR delete")
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-orders/%d", poID))
	expectStatus(t, resp, 200, "get PO after GR delete")
	if responseData(t, resp)["status"] != "confirmed" {
		t.Fatalf("PO should return to confirmed, got %v", responseData(t, resp)["status"])
	}
}

func TestPurchaseReturnApprovalWorkflowAndPermissions(t *testing.T) {
	poID, itemID := createConfirmedPO(t, 3, 10000)
	createGR(t, poID, itemID, 3)

	createReturn := func(note string) int {
		resp := doPost(t, "/api/v1/purchase-returns", map[string]interface{}{
			"po_id":        poID,
			"warehouse_id": 1,
			"return_date":  time.Now().Format("2006-01-02"),
			"notes":        note,
			"items": []map[string]interface{}{
				{"po_item_id": itemID, "product_id": 1, "quantity_returned": 1},
			},
		})
		expectStatus(t, resp, 201, "create purchase return")
		return int(responseData(t, resp)["id"].(float64))
	}

	prID := createReturn("pending return")
	resp := doPut(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID), map[string]interface{}{
		"notes": "updated return notes",
		"items": []map[string]interface{}{
			{"po_item_id": itemID, "product_id": 1, "quantity_returned": 1},
		},
	})
	expectStatus(t, resp, 200, "update pending purchase return")
	if responseData(t, resp)["notes"] != "updated return notes" {
		t.Fatal("purchase return notes not updated")
	}

	staffToken := loginAs(t, "staff", "staff123")
	resp = doMethod(t, "PATCH", fmt.Sprintf("/api/v1/purchase-returns/%d/status", prID), map[string]string{"status": "approved"}, staffToken)
	expectStatus(t, resp, 403, "staff approve purchase return forbidden")

	stockBeforeApprove := stockQty(t, 1)
	resp = doPatch(t, fmt.Sprintf("/api/v1/purchase-returns/%d/status", prID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 200, "approve purchase return")
	if after := stockQty(t, 1); after != stockBeforeApprove-1 {
		t.Fatalf("approved purchase return should decrease stock by 1: before=%.2f after=%.2f", stockBeforeApprove, after)
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID))
	expectStatus(t, resp, 200, "get approved purchase return")
	approved := responseData(t, resp)
	if approved["status"] != "approved" || approved["approved_by"] == nil || approved["approved_at"] == nil {
		t.Fatalf("approval metadata missing: %v", approved)
	}

	resp = doPut(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID), map[string]interface{}{"notes": "cannot change"})
	expectStatus(t, resp, 409, "update approved return conflict")
	resp = doDelete(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID))
	expectStatus(t, resp, 409, "delete approved return conflict")
	resp = doPatch(t, fmt.Sprintf("/api/v1/purchase-returns/%d/status", prID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 409, "re-approve return conflict")

	rejectID := createReturn("to reject")
	resp = doPatch(t, fmt.Sprintf("/api/v1/purchase-returns/%d/status", rejectID), map[string]string{"status": "rejected"})
	expectStatus(t, resp, 200, "reject purchase return")
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-returns/%d", rejectID))
	expectStatus(t, resp, 200, "get rejected purchase return")
	rejected := responseData(t, resp)
	if rejected["status"] != "rejected" {
		t.Fatalf("return should be rejected: %v", rejected["status"])
	}
	if rejected["approved_by"] != nil || rejected["approved_at"] != nil {
		t.Fatalf("rejected return should not set approval metadata: %v", rejected)
	}
}

func TestSalesReturnApprovalAndCrud(t *testing.T) {
	stockProduct(t, 2, 5)
	resp := doPost(t, "/api/v1/sales-orders", map[string]interface{}{
		"customer_id":  1,
		"warehouse_id": 1,
		"order_date":   time.Now().Format("2006-01-02"),
		"items": []map[string]interface{}{
			{"product_id": 2, "quantity": 2, "unit_price": 5000},
		},
	})
	expectStatus(t, resp, 201, "create SO for return")
	soData := responseData(t, resp)
	soID := int(soData["id"].(float64))
	soItem := soData["items"].([]interface{})[0].(map[string]interface{})
	soItemID := int(soItem["id"].(float64))
	resp = doPatch(t, fmt.Sprintf("/api/v1/sales-orders/%d/status", soID), map[string]string{"status": "confirmed"})
	expectStatus(t, resp, 200, "confirm SO for return")
	resp = doPatch(t, fmt.Sprintf("/api/v1/sales-orders/%d/status", soID), map[string]string{"status": "delivered"})
	expectStatus(t, resp, 200, "deliver SO for return")

	createSR := func(note string) int {
		resp := doPost(t, "/api/v1/sales-returns", map[string]interface{}{
			"so_id":        soID,
			"warehouse_id": 1,
			"return_date":  time.Now().Format("2006-01-02"),
			"notes":        note,
			"items": []map[string]interface{}{
				{"so_item_id": soItemID, "product_id": 2, "quantity_returned": 1},
			},
		})
		expectStatus(t, resp, 201, "create sales return")
		return int(responseData(t, resp)["id"].(float64))
	}

	pendingID := createSR("delete pending")
	resp = doPut(t, fmt.Sprintf("/api/v1/sales-returns/%d", pendingID), map[string]interface{}{"notes": "updated sr"})
	expectStatus(t, resp, 200, "update pending sales return")
	resp = doDelete(t, fmt.Sprintf("/api/v1/sales-returns/%d", pendingID))
	expectStatus(t, resp, 200, "delete pending sales return")

	srID := createSR("to approve")
	staffToken := loginAs(t, "staff", "staff123")
	resp = doMethod(t, "PATCH", fmt.Sprintf("/api/v1/sales-returns/%d/status", srID), map[string]string{"status": "approved"}, staffToken)
	expectStatus(t, resp, 403, "staff approve sales return forbidden")
	stockBefore := stockQty(t, 2)
	resp = doPatch(t, fmt.Sprintf("/api/v1/sales-returns/%d/status", srID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 200, "approve sales return")
	if after := stockQty(t, 2); after != stockBefore+1 {
		t.Fatalf("approved sales return should restore stock by 1: before=%.2f after=%.2f", stockBefore, after)
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/sales-returns/%d", srID))
	expectStatus(t, resp, 200, "get approved sales return")
	approved := responseData(t, resp)
	if approved["status"] != "approved" || approved["approved_by"] == nil || approved["approved_at"] == nil {
		t.Fatalf("sales return approval metadata missing: %v", approved)
	}
	resp = doDelete(t, fmt.Sprintf("/api/v1/sales-returns/%d", srID))
	expectStatus(t, resp, 409, "delete approved sales return conflict")
}

func TestPaymentUpdateDelete(t *testing.T) {
	poID, itemID := createConfirmedPO(t, 1, 20000)
	grID := createGR(t, poID, itemID, 1)

	ap, ok := findAPByPO(t, poID)
	if !ok {
		t.Fatal("AP not found")
	}
	apID := int(ap["id"].(float64))
	resp := doPost(t, "/api/v1/payments", map[string]interface{}{
		"payment_type":   "payable",
		"reference_id":   apID,
		"account_id":     2,
		"amount":         5000,
		"payment_date":   time.Now().Format("2006-01-02"),
		"payment_method": "bank_transfer",
		"notes":          "initial payment",
	})
	expectStatus(t, resp, 201, "create payment")
	payment := responseData(t, resp)
	paymentID := int(payment["id"].(float64))
	if payment["status"] != "pending" {
		t.Fatalf("new payment should be pending, got %v", payment["status"])
	}

	// Pending payment must not affect AP or balance sheet source (journal not created).
	ap, _ = findAPByPO(t, poID)
	if ap["paid_amount"].(float64) != 0 || ap["status"] != "unpaid" {
		t.Fatalf("pending payment should not affect AP: %v", ap)
	}

	newDate := "2025-02-02"
	resp = doPut(t, fmt.Sprintf("/api/v1/payments/%d", paymentID), map[string]interface{}{
		"payment_date":   newDate,
		"payment_method": "cash",
		"notes":          "updated payment",
	})
	expectStatus(t, resp, 200, "update payment metadata")
	updated := responseData(t, resp)
	if updated["amount"].(float64) != 5000 || updated["payment_method"] != "cash" ||
		updated["notes"] != "updated payment" || updated["payment_date"] != newDate {
		t.Fatalf("payment update unexpected: %v", updated)
	}

	// Approve payment: AP is updated and journal is created.
	resp = doPatch(t, fmt.Sprintf("/api/v1/payments/%d/status", paymentID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 200, "approve payment")
	approved := responseData(t, resp)
	if approved["status"] != "approved" || approved["approved_by"] == nil || approved["approved_at"] == nil {
		t.Fatalf("payment approval metadata missing: %v", approved)
	}
	ap, _ = findAPByPO(t, poID)
	if ap["paid_amount"].(float64) != 5000 || ap["status"] != "partial" {
		t.Fatalf("AP not updated after approved payment: %v", ap)
	}

	// Approved payment cannot be updated or deleted.
	resp = doPut(t, fmt.Sprintf("/api/v1/payments/%d", paymentID), map[string]interface{}{"notes": "x"})
	expectStatus(t, resp, 409, "approved payment update blocked")
	resp = doDelete(t, fmt.Sprintf("/api/v1/payments/%d", paymentID))
	expectStatus(t, resp, 409, "approved payment delete blocked")

	// Goods receipt cannot be deleted when there is approved payment proof.
	resp = doDelete(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID))
	expectStatus(t, resp, 409, "delete GR blocked by approved payment")
	_ = grID
}

func TestGoodsReceiptDeleteBlockedByPendingPaymentProof(t *testing.T) {
	poID, itemID := createConfirmedPO(t, 1, 15000)
	grID := createGR(t, poID, itemID, 1)
	ap, ok := findAPByPO(t, poID)
	if !ok {
		t.Fatal("AP not found")
	}
	apID := int(ap["id"].(float64))
	resp := doPost(t, "/api/v1/payments", map[string]interface{}{
		"payment_type":   "payable",
		"reference_id":   apID,
		"account_id":     2,
		"amount":         1000,
		"payment_date":   time.Now().Format("2006-01-02"),
		"payment_method": "cash",
		"notes":          "pending proof",
	})
	expectStatus(t, resp, 201, "create pending payment")
	paymentID := int(responseData(t, resp)["id"].(float64))

	// Pending payment is still payment proof, so GR must not be deletable.
	resp = doDelete(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID))
	expectStatus(t, resp, 409, "delete GR blocked by pending payment proof")

	// Cleanup: delete pending payment, then GR can be deleted.
	resp = doDelete(t, fmt.Sprintf("/api/v1/payments/%d", paymentID))
	expectStatus(t, resp, 200, "delete pending payment")
	resp = doDelete(t, fmt.Sprintf("/api/v1/goods-receipts/%d", grID))
	expectStatus(t, resp, 200, "delete GR after pending payment removed")
}

func TestJournalEntryCrudAndSystemGeneratedGuard(t *testing.T) {
	jeBody := map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "Manual integration journal",
		"lines": []map[string]interface{}{
			{"account_id": 2, "debit": 100, "credit": 0, "description": "cash"},
			{"account_id": 11, "debit": 0, "credit": 100, "description": "revenue"},
		},
	}
	resp := doPost(t, "/api/v1/journal-entries", jeBody)
	expectStatus(t, resp, 201, "create manual journal")
	jeID := int(responseData(t, resp)["id"].(float64))
	resp = doPut(t, fmt.Sprintf("/api/v1/journal-entries/%d", jeID), map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "Updated manual journal",
		"lines": []map[string]interface{}{
			{"account_id": 2, "debit": 150, "credit": 0, "description": "cash"},
			{"account_id": 11, "debit": 0, "credit": 150, "description": "revenue"},
		},
	})
	expectStatus(t, resp, 200, "update manual journal")
	if responseData(t, resp)["description"] != "Updated manual journal" {
		t.Fatal("journal description not updated")
	}
	resp = doDelete(t, fmt.Sprintf("/api/v1/journal-entries/%d", jeID))
	expectStatus(t, resp, 200, "delete manual journal")
	resp = doGet(t, fmt.Sprintf("/api/v1/journal-entries/%d", jeID))
	expectStatus(t, resp, 404, "deleted journal should not be found")

	unbalanced := map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "Unbalanced journal",
		"lines": []map[string]interface{}{
			{"account_id": 2, "debit": 100, "credit": 0},
			{"account_id": 11, "debit": 0, "credit": 50},
		},
	}
	resp = doPost(t, "/api/v1/journal-entries", unbalanced)
	expectStatus(t, resp, 400, "unbalanced journal rejected")

	// Find a system-generated journal from earlier workflows.
	resp = doGet(t, "/api/v1/journal-entries?page=1&per_page=100")
	expectStatus(t, resp, 200, "list journals")
	result := parseJSON(t, resp)
	var systemID int
	if rows, ok := result["data"].([]interface{}); ok {
		for _, row := range rows {
			item := row.(map[string]interface{})
			ref, _ := item["reference_type"].(string)
			if ref != "" && ref != "manual" {
				systemID = int(item["id"].(float64))
				break
			}
		}
	}
	if systemID == 0 {
		t.Log("no system-generated journal found to test guard")
		return
	}
	resp = doPut(t, fmt.Sprintf("/api/v1/journal-entries/%d", systemID), map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "should fail",
		"lines": []map[string]interface{}{
			{"account_id": 2, "debit": 10, "credit": 0},
			{"account_id": 11, "debit": 0, "credit": 10},
		},
	})
	expectStatus(t, resp, 409, "system journal update conflict")
	resp = doDelete(t, fmt.Sprintf("/api/v1/journal-entries/%d", systemID))
	expectStatus(t, resp, 409, "system journal delete conflict")
}

func TestOpeningBalanceCrud(t *testing.T) {
	payload := func(amount float64, desc string) map[string]interface{} {
		return map[string]interface{}{
			"entry_date":  time.Now().Format("2006-01-02"),
			"description": desc,
			"lines": []map[string]interface{}{
				{"account_id": 2, "debit": amount, "credit": 0},
				{"account_id": 8, "debit": 0, "credit": amount},
			},
		}
	}
	resp := doPost(t, "/api/v1/opening-balance", payload(500, "Opening balance integration"))
	expectStatus(t, resp, 201, "create opening balance")
	obID := int(responseData(t, resp)["id"].(float64))
	resp = doPut(t, fmt.Sprintf("/api/v1/opening-balance/%d", obID), payload(700, "Updated opening balance"))
	expectStatus(t, resp, 200, "update opening balance")
	resp = doGet(t, fmt.Sprintf("/api/v1/opening-balance/%d", obID))
	expectStatus(t, resp, 200, "get opening balance")
	updated := responseData(t, resp)
	if updated["description"] != "Updated opening balance" {
		t.Fatalf("opening balance not updated: %v", updated)
	}
	resp = doDelete(t, fmt.Sprintf("/api/v1/opening-balance/%d", obID))
	expectStatus(t, resp, 200, "delete opening balance")
	resp = doGet(t, fmt.Sprintf("/api/v1/opening-balance/%d", obID))
	expectStatus(t, resp, 404, "deleted opening balance should not be found")

	unbalanced := map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "Broken opening",
		"lines": []map[string]interface{}{
			{"account_id": 2, "debit": 100, "credit": 0},
			{"account_id": 8, "debit": 0, "credit": 50},
		},
	}
	resp = doPost(t, "/api/v1/opening-balance", unbalanced)
	expectStatus(t, resp, 400, "unbalanced opening balance rejected")
}

func TestAccountCrudAndDeleteGuard(t *testing.T) {
	base := time.Now().UnixNano() % 100000000
	createAccount := func(suffix, name string, parentID *int) int {
		payload := map[string]interface{}{
			"code":         fmt.Sprintf("T%d%s", base, suffix),
			"name":         name,
			"account_type": "asset",
		}
		if parentID != nil {
			payload["parent_id"] = *parentID
		}
		resp := doPost(t, "/api/v1/accounts", payload)
		expectStatus(t, resp, 201, "create account")
		return int(responseData(t, resp)["id"].(float64))
	}

	accountID := createAccount("A", "Temp Test Account", nil)
	resp := doPut(t, fmt.Sprintf("/api/v1/accounts/%d", accountID), map[string]interface{}{
		"name": "Updated Temp Test Account",
	})
	expectStatus(t, resp, 200, "update account")
	if responseData(t, resp)["name"] != "Updated Temp Test Account" {
		t.Fatal("account name not updated")
	}
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", accountID))
	expectStatus(t, resp, 200, "delete unused account")
	resp = doGet(t, fmt.Sprintf("/api/v1/accounts/%d", accountID))
	expectStatus(t, resp, 404, "deleted account should not be found")

	// Account referenced by a journal line cannot be deleted.
	usedID := createAccount("B", "Journal Test Account", nil)
	resp = doPost(t, "/api/v1/journal-entries", map[string]interface{}{
		"entry_date":  time.Now().Format("2006-01-02"),
		"description": "Account delete guard",
		"lines": []map[string]interface{}{
			{"account_id": usedID, "debit": 10, "credit": 0},
			{"account_id": 8, "debit": 0, "credit": 10},
		},
	})
	expectStatus(t, resp, 201, "create journal for account guard")
	jeID := int(responseData(t, resp)["id"].(float64))
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", usedID))
	expectStatus(t, resp, 409, "cannot delete account with journal lines")
	resp = doDelete(t, fmt.Sprintf("/api/v1/journal-entries/%d", jeID))
	expectStatus(t, resp, 200, "cleanup guard journal")
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", usedID))
	expectStatus(t, resp, 200, "delete account after journal cleanup")

	// Parent account with a child cannot be deleted.
	parentID := createAccount("P", "Parent Test Account", nil)
	childID := createAccount("C", "Child Test Account", &parentID)
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", parentID))
	expectStatus(t, resp, 409, "cannot delete account with children")
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", childID))
	expectStatus(t, resp, 200, "delete child account")
	resp = doDelete(t, fmt.Sprintf("/api/v1/accounts/%d", parentID))
	expectStatus(t, resp, 200, "delete parent account after child removal")
}

func TestReturnRefundCrudAndJournalSync(t *testing.T) {
	poID, itemID := createConfirmedPO(t, 1, 10000)
	createGR(t, poID, itemID, 1)
	ap, ok := findAPByPO(t, poID)
	if !ok {
		t.Fatal("AP not found")
	}
	apID := int(ap["id"].(float64))
	apAmount := ap["amount"].(float64)

	resp := doPost(t, "/api/v1/payments", map[string]interface{}{
		"payment_type":   "payable",
		"reference_id":   apID,
		"account_id":     2,
		"amount":         apAmount,
		"payment_date":   time.Now().Format("2006-01-02"),
		"payment_method": "bank_transfer",
	})
	expectStatus(t, resp, 201, "create AP settlement payment")
	paymentID := int(responseData(t, resp)["id"].(float64))
	resp = doPatch(t, fmt.Sprintf("/api/v1/payments/%d/status", paymentID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 200, "approve AP settlement payment")

	resp = doPost(t, "/api/v1/purchase-returns", map[string]interface{}{
		"po_id":        poID,
		"warehouse_id": 1,
		"return_date":  time.Now().Format("2006-01-02"),
		"items": []map[string]interface{}{
			{"po_item_id": itemID, "product_id": 1, "quantity_returned": 1},
		},
	})
	expectStatus(t, resp, 201, "create return for refund")
	prID := int(responseData(t, resp)["id"].(float64))
	resp = doPatch(t, fmt.Sprintf("/api/v1/purchase-returns/%d/status", prID), map[string]string{"status": "approved"})
	expectStatus(t, resp, 200, "approve return for refund")
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID))
	expectStatus(t, resp, 200, "get return for refund")
	pr := responseData(t, resp)
	refundAmount := pr["refund_amount"].(float64)
	if refundAmount <= 0 {
		t.Fatalf("expected refundable amount, got %v", refundAmount)
	}

	resp = doPost(t, "/api/v1/return-refunds", map[string]interface{}{
		"return_type":   "purchase_return",
		"reference_id":  prID,
		"account_id":    2,
		"amount":        refundAmount,
		"refund_date":   time.Now().Format("2006-01-02"),
		"refund_method": "bank_transfer",
		"notes":         "initial refund",
	})
	expectStatus(t, resp, 201, "create return refund")
	refund := responseData(t, resp)
	refundID := int(refund["id"].(float64))
	refundNumber := refund["refund_number"].(string)

	// Journal for the refund exists with the expected entry number.
	findRefundJournal := func() (int, bool) {
		resp := doGet(t, "/api/v1/journal-entries?page=1&per_page=100")
		result := parseJSON(t, resp)
		rows, _ := result["data"].([]interface{})
		for _, row := range rows {
			item := row.(map[string]interface{})
			if item["entry_number"] == "JE-RFD-"+refundNumber {
				return int(item["id"].(float64)), true
			}
		}
		return 0, false
	}
	journalsBefore, ok := findRefundJournal()
	if !ok {
		t.Fatal("refund journal should exist")
	}

	half := refundAmount / 2
	resp = doPut(t, fmt.Sprintf("/api/v1/return-refunds/%d", refundID), map[string]interface{}{
		"amount":      half,
		"notes":       "updated refund",
		"refund_date": time.Now().Format("2006-01-02"),
	})
	expectStatus(t, resp, 200, "update return refund")
	updatedRefund := responseData(t, resp)
	if updatedRefund["amount"].(float64) != half || updatedRefund["notes"] != "updated refund" {
		t.Fatalf("refund update unexpected: %v", updatedRefund)
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID))
	expectStatus(t, resp, 200, "get return after refund update")
	if responseData(t, resp)["refunded_amount"].(float64) != half {
		t.Fatalf("refunded_amount not recalculated: %v", responseData(t, resp)["refunded_amount"])
	}
	if _, ok := findRefundJournal(); !ok {
		t.Fatal("refund journal should still exist after update")
	}
	_ = journalsBefore

	resp = doDelete(t, fmt.Sprintf("/api/v1/return-refunds/%d", refundID))
	expectStatus(t, resp, 200, "delete return refund")
	if _, ok := findRefundJournal(); ok {
		t.Fatal("refund journal should be deleted")
	}
	resp = doGet(t, fmt.Sprintf("/api/v1/purchase-returns/%d", prID))
	expectStatus(t, resp, 200, "get return after refund delete")
	if responseData(t, resp)["refunded_amount"].(float64) != 0 {
		t.Fatalf("refunded_amount should reset after refund delete: %v", responseData(t, resp)["refunded_amount"])
	}
}
