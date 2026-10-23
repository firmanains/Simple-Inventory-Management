// Package seed populates demo data on first boot, gated by the SEED env var.
package seed

import (
	"context"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/delivery/ws"
	"inventory/backend/internal/domain"
	"inventory/backend/internal/repository/postgres"
	"inventory/backend/internal/usecase"
)

type seedItem struct {
	sku  string
	name string
	unit string
}

type seedLine struct {
	sku      string
	quantity int
	unitCost float64
}

type seedDocument struct {
	referenceNumber string
	warehouseCode   string
	docDate         string // YYYY-MM-DD
	lines           []seedLine
}

var seedWarehouses = []struct{ code, name string }{
	{"WH-JKT", "Jakarta Warehouse"},
	{"WH-SBY", "Surabaya Warehouse"},
}

var seedItems = []seedItem{
	{"SKU-BOLT", "Steel Bolt 10mm", "pcs"},
	{"SKU-NUT", "Steel Nut 10mm", "pcs"},
	{"SKU-WASH", "Steel Washer 10mm", "pcs"},
	{"SKU-SCRW", "Wood Screw 5cm", "pcs"},
	{"SKU-BRKT", "L Bracket", "pcs"},
}

// seedDocuments deliberately posts BOLT in two batches (50 on 2026-06-01,
// 30 on 2026-06-10) matching PRD.md TC-05's own example numbers, so a
// reviewer can post an Out of 60 units and see exactly the FIFO split the
// PRD describes. Every item except WASH gets two dated batches so FIFO is
// visible across most of the catalog; WASH is left single-batch on purpose
// as the "boring" control case. WH-JKT and WH-SBY each hold their own items
// so multi-warehouse scoping is visible without any item overlapping both
// warehouses.
var seedDocuments = []seedDocument{
	{"SEED-IN-0001", "WH-JKT", "2026-06-01", []seedLine{
		{"SKU-BOLT", 50, 1000},
		{"SKU-NUT", 200, 200},
	}},
	{"SEED-IN-0002", "WH-JKT", "2026-06-10", []seedLine{
		{"SKU-BOLT", 30, 1100},
		{"SKU-NUT", 150, 220},
	}},
	{"SEED-IN-0003", "WH-JKT", "2026-06-05", []seedLine{
		{"SKU-WASH", 300, 50},
	}},
	{"SEED-IN-0004", "WH-SBY", "2026-06-02", []seedLine{
		{"SKU-SCRW", 500, 150},
		{"SKU-BRKT", 80, 2500},
	}},
	{"SEED-IN-0005", "WH-SBY", "2026-06-12", []seedLine{
		{"SKU-SCRW", 300, 160},
		{"SKU-BRKT", 60, 2600},
	}},
}

// Run seeds demo data if enabled and the items table is empty. Everything
// is created through the same usecases the API uses (warehouse/item create,
// inventory-in create + post) rather than raw INSERTs, so the seed exercises
// the exact same FIFO batch-birth path a real user would (PLAN.md Phase 12).
func Run(ctx context.Context, db *sqlx.DB, enabled bool) error {
	if !enabled {
		slog.Info("seed skipped", "reason", "SEED=false")
		return nil
	}

	var count int
	if err := db.GetContext(ctx, &count, "SELECT count(*) FROM items"); err != nil {
		return err
	}
	if count > 0 {
		slog.Info("seed skipped", "reason", "items table not empty")
		return nil
	}

	warehouseRepo := postgres.NewWarehouseRepository(db)
	itemRepo := postgres.NewItemRepository(db)
	inRepo := postgres.NewInventoryInRepository(db)
	batchRepo := postgres.NewStockBatchRepository(db)
	balanceRepo := postgres.NewStockBalanceRepository(db)
	movementRepo := postgres.NewStockMovementRepository(db)
	tx := postgres.NewTxManager(db)

	// A hub with zero registered clients broadcasts safely as a no-op; it's
	// the same domain.Broadcaster implementation the real server uses, just
	// with nobody connected yet at seed time.
	broadcaster := ws.NewHub(itemRepo, warehouseRepo)

	warehouseUC := usecase.NewWarehouseUsecase(warehouseRepo)
	itemUC := usecase.NewItemUsecase(itemRepo)
	inUC := usecase.NewInventoryInUsecase(inRepo, tx)
	inPostUC := usecase.NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, tx, broadcaster)

	warehouseByCode := make(map[string]domain.Warehouse, len(seedWarehouses))
	for _, w := range seedWarehouses {
		created, err := warehouseUC.Create(ctx, w.code, w.name)
		if err != nil {
			return err
		}
		warehouseByCode[w.code] = *created
	}

	itemByCode := make(map[string]domain.Item, len(seedItems))
	for _, i := range seedItems {
		created, err := itemUC.Create(ctx, i.sku, i.name, i.unit)
		if err != nil {
			return err
		}
		itemByCode[i.sku] = *created
	}

	for _, doc := range seedDocuments {
		docDate, err := time.Parse("2006-01-02", doc.docDate)
		if err != nil {
			return err
		}

		lines := make([]domain.InventoryInLine, len(doc.lines))
		for i, l := range doc.lines {
			lines[i] = domain.InventoryInLine{
				ItemID:   itemByCode[l.sku].ID,
				Quantity: l.quantity,
				UnitCost: l.unitCost,
			}
		}

		created, err := inUC.Create(ctx, &domain.InventoryIn{
			ReferenceNumber: doc.referenceNumber,
			WarehouseID:     warehouseByCode[doc.warehouseCode].ID,
			DocDate:         docDate,
			Lines:           lines,
		})
		if err != nil {
			return err
		}

		if _, err := inPostUC.Post(ctx, created.ID); err != nil {
			return err
		}
	}

	slog.Info("seed completed",
		"warehouses", len(seedWarehouses),
		"items", len(seedItems),
		"documents", len(seedDocuments),
	)
	return nil
}
