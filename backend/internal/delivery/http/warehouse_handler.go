package http

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"inventory/backend/internal/usecase"
)

type WarehouseHandler struct {
	uc *usecase.WarehouseUsecase
}

func NewWarehouseHandler(uc *usecase.WarehouseUsecase) *WarehouseHandler {
	return &WarehouseHandler{uc: uc}
}

func (h *WarehouseHandler) Create(c *fiber.Ctx) error {
	var req createWarehouseRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if req.Code == "" || req.Name == "" {
		return respondValidationError(c, "code and name are required")
	}

	w, err := h.uc.Create(c.UserContext(), req.Code, req.Name)
	if err != nil {
		return mapError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(toWarehouseResponse(*w))
}

func (h *WarehouseHandler) List(c *fiber.Ctx) error {
	warehouses, err := h.uc.List(c.UserContext())
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]warehouseResponse, len(warehouses))
	for i, w := range warehouses {
		resp[i] = toWarehouseResponse(w)
	}
	return c.JSON(resp)
}
