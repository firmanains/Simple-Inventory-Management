package http

import (
	"github.com/gofiber/fiber/v2"
	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/delivery/ws"
	"inventory/backend/internal/repository/postgres"
	"inventory/backend/internal/usecase"
)

// RegisterRoutes wires repositories, usecases, and handlers, attaches all
// /api routes to app, and returns the WS hub so main.go can close it during
// graceful shutdown.
func RegisterRoutes(app *fiber.App, db *sqlx.DB) *ws.Hub {
	hub := ws.NewHub(postgres.NewItemRepository(db), postgres.NewWarehouseRepository(db))

	warehouseHandler := NewWarehouseHandler(usecase.NewWarehouseUsecase(postgres.NewWarehouseRepository(db)))
	itemHandler := NewItemHandler(usecase.NewItemUsecase(postgres.NewItemRepository(db)))
	inventoryInHandler := NewInventoryInHandler(
		usecase.NewInventoryInUsecase(
			postgres.NewInventoryInRepository(db),
			postgres.NewTxManager(db),
		),
		usecase.NewInventoryInPostUsecase(
			postgres.NewInventoryInRepository(db),
			postgres.NewStockBatchRepository(db),
			postgres.NewStockBalanceRepository(db),
			postgres.NewStockMovementRepository(db),
			postgres.NewTxManager(db),
			hub,
		),
		usecase.NewInventoryInCancelUsecase(
			postgres.NewInventoryInRepository(db),
			postgres.NewStockBatchRepository(db),
			postgres.NewStockBalanceRepository(db),
			postgres.NewStockMovementRepository(db),
			postgres.NewTxManager(db),
			hub,
		),
	)
	inventoryOutHandler := NewInventoryOutHandler(
		usecase.NewInventoryOutUsecase(
			postgres.NewInventoryOutRepository(db),
			postgres.NewStockAllocationRepository(db),
			postgres.NewStockBatchRepository(db),
			postgres.NewTxManager(db),
		),
		usecase.NewInventoryOutPostUsecase(
			postgres.NewInventoryOutRepository(db),
			postgres.NewStockBatchRepository(db),
			postgres.NewStockBalanceRepository(db),
			postgres.NewStockMovementRepository(db),
			postgres.NewStockAllocationRepository(db),
			postgres.NewTxManager(db),
			hub,
		),
		usecase.NewInventoryOutCancelUsecase(
			postgres.NewInventoryOutRepository(db),
			postgres.NewStockBatchRepository(db),
			postgres.NewStockBalanceRepository(db),
			postgres.NewStockMovementRepository(db),
			postgres.NewStockAllocationRepository(db),
			postgres.NewTxManager(db),
			hub,
		),
	)
	stockHandler := NewStockHandler(usecase.NewStockQueryUsecase(
		postgres.NewItemRepository(db),
		postgres.NewWarehouseRepository(db),
		postgres.NewStockBalanceRepository(db),
		postgres.NewStockMovementRepository(db),
	))

	api := app.Group("/api")

	api.Post("/warehouses", warehouseHandler.Create)
	api.Get("/warehouses", warehouseHandler.List)

	api.Post("/items", itemHandler.Create)
	api.Get("/items", itemHandler.List)

	api.Post("/inventory-ins", inventoryInHandler.Create)
	api.Get("/inventory-ins", inventoryInHandler.List)
	api.Get("/inventory-ins/:id", inventoryInHandler.Get)
	api.Put("/inventory-ins/:id", inventoryInHandler.Update)
	api.Delete("/inventory-ins/:id", inventoryInHandler.Delete)
	api.Post("/inventory-ins/:id/post", inventoryInHandler.Post)
	api.Post("/inventory-ins/:id/cancel", inventoryInHandler.Cancel)

	api.Post("/inventory-outs", inventoryOutHandler.Create)
	api.Get("/inventory-outs", inventoryOutHandler.List)
	api.Get("/inventory-outs/:id", inventoryOutHandler.Get)
	api.Put("/inventory-outs/:id", inventoryOutHandler.Update)
	api.Delete("/inventory-outs/:id", inventoryOutHandler.Delete)
	api.Post("/inventory-outs/:id/post", inventoryOutHandler.Post)
	api.Post("/inventory-outs/:id/cancel", inventoryOutHandler.Cancel)

	api.Get("/items/:item_id/stock", stockHandler.GetItemStock)
	api.Get("/items/:item_id/stock/movements", stockHandler.GetItemMovements)
	api.Get("/warehouses/:warehouse_id/stock", stockHandler.GetWarehouseStock)

	ws.RegisterRoute(api, hub)

	return hub
}
