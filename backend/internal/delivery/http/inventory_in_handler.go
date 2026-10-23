package http

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

const dateLayout = "2006-01-02"

type InventoryInHandler struct {
	uc       *usecase.InventoryInUsecase
	postUC   *usecase.InventoryInPostUsecase
	cancelUC *usecase.InventoryInCancelUsecase
}

func NewInventoryInHandler(uc *usecase.InventoryInUsecase, postUC *usecase.InventoryInPostUsecase, cancelUC *usecase.InventoryInCancelUsecase) *InventoryInHandler {
	return &InventoryInHandler{uc: uc, postUC: postUC, cancelUC: cancelUC}
}

func (h *InventoryInHandler) Create(c *fiber.Ctx) error {
	var req inventoryInRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	in, validationErr := buildInventoryInFromRequest(req)
	if validationErr != "" {
		return respondValidationError(c, validationErr)
	}

	created, err := h.uc.Create(c.UserContext(), in)
	if err != nil {
		return mapError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(toInventoryInResponse(*created))
}

func (h *InventoryInHandler) Get(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	in, err := h.uc.Get(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryInResponse(*in))
}

func (h *InventoryInHandler) List(c *fiber.Ctx) error {
	filter, err := parseDocumentFilter(c)
	if err != nil {
		return respondValidationError(c, err.Error())
	}

	docs, total, err := h.uc.List(c.UserContext(), filter)
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]inventoryInResponse, len(docs))
	for i, d := range docs {
		resp[i] = toInventoryInResponse(d)
	}

	lastPage := max((total+filter.PerPage-1)/filter.PerPage, 1)
	return c.JSON(inventoryInListResponse{
		Data:     resp,
		Total:    total,
		Page:     filter.Page,
		PerPage:  filter.PerPage,
		LastPage: lastPage,
	})
}

func (h *InventoryInHandler) Update(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	var req inventoryInRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	in, validationErr := buildInventoryInFromRequest(req)
	if validationErr != "" {
		return respondValidationError(c, validationErr)
	}

	updated, err := h.uc.Update(c.UserContext(), id, in.ReferenceNumber, in.WarehouseID, in.DocDate, in.Note, in.Lines)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryInResponse(*updated))
}

func (h *InventoryInHandler) Delete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	if err := h.uc.Delete(c.UserContext(), id); err != nil {
		return mapError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *InventoryInHandler) Post(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	posted, err := h.postUC.Post(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryInResponse(*posted))
}

func (h *InventoryInHandler) Cancel(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	cancelled, err := h.cancelUC.Cancel(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryInResponse(*cancelled))
}

// buildInventoryInFromRequest validates and converts the request DTO into a
// domain.InventoryIn. It returns a non-empty message on validation failure.
func buildInventoryInFromRequest(req inventoryInRequest) (*domain.InventoryIn, string) {
	req.ReferenceNumber = strings.TrimSpace(req.ReferenceNumber)
	if req.ReferenceNumber == "" {
		return nil, "reference_number is required"
	}
	if req.WarehouseID == uuid.Nil {
		return nil, "warehouse_id is required"
	}
	docDate, err := time.Parse(dateLayout, req.DocDate)
	if err != nil {
		return nil, "doc_date must be in YYYY-MM-DD format"
	}
	if len(req.Lines) == 0 {
		return nil, "at least one line item is required"
	}

	lines := make([]domain.InventoryInLine, len(req.Lines))
	for i, l := range req.Lines {
		if l.ItemID == uuid.Nil {
			return nil, "line item_id is required"
		}
		if l.Quantity <= 0 {
			return nil, "line quantity must be greater than 0"
		}
		lines[i] = domain.InventoryInLine{ItemID: l.ItemID, Quantity: l.Quantity, UnitCost: l.UnitCost}
	}

	return &domain.InventoryIn{
		ReferenceNumber: req.ReferenceNumber,
		WarehouseID:     req.WarehouseID,
		DocDate:         docDate,
		Note:            req.Note,
		Lines:           lines,
	}, ""
}

// parseDocumentFilter reads status/warehouse_id/date_from/date_to/page/
// per_page query params into a domain.DocumentFilter, applying pagination
// defaults (page=1, per_page=20).
func parseDocumentFilter(c *fiber.Ctx) (domain.DocumentFilter, error) {
	var filter domain.DocumentFilter

	if s := c.Query("status"); s != "" {
		status := domain.DocumentStatus(s)
		filter.Status = &status
	}
	if s := c.Query("warehouse_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return filter, fmt.Errorf("invalid warehouse_id")
		}
		filter.WarehouseID = &id
	}
	if s := c.Query("date_from"); s != "" {
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			return filter, fmt.Errorf("invalid date_from, expected YYYY-MM-DD")
		}
		filter.DateFrom = &d
	}
	if s := c.Query("date_to"); s != "" {
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			return filter, fmt.Errorf("invalid date_to, expected YYYY-MM-DD")
		}
		filter.DateTo = &d
	}

	filter.Page = 1
	if s := c.Query("page"); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 {
			return filter, fmt.Errorf("invalid page")
		}
		filter.Page = p
	}
	filter.PerPage = 20
	if s := c.Query("per_page"); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 {
			return filter, fmt.Errorf("invalid per_page")
		}
		filter.PerPage = p
	}

	return filter, nil
}
