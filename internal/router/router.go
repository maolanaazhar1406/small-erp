package router

import (
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/config"
	"github.com/user/small-erp/internal/handler"
	"github.com/user/small-erp/internal/middleware"
)

func NewRouter(db *pgxpool.Pool, cfg *config.Config) *chi.Mux {
	r := chi.NewRouter()

	// CORS harus paling awal, sebelum middleware lain.
	r.Use(middleware.CORS([]string{"http://localhost:5173"}))

	// Global middleware
	r.Use(chiMiddleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recovery)
	r.Use(chiMiddleware.RealIP)

	// Health check (public)
	healthHandler := handler.NewHealthHandler(db)
	r.Get("/health", healthHandler.Health)

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		// Auth routes (public)
		authHandler := handler.NewAuthHandler(db, cfg)
		r.Post("/auth/login", authHandler.Login)

		sessionHandler := handler.NewSessionHandler(db, cfg)
		r.Post("/auth/refresh", sessionHandler.Refresh)
		r.Post("/auth/logout", sessionHandler.Logout)

		// Protected routes
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(cfg.JWTSecret))

			r.Use(middleware.Audit(db, cfg.JWTSecret))

			auditHandler := handler.NewAuditHandler(db)
			r.Get("/audit-logs", middleware.RequirePermission("audit:read", auditHandler.List))

			// Multi-company: daftar company yang dapat diakses + switch company.
			companyHandler := handler.NewCompanyHandler(db)
			r.Post("/auth/switch-company", sessionHandler.SwitchCompany)
			r.Get("/companies", companyHandler.List)
			r.Get("/companies/all", middleware.RequirePermission("companies:manage", companyHandler.ListAll))
			r.Post("/companies", middleware.RequirePermission("companies:manage", companyHandler.Create))
			r.Get("/companies/{id}", middleware.RequirePermission("companies:read", companyHandler.GetByID))
			r.Put("/companies/{id}", middleware.RequirePermission("companies:manage", companyHandler.Update))
			r.Post("/companies/{id}/members", middleware.RequirePermission("companies:manage", companyHandler.AddMember))

			// User management
			userHandler := handler.NewUserHandler(db)
			r.Get("/users", middleware.RequirePermission("users:read", userHandler.List))
			r.Post("/users", middleware.RequirePermission("users:create", userHandler.Create))
			r.Get("/users/{id}", middleware.RequirePermission("users:read", userHandler.GetByID))
			r.Put("/users/{id}", middleware.RequirePermission("users:update", userHandler.Update))
			r.Delete("/users/{id}", middleware.RequirePermission("users:delete", userHandler.Delete))

			// Role management
			roleHandler := handler.NewRoleHandler(db)
			r.Get("/roles", middleware.RequirePermission("roles:read", roleHandler.List))
			r.Post("/roles", middleware.RequirePermission("roles:create", roleHandler.Create))
			r.Get("/roles/{id}", middleware.RequirePermission("roles:read", roleHandler.GetByID))
			r.Put("/roles/{id}", middleware.RequirePermission("roles:update", roleHandler.Update))
			r.Delete("/roles/{id}", middleware.RequirePermission("roles:delete", roleHandler.Delete))

			// Product Category management
			categoryHandler := handler.NewCategoryHandler(db)
			r.Get("/product-categories", middleware.RequirePermission("products:read", categoryHandler.List))
			r.Post("/product-categories", middleware.RequirePermission("products:create", categoryHandler.Create))
			r.Get("/product-categories/{id}", middleware.RequirePermission("products:read", categoryHandler.GetByID))
			r.Put("/product-categories/{id}", middleware.RequirePermission("products:update", categoryHandler.Update))
			r.Delete("/product-categories/{id}", middleware.RequirePermission("products:delete", categoryHandler.Delete))

			// Unit management
			unitHandler := handler.NewUnitHandler(db)
			r.Get("/units", middleware.RequirePermission("products:read", unitHandler.List))
			r.Post("/units", middleware.RequirePermission("products:create", unitHandler.Create))
			r.Get("/units/{id}", middleware.RequirePermission("products:read", unitHandler.GetByID))
			r.Put("/units/{id}", middleware.RequirePermission("products:update", unitHandler.Update))
			r.Delete("/units/{id}", middleware.RequirePermission("products:delete", unitHandler.Delete))

			// Product management
			productHandler := handler.NewProductHandler(db)
			r.Get("/products", middleware.RequirePermission("products:read", productHandler.List))
			r.Post("/products", middleware.RequirePermission("products:create", productHandler.Create))
			r.Get("/products/{id}", middleware.RequirePermission("products:read", productHandler.GetByID))
			r.Put("/products/{id}", middleware.RequirePermission("products:update", productHandler.Update))
			r.Delete("/products/{id}", middleware.RequirePermission("products:delete", productHandler.Delete))

			// Customer management
			customerHandler := handler.NewCustomerHandler(db)
			r.Get("/customers", middleware.RequirePermission("customers:read", customerHandler.List))
			r.Post("/customers", middleware.RequirePermission("customers:create", customerHandler.Create))
			r.Get("/customers/{id}", middleware.RequirePermission("customers:read", customerHandler.GetByID))
			r.Put("/customers/{id}", middleware.RequirePermission("customers:update", customerHandler.Update))
			r.Delete("/customers/{id}", middleware.RequirePermission("customers:delete", customerHandler.Delete))

			// Supplier management
			supplierHandler := handler.NewSupplierHandler(db)
			r.Get("/suppliers", middleware.RequirePermission("suppliers:read", supplierHandler.List))
			r.Post("/suppliers", middleware.RequirePermission("suppliers:create", supplierHandler.Create))
			r.Get("/suppliers/{id}", middleware.RequirePermission("suppliers:read", supplierHandler.GetByID))
			r.Put("/suppliers/{id}", middleware.RequirePermission("suppliers:update", supplierHandler.Update))
			r.Delete("/suppliers/{id}", middleware.RequirePermission("suppliers:delete", supplierHandler.Delete))

			// Purchase Order management
			poHandler := handler.NewPurchaseOrderHandler(db)
			r.Get("/purchase-orders", middleware.RequirePermission("purchases:read", poHandler.List))
			r.Post("/purchase-orders", middleware.RequirePermission("purchases:create", poHandler.Create))
			r.Get("/purchase-orders/{id}", middleware.RequirePermission("purchases:read", poHandler.GetByID))
			r.Put("/purchase-orders/{id}", middleware.RequirePermission("purchases:update", poHandler.Update))
			r.Delete("/purchase-orders/{id}", middleware.RequirePermission("purchases:delete", poHandler.Delete))
			r.Patch("/purchase-orders/{id}/status", middleware.RequirePermission("purchases:update", poHandler.UpdateStatus))

			// Goods Receipt
			grHandler := handler.NewGoodsReceiptHandler(db)
			r.Get("/goods-receipts", middleware.RequirePermission("purchases:read", grHandler.List))
			r.Post("/goods-receipts", middleware.RequirePermission("purchases:create", grHandler.Create))
			r.Get("/goods-receipts/{id}", middleware.RequirePermission("purchases:read", grHandler.GetByID))
			r.Put("/goods-receipts/{id}", middleware.RequirePermission("purchases:update", grHandler.Update))
			r.Delete("/goods-receipts/{id}", middleware.RequirePermission("purchases:delete", grHandler.Delete))

			// Purchase Return
			prHandler := handler.NewPurchaseReturnHandler(db)
			r.Get("/purchase-returns", middleware.RequirePermission("purchases:read", prHandler.List))
			r.Post("/purchase-returns", middleware.RequirePermission("purchases:create", prHandler.Create))
			r.Get("/purchase-returns/{id}", middleware.RequirePermission("purchases:read", prHandler.GetByID))
			r.Put("/purchase-returns/{id}", middleware.RequirePermission("purchases:update", prHandler.Update))
			r.Delete("/purchase-returns/{id}", middleware.RequirePermission("purchases:delete", prHandler.Delete))
			r.Patch("/purchase-returns/{id}/status", middleware.RequirePermission("purchases:approve", prHandler.UpdateStatus))

			// Warehouse management
			warehouseHandler := handler.NewWarehouseHandler(db)
			r.Get("/warehouses", middleware.RequirePermission("inventory:read", warehouseHandler.List))
			r.Post("/warehouses", middleware.RequirePermission("inventory:create", warehouseHandler.Create))
			r.Get("/warehouses/{id}", middleware.RequirePermission("inventory:read", warehouseHandler.GetByID))
			r.Put("/warehouses/{id}", middleware.RequirePermission("inventory:update", warehouseHandler.Update))
			r.Delete("/warehouses/{id}", middleware.RequirePermission("inventory:delete", warehouseHandler.Delete))

			// Inventory management
			inventoryHandler := handler.NewInventoryHandler(db)
			r.Get("/inventory", middleware.RequirePermission("inventory:read", inventoryHandler.List))
			r.Get("/inventory/movements", middleware.RequirePermission("inventory:read", inventoryHandler.Movements))
			r.Post("/inventory/adjustments", middleware.RequirePermission("inventory:create", inventoryHandler.Adjustment))
			r.Get("/inventory/opening-stocks", middleware.RequirePermission("inventory:read", inventoryHandler.ListOpeningStocks))
			r.Post("/inventory/opening-stocks", middleware.RequirePermission("inventory:create", inventoryHandler.OpeningStock))
			r.Delete("/inventory/opening-stocks/{id}", middleware.RequirePermission("inventory:delete", inventoryHandler.DeleteOpeningStock))

			// Sales Order management
			soHandler := handler.NewSalesOrderHandler(db)
			r.Get("/sales-orders", middleware.RequirePermission("sales:read", soHandler.List))
			r.Post("/sales-orders", middleware.RequirePermission("sales:create", soHandler.Create))
			r.Get("/sales-orders/{id}", middleware.RequirePermission("sales:read", soHandler.GetByID))
			r.Put("/sales-orders/{id}", middleware.RequirePermission("sales:update", soHandler.Update))
			r.Delete("/sales-orders/{id}", middleware.RequirePermission("sales:delete", soHandler.Delete))
			r.Patch("/sales-orders/{id}/status", middleware.RequirePermission("sales:update", soHandler.UpdateStatus))

			// Sales Return
			srHandler := handler.NewSalesReturnHandler(db)
			r.Get("/sales-returns", middleware.RequirePermission("sales:read", srHandler.List))
			r.Post("/sales-returns", middleware.RequirePermission("sales:create", srHandler.Create))
			r.Get("/sales-returns/{id}", middleware.RequirePermission("sales:read", srHandler.GetByID))
			r.Put("/sales-returns/{id}", middleware.RequirePermission("sales:update", srHandler.Update))
			r.Delete("/sales-returns/{id}", middleware.RequirePermission("sales:delete", srHandler.Delete))
			r.Patch("/sales-returns/{id}/status", middleware.RequirePermission("sales:approve", srHandler.UpdateStatus))

			// Tax rates (dynamic annual/period VAT configuration)
			taxHandler := handler.NewTaxHandler(db)
			r.Get("/taxes", middleware.RequirePermission("finance:read", taxHandler.List))
			r.Post("/taxes", middleware.RequirePermission("finance:create", taxHandler.Create))
			r.Get("/taxes/{id}", middleware.RequirePermission("finance:read", taxHandler.GetByID))
			r.Put("/taxes/{id}", middleware.RequirePermission("finance:update", taxHandler.Update))
			r.Delete("/taxes/{id}", middleware.RequirePermission("finance:delete", taxHandler.Delete))

			// Finance - Chart of Accounts
			financeHandler := handler.NewFinanceHandler(db)
			r.Get("/accounts", middleware.RequirePermission("finance:read", financeHandler.ListAccounts))
			r.Post("/accounts", middleware.RequirePermission("finance:create", financeHandler.CreateAccount))
			r.Get("/accounts/{id}", middleware.RequirePermission("finance:read", financeHandler.GetAccount))
			r.Put("/accounts/{id}", middleware.RequirePermission("finance:update", financeHandler.UpdateAccount))
			r.Delete("/accounts/{id}", middleware.RequirePermission("finance:delete", financeHandler.DeleteAccount))

			// Journal entries
			r.Get("/journal-entries", middleware.RequirePermission("finance:read", financeHandler.ListJournalEntries))
			r.Post("/journal-entries", middleware.RequirePermission("finance:create", financeHandler.CreateJournalEntry))
			r.Get("/journal-entries/{id}", middleware.RequirePermission("finance:read", financeHandler.GetJournalEntry))
			r.Put("/journal-entries/{id}", middleware.RequirePermission("finance:update", financeHandler.UpdateJournalEntry))
			r.Delete("/journal-entries/{id}", middleware.RequirePermission("finance:delete", financeHandler.DeleteJournalEntry))

			// Opening balance (saldo awal)
			r.Get("/opening-balance", middleware.RequirePermission("finance:read", financeHandler.ListOpeningBalances))
			r.Post("/opening-balance", middleware.RequirePermission("finance:create", financeHandler.CreateOpeningBalance))
			r.Get("/opening-balance/{id}", middleware.RequirePermission("finance:read", financeHandler.GetOpeningBalance))
			r.Put("/opening-balance/{id}", middleware.RequirePermission("finance:update", financeHandler.UpdateOpeningBalance))
			r.Delete("/opening-balance/{id}", middleware.RequirePermission("finance:delete", financeHandler.DeleteOpeningBalance))

			// Payments
			paymentHandler := handler.NewPaymentHandler(db)
			r.Get("/payments", middleware.RequirePermission("finance:read", paymentHandler.List))
			r.Post("/payments", middleware.RequirePermission("finance:create", paymentHandler.Create))
			r.Get("/payments/{id}", middleware.RequirePermission("finance:read", paymentHandler.GetByID))
			r.Put("/payments/{id}", middleware.RequirePermission("finance:update", paymentHandler.Update))
			r.Patch("/payments/{id}/status", middleware.RequirePermission("finance:approve", paymentHandler.Approve))
			r.Delete("/payments/{id}", middleware.RequirePermission("finance:delete", paymentHandler.Delete))

			// Return Refunds
			refundHandler := handler.NewReturnRefundHandler(db)
			r.Get("/return-refunds", middleware.RequirePermission("finance:read", refundHandler.List))
			r.Post("/return-refunds", middleware.RequirePermission("finance:create", refundHandler.Create))
			r.Get("/return-refunds/{id}", middleware.RequirePermission("finance:read", refundHandler.GetByID))
			r.Put("/return-refunds/{id}", middleware.RequirePermission("finance:update", refundHandler.Update))
			r.Delete("/return-refunds/{id}", middleware.RequirePermission("finance:delete", refundHandler.Delete))

			// Accounts Payable / Receivable
			r.Get("/accounts-payable", middleware.RequirePermission("finance:read", financeHandler.ListAP))
			r.Get("/accounts-receivable", middleware.RequirePermission("finance:read", financeHandler.ListAR))

			// Reports
			reportHandler := handler.NewReportHandler(db)
			r.Get("/reports/sales", middleware.RequirePermission("reports:read", reportHandler.SalesReport))
			r.Get("/reports/purchases", middleware.RequirePermission("reports:read", reportHandler.PurchaseReport))
			r.Get("/reports/inventory", middleware.RequirePermission("reports:read", reportHandler.InventoryReport))
			r.Get("/reports/stock-movements", middleware.RequirePermission("reports:read", reportHandler.StockMovementReport))
			r.Get("/reports/accounts-payable", middleware.RequirePermission("reports:read", reportHandler.APReport))
			r.Get("/reports/accounts-receivable", middleware.RequirePermission("reports:read", reportHandler.ARReport))
			r.Get("/reports/cash-flow", middleware.RequirePermission("reports:read", reportHandler.CashFlowReport))
			r.Get("/reports/profit-loss", middleware.RequirePermission("reports:read", reportHandler.ProfitLossReport))
			r.Get("/reports/balance-sheet", middleware.RequirePermission("reports:read", reportHandler.BalanceSheetReport))
			r.Get("/reports/returns", middleware.RequirePermission("reports:read", reportHandler.ReturnReport))

			// ============================================================
			// HRIS MODULES (schema hr, multi-company via RLS)
			// ============================================================
			hr := handler.NewHRHandler(db)

			// Organization
			r.Get("/hr/departments", middleware.RequirePermission("hr:organization:read", hr.ListDepartments))
			r.Post("/hr/departments", middleware.RequirePermission("hr:organization:manage", hr.CreateDepartment))
			r.Get("/hr/departments/{id}", middleware.RequirePermission("hr:organization:read", hr.GetDepartment))
			r.Put("/hr/departments/{id}", middleware.RequirePermission("hr:organization:manage", hr.UpdateDepartment))
			r.Delete("/hr/departments/{id}", middleware.RequirePermission("hr:organization:manage", hr.DeleteDepartment))

			r.Get("/hr/jobs", middleware.RequirePermission("hr:organization:read", hr.ListJobs))
			r.Post("/hr/jobs", middleware.RequirePermission("hr:organization:manage", hr.CreateJob))
			r.Get("/hr/jobs/{id}", middleware.RequirePermission("hr:organization:read", hr.GetJob))
			r.Put("/hr/jobs/{id}", middleware.RequirePermission("hr:organization:manage", hr.UpdateJob))
			r.Delete("/hr/jobs/{id}", middleware.RequirePermission("hr:organization:manage", hr.DeleteJob))

			r.Get("/hr/locations", middleware.RequirePermission("hr:organization:read", hr.ListLocations))
			r.Post("/hr/locations", middleware.RequirePermission("hr:organization:manage", hr.CreateLocation))
			r.Get("/hr/locations/{id}", middleware.RequirePermission("hr:organization:read", hr.GetLocation))
			r.Put("/hr/locations/{id}", middleware.RequirePermission("hr:organization:manage", hr.UpdateLocation))
			r.Delete("/hr/locations/{id}", middleware.RequirePermission("hr:organization:manage", hr.DeleteLocation))

			r.Get("/hr/shifts", middleware.RequirePermission("hr:organization:read", hr.ListShifts))
			r.Post("/hr/shifts", middleware.RequirePermission("hr:organization:manage", hr.CreateShift))
			r.Get("/hr/shifts/{id}", middleware.RequirePermission("hr:organization:read", hr.GetShift))
			r.Put("/hr/shifts/{id}", middleware.RequirePermission("hr:organization:manage", hr.UpdateShift))
			r.Delete("/hr/shifts/{id}", middleware.RequirePermission("hr:organization:manage", hr.DeleteShift))

			// Employees & effective-dated assignments
			r.Get("/hr/workers", middleware.RequirePermission("hr:employees:read", hr.ListWorkers))
			r.Post("/hr/workers", middleware.RequirePermission("hr:employees:create", hr.CreateWorker))
			r.Get("/hr/workers/{id}", middleware.RequirePermission("hr:employees:read", hr.GetWorker))
			r.Put("/hr/workers/{id}", middleware.RequirePermission("hr:employees:update", hr.UpdateWorker))
			r.Delete("/hr/workers/{id}", middleware.RequirePermission("hr:employees:delete", hr.DeleteWorker))
			r.Get("/hr/workers/{id}/assignments", middleware.RequirePermission("hr:employees:read", hr.ListAssignments))
			r.Post("/hr/workers/{id}/assignments", middleware.RequirePermission("hr:employees:update", hr.CreateAssignment))

			// Attendance (web-only; GPS/QR/fingerprint sengaja tidak dipakai)
			r.Post("/hr/attendance/clock-in", hr.ClockIn)
			r.Post("/hr/attendance/clock-out", hr.ClockOut)
			r.Get("/hr/attendance/my/timesheets", hr.MyTimesheets)
			r.Get("/hr/attendance/my/today", hr.MyToday)
			r.Get("/hr/attendance/timesheets", middleware.RequirePermission("hr:attendance:read", hr.ListTimesheets))
			r.Get("/hr/attendance/timesheets/{id}", middleware.RequirePermission("hr:attendance:read", hr.GetTimesheet))
			r.Post("/hr/attendance/timesheets/{id}/finalize", middleware.RequirePermission("hr:attendance:manage", hr.FinalizeTimesheet))
			r.Get("/hr/attendance/events", middleware.RequirePermission("hr:attendance:read", hr.ListTimeEvents))

			// Leave management
			r.Get("/hr/leave/types", middleware.RequirePermission("hr:leave:read", hr.ListLeaveTypes))
			r.Post("/hr/leave/types", middleware.RequirePermission("hr:leave:manage", hr.CreateLeaveType))
			r.Put("/hr/leave/types/{id}", middleware.RequirePermission("hr:leave:manage", hr.UpdateLeaveType))
			r.Delete("/hr/leave/types/{id}", middleware.RequirePermission("hr:leave:manage", hr.DeleteLeaveType))
			r.Get("/hr/leave/requests", middleware.RequirePermission("hr:leave:read", hr.ListLeaveRequests))
			r.Post("/hr/leave/requests", middleware.RequirePermission("hr:leave:manage", hr.CreateLeaveRequest))
			r.Post("/hr/leave/requests/{id}/approve", middleware.RequirePermission("hr:leave:approve", hr.ApproveLeaveRequest))
			r.Post("/hr/leave/requests/{id}/reject", middleware.RequirePermission("hr:leave:approve", hr.RejectLeaveRequest))
			r.Post("/hr/leave/requests/{id}/cancel", hr.CancelLeaveRequest)
			r.Get("/hr/leave/balances", middleware.RequirePermission("hr:leave:read", hr.LeaveBalances))

			// Payroll (PPh 21 + BPJS; bank export disimulasikan)
			r.Get("/hr/payroll/components", middleware.RequirePermission("hr:payroll:read", hr.ListPayComponents))
			r.Post("/hr/payroll/components", middleware.RequirePermission("hr:payroll:manage", hr.CreatePayComponent))
			r.Put("/hr/payroll/components/{id}", middleware.RequirePermission("hr:payroll:manage", hr.UpdatePayComponent))
			r.Delete("/hr/payroll/components/{id}", middleware.RequirePermission("hr:payroll:manage", hr.DeletePayComponent))
			r.Get("/hr/payroll/compensations", middleware.RequirePermission("hr:payroll:read", hr.ListCompensations))
			r.Post("/hr/payroll/compensations", middleware.RequirePermission("hr:payroll:manage", hr.CreateCompensation))
			r.Delete("/hr/payroll/compensations/{id}", middleware.RequirePermission("hr:payroll:manage", hr.DeleteCompensation))
			r.Get("/hr/payroll/settings", middleware.RequirePermission("hr:payroll:read", hr.GetPayrollSettings))
			r.Put("/hr/payroll/settings", middleware.RequirePermission("hr:payroll:manage", hr.UpdatePayrollSettings))
			r.Get("/hr/payroll/tax-brackets", middleware.RequirePermission("hr:payroll:read", hr.GetIncomeTaxBrackets))
			r.Put("/hr/payroll/tax-brackets", middleware.RequirePermission("hr:payroll:manage", hr.ReplaceIncomeTaxBrackets))
			r.Get("/hr/payroll/runs", middleware.RequirePermission("hr:payroll:read", hr.ListPayrollRuns))
			r.Post("/hr/payroll/runs", middleware.RequirePermission("hr:payroll:manage", hr.CreatePayrollRun))
			r.Get("/hr/payroll/runs/{id}", middleware.RequirePermission("hr:payroll:read", hr.GetPayrollRun))
			r.Post("/hr/payroll/runs/{id}/calculate", middleware.RequirePermission("hr:payroll:manage", hr.CalculatePayrollRun))
			r.Post("/hr/payroll/runs/{id}/approve", middleware.RequirePermission("hr:payroll:approve", hr.ApprovePayrollRun))
			r.Post("/hr/payroll/runs/{id}/disburse", middleware.RequirePermission("hr:payroll:approve", hr.DisbursePayrollRun))
			r.Get("/hr/payroll/runs/{id}/disbursement", middleware.RequirePermission("hr:payroll:read", hr.GetDisbursement))
			r.Get("/hr/payroll/payslips", middleware.RequirePermission("hr:payroll:read", hr.ListPayslips))
			r.Get("/hr/payroll/payslips/{id}", middleware.RequirePermission("hr:payroll:read", hr.GetPayslip))
			r.Get("/hr/outbox", middleware.RequirePermission("hr:reports:read", hr.ListOutboxEvents))

			// Employee Self-Service (tersedia untuk semua role ERP yang terautentikasi)
			r.Get("/ess/summary", hr.ESSSummary)
			r.Get("/ess/profile", hr.ESSProfile)
			r.Put("/ess/profile", hr.UpdateESSProfile)
			r.Get("/ess/leave/types", hr.ListLeaveTypes)
			r.Get("/ess/leave/requests", hr.MyLeaveRequests)
			r.Post("/ess/leave/requests", hr.CreateLeaveRequest)
			r.Get("/ess/leave/balances", hr.MyLeaveBalances)
			r.Get("/ess/payslips", hr.MyPayslips)
			r.Get("/ess/payslips/{id}", hr.MyPayslip)
			r.Get("/ess/notifications", hr.ListNotifications)
			r.Post("/ess/notifications/{id}/read", hr.MarkNotificationRead)
			r.Post("/ess/notifications/read-all", hr.MarkAllNotificationsRead)
		})
	})

	return r
}
