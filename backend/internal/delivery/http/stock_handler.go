package http

import (
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type StockHandler struct {
	uc *usecase.StockQueryUsecase
}

func NewStockHandler(uc *usecase.StockQueryUsecase) *StockHandler {
	return &StockHandler{uc: uc}
}

func (h *StockHandler) GetItemStock(c *fiber.Ctx) error {
	itemID, err := uuid.Parse(c.Params("item_id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	stock, err := h.uc.GetItemStock(c.UserContext(), itemID)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toItemStockResponse(*stock))
}

func (h *StockHandler) GetWarehouseStock(c *fiber.Ctx) error {
	warehouseID, err := uuid.Parse(c.Params("warehouse_id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	page, perPage, err := parsePagination(c)
	if err != nil {
		return respondValidationError(c, err.Error())
	}

	rows, total, err := h.uc.GetWarehouseStock(c.UserContext(), warehouseID, page, perPage)
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]warehouseStockRowResponse, len(rows))
	for i, r := range rows {
		resp[i] = toWarehouseStockRowResponse(r)
	}

	lastPage := max((total+perPage-1)/perPage, 1)
	return c.JSON(warehouseStockListResponse{
		Data:     resp,
		Total:    total,
		Page:     page,
		PerPage:  perPage,
		LastPage: lastPage,
	})
}

func (h *StockHandler) GetItemMovements(c *fiber.Ctx) error {
	itemID, err := uuid.Parse(c.Params("item_id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	page, perPage, err := parsePagination(c)
	if err != nil {
		return respondValidationError(c, err.Error())
	}

	movements, total, err := h.uc.GetItemMovements(c.UserContext(), itemID, page, perPage)
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]stockMovementResponse, len(movements))
	for i, m := range movements {
		resp[i] = toStockMovementResponse(m)
	}

	lastPage := max((total+perPage-1)/perPage, 1)
	return c.JSON(stockMovementListResponse{
		Data:     resp,
		Total:    total,
		Page:     page,
		PerPage:  perPage,
		LastPage: lastPage,
	})
}

// parsePagination reads page/per_page query params, applying defaults
// (page=1, per_page=20) — shared by the two paginated stock endpoints.
func parsePagination(c *fiber.Ctx) (page, perPage int, err error) {
	page = 1
	if s := c.Query("page"); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 {
			return 0, 0, fmt.Errorf("invalid page")
		}
		page = p
	}
	perPage = 20
	if s := c.Query("per_page"); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 {
			return 0, 0, fmt.Errorf("invalid per_page")
		}
		perPage = p
	}
	return page, perPage, nil
}
