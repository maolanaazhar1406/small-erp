//go:build integration

package repository

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

func newSalesStockTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("SALES_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("SALES_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to sales test database: %v", err)
	}
	t.Cleanup(func() { adminPool.Close() })

	schema := fmt.Sprintf("sales_stock_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adminPool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop isolated schema: %v", err)
		}
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse sales test database URL: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect to isolated sales schema: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	for _, statement := range []string{
		`CREATE TABLE products (
			id SERIAL PRIMARY KEY,
			code TEXT NOT NULL,
			name TEXT NOT NULL
		)`,
		`CREATE TABLE warehouses (
			id SERIAL PRIMARY KEY,
			code TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL
		)`,
		`CREATE TABLE inventory (
			id SERIAL PRIMARY KEY,
			product_id INTEGER NOT NULL REFERENCES products(id),
			warehouse_id INTEGER NOT NULL REFERENCES warehouses(id),
			quantity NUMERIC(15, 2) NOT NULL,
			last_updated TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE (product_id, warehouse_id)
		)`,
		`CREATE TABLE sales_orders (
			id SERIAL PRIMARY KEY,
			warehouse_id INTEGER NOT NULL REFERENCES warehouses(id),
			status TEXT NOT NULL
		)`,
		`CREATE TABLE sales_order_items (
			id SERIAL PRIMARY KEY,
			so_id INTEGER NOT NULL REFERENCES sales_orders(id),
			product_id INTEGER NOT NULL,
			quantity NUMERIC(15, 2) NOT NULL
		)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatalf("create isolated sales schema: %v", err)
		}
	}
	return db
}

func TestValidateAndLockSalesOrderStockReservesActiveOrders(t *testing.T) {
	db := newSalesStockTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, code, name) VALUES (1, 'P1', 'Test product')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO warehouses (id, code, name) VALUES (1, 'WH-1', 'Main'), (2, 'WH-2', 'Branch')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO inventory (product_id, warehouse_id, quantity) VALUES (1, 1, 10), (1, 2, 3)`); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"draft", "cancelled"} {
		if _, err := db.Exec(ctx, `INSERT INTO sales_orders (warehouse_id, status) VALUES (1, $1)`, status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO sales_order_items (so_id, product_id, quantity) VALUES (1, 1, 6), (2, 1, 5)`); err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = validateAndLockSalesOrderStock(ctx, tx, 1, []model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 5},
	}, 0)
	if err == nil {
		t.Fatal("expected order exceeding unreserved stock to be rejected")
	}
	_ = tx.Rollback(ctx)

	tx, err = db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := validateAndLockSalesOrderStock(ctx, tx, 1, []model.CreateSalesOrderItemRequest{
		{ProductID: 1, Quantity: 4},
	}, 0); err != nil {
		t.Fatalf("expected order within available stock to be accepted: %v", err)
	}

	inventory, _, err := NewInventoryRepo(db).List(ctx, 1, 10, 1)
	if err != nil {
		t.Fatalf("list inventory availability: %v", err)
	}
	if len(inventory) != 1 || inventory[0].Available != 4 {
		t.Fatalf("available inventory = %+v, want 4 units after active reservation", inventory)
	}

	// Branch warehouse stock is isolated from Main warehouse reservations
	branchInv, _, err := NewInventoryRepo(db).List(ctx, 1, 10, 2)
	if err != nil {
		t.Fatalf("list branch inventory: %v", err)
	}
	if len(branchInv) != 1 || branchInv[0].Available != 3 {
		t.Fatalf("branch available inventory = %+v, want 3 units", branchInv)
	}
}

func TestConcurrentSalesOrdersCannotReserveTheSameStockTwice(t *testing.T) {
	db := newSalesStockTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, code, name) VALUES (1, 'P1', 'Test product')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO warehouses (id, code, name) VALUES (1, 'WH-1', 'Main')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO inventory (product_id, warehouse_id, quantity) VALUES (1, 1, 10)`); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := db.Begin(ctx)
			if err != nil {
				results <- err
				return
			}
			<-start
			items := []model.CreateSalesOrderItemRequest{{ProductID: 1, Quantity: 6}}
			if err := validateAndLockSalesOrderStock(ctx, tx, 1, items, 0); err != nil {
				_ = tx.Rollback(ctx)
				results <- err
				return
			}
			var orderID int
			if err := tx.QueryRow(ctx, `INSERT INTO sales_orders (warehouse_id, status) VALUES (1, 'draft') RETURNING id`).Scan(&orderID); err != nil {
				_ = tx.Rollback(ctx)
				results <- err
				return
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO sales_order_items (so_id, product_id, quantity) VALUES ($1, 1, 6)`, orderID,
			); err != nil {
				_ = tx.Rollback(ctx)
				results <- err
				return
			}
			results <- tx.Commit(ctx)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes, failures := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("expected one order reservation and one rejection; successes=%d failures=%d",
			successes, failures)
	}
}

func TestDeductInventoryIsAtomicAgainstConcurrentDeliveries(t *testing.T) {
	db := newSalesStockTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, code, name) VALUES (1, 'P1', 'Test product')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO warehouses (id, code, name) VALUES (1, 'WH-1', 'Main')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO inventory (product_id, warehouse_id, quantity) VALUES (1, 1, 5)`); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := db.Begin(ctx)
			if err != nil {
				results <- err
				return
			}
			<-start
			err = deductInventory(ctx, tx, 1, 1, 4)
			if err != nil {
				_ = tx.Rollback(ctx)
				results <- err
				return
			}
			results <- tx.Commit(ctx)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes, failures := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("expected exactly one successful deduction and one rejection; successes=%d failures=%d",
			successes, failures)
	}

	var quantity float64
	if err := db.QueryRow(ctx, `SELECT quantity FROM inventory WHERE warehouse_id = 1 AND product_id = 1`).Scan(&quantity); err != nil {
		t.Fatal(err)
	}
	if quantity != 1 {
		t.Fatalf("remaining stock = %.2f, want 1.00", quantity)
	}
}
