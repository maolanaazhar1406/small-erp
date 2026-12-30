package model

import "time"

type Warehouse struct {
	ID          int       `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Address     string    `json:"address"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateWarehouseRequest struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	Description string `json:"description"`
}

type UpdateWarehouseRequest struct {
	Code        string `json:"code,omitempty"`
	Name        string `json:"name,omitempty"`
	Address     string `json:"address,omitempty"`
	Description string `json:"description,omitempty"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

type Inventory struct {
	ID            int       `json:"id"`
	ProductID     int       `json:"product_id"`
	ProductCode   string    `json:"product_code,omitempty"`
	ProductName   string    `json:"product_name,omitempty"`
	WarehouseID   int       `json:"warehouse_id"`
	WarehouseName string    `json:"warehouse_name,omitempty"`
	Quantity      float64   `json:"quantity"`
	Available     float64   `json:"available_quantity"`
	LastUpdated   time.Time `json:"last_updated"`
}

type StockMovement struct {
	ID            int       `json:"id"`
	ProductID     int       `json:"product_id"`
	ProductName   string    `json:"product_name,omitempty"`
	WarehouseID   int       `json:"warehouse_id"`
	WarehouseName string    `json:"warehouse_name,omitempty"`
	MovementType  string    `json:"movement_type"`
	Quantity      float64   `json:"quantity"`
	ReferenceType string    `json:"reference_type"`
	ReferenceID   int       `json:"reference_id"`
	Notes         string    `json:"notes"`
	CreatedBy     int       `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

type StockAdjustmentRequest struct {
	WarehouseID int     `json:"warehouse_id"`
	ProductID   int     `json:"product_id"`
	Quantity    float64 `json:"quantity"`
	Notes       string  `json:"notes"`
	Reason      string  `json:"reason,omitempty"`
}

type OpeningStockItemRequest struct {
	WarehouseID int     `json:"warehouse_id"`
	ProductID   int     `json:"product_id"`
	Quantity    float64 `json:"quantity"`
	UnitCost    float64 `json:"unit_cost,omitempty"`
}

type CreateOpeningStockRequest struct {
	EntryDate string                    `json:"entry_date"`
	Notes     string                    `json:"notes"`
	Items     []OpeningStockItemRequest `json:"items"`
}

type OpeningStock struct {
	ID        int                       `json:"id"`
	EntryDate string                    `json:"entry_date"`
	Notes     string                    `json:"notes"`
	Items     []OpeningStockItemRequest `json:"items,omitempty"`
}
