package http

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"inventory/backend/internal/usecase"
)

type ItemHandler struct {
	uc *usecase.ItemUsecase
}

func NewItemHandler(uc *usecase.ItemUsecase) *ItemHandler {
	return &ItemHandler{uc: uc}
}

func (h *ItemHandler) Create(c *fiber.Ctx) error {
	var req createItemRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	req.SKU = strings.TrimSpace(req.SKU)
	req.Name = strings.TrimSpace(req.Name)
	req.Unit = strings.TrimSpace(req.Unit)
	if req.SKU == "" || req.Name == "" || req.Unit == "" {
		return respondValidationError(c, "sku, name, and unit are required")
	}

	i, err := h.uc.Create(c.UserContext(), req.SKU, req.Name, req.Unit)
	if err != nil {
		return mapError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(toItemResponse(*i))
}

func (h *ItemHandler) List(c *fiber.Ctx) error {
	items, err := h.uc.List(c.UserContext())
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]itemResponse, len(items))
	for i, it := range items {
		resp[i] = toItemResponse(it)
	}
	return c.JSON(resp)
}
