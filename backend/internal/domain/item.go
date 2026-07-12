package domain

import (
	"time"

	"github.com/google/uuid"
)

// Item is master data for a stock-keeping unit. It has no stock field of its
// own — stock is tracked per (item, warehouse) via StockBalance.
type Item struct {
	ID        uuid.UUID
	SKU       string
	Name      string
	Unit      string
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}
