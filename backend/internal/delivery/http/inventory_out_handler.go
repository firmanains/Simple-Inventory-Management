package http

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type InventoryOutHandler struct {
	uc       *usecase.InventoryOutUsecase
	postUC   *usecase.InventoryOutPostUsecase
	cancelUC *usecase.InventoryOutCancelUsecase
}

func NewInventoryOutHandler(uc *usecase.InventoryOutUsecase, postUC *usecase.InventoryOutPostUsecase, cancelUC *usecase.InventoryOutCancelUsecase) *InventoryOutHandler {
	return &InventoryOutHandler{uc: uc, postUC: postUC, cancelUC: cancelUC}
}

func (h *InventoryOutHandler) Create(c *fiber.Ctx) error {
	var req inventoryOutRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	out, validationErr := buildInventoryOutFromRequest(req)
	if validationErr != "" {
		return respondValidationError(c, validationErr)
	}

	created, err := h.uc.Create(c.UserContext(), out)
	if err != nil {
		return mapError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(toInventoryOutResponse(*created))
}

func (h *InventoryOutHandler) Get(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	out, err := h.uc.Get(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}

	resp := toInventoryOutResponse(*out)
	if out.Status != domain.DocumentStatusDraft {
		lineIDs := make([]uuid.UUID, len(out.Lines))
		for i, l := range out.Lines {
			lineIDs[i] = l.ID
		}
		allocations, err := h.uc.GetLineAllocations(c.UserContext(), lineIDs)
		if err != nil {
			return mapError(c, err)
		}
		attachAllocations(&resp, allocations)
	}
	return c.JSON(resp)
}

func (h *InventoryOutHandler) List(c *fiber.Ctx) error {
	filter, err := parseDocumentFilter(c)
	if err != nil {
		return respondValidationError(c, err.Error())
	}

	docs, total, err := h.uc.List(c.UserContext(), filter)
	if err != nil {
		return mapError(c, err)
	}

	resp := make([]inventoryOutResponse, len(docs))
	for i, d := range docs {
		resp[i] = toInventoryOutResponse(d)
	}

	lastPage := max((total+filter.PerPage-1)/filter.PerPage, 1)
	return c.JSON(inventoryOutListResponse{
		Data:     resp,
		Total:    total,
		Page:     filter.Page,
		PerPage:  filter.PerPage,
		LastPage: lastPage,
	})
}

func (h *InventoryOutHandler) Update(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	var req inventoryOutRequest
	if err := c.BodyParser(&req); err != nil {
		return respondValidationError(c, "invalid request body")
	}

	out, validationErr := buildInventoryOutFromRequest(req)
	if validationErr != "" {
		return respondValidationError(c, validationErr)
	}

	updated, err := h.uc.Update(c.UserContext(), id, out.ReferenceNumber, out.WarehouseID, out.DocDate, out.Note, out.Lines)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryOutResponse(*updated))
}

func (h *InventoryOutHandler) Delete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	if err := h.uc.Delete(c.UserContext(), id); err != nil {
		return mapError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *InventoryOutHandler) Post(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	posted, err := h.postUC.Post(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryOutResponse(*posted))
}

func (h *InventoryOutHandler) Cancel(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return mapError(c, domain.ErrNotFound)
	}

	cancelled, err := h.cancelUC.Cancel(c.UserContext(), id)
	if err != nil {
		return mapError(c, err)
	}
	return c.JSON(toInventoryOutResponse(*cancelled))
}

// buildInventoryOutFromRequest validates and converts the request DTO into a
// domain.InventoryOut. It returns a non-empty message on validation failure.
func buildInventoryOutFromRequest(req inventoryOutRequest) (*domain.InventoryOut, string) {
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

	lines := make([]domain.InventoryOutLine, len(req.Lines))
	for i, l := range req.Lines {
		if l.ItemID == uuid.Nil {
			return nil, "line item_id is required"
		}
		if l.Quantity <= 0 {
			return nil, "line quantity must be greater than 0"
		}
		lines[i] = domain.InventoryOutLine{ItemID: l.ItemID, Quantity: l.Quantity}
	}

	return &domain.InventoryOut{
		ReferenceNumber: req.ReferenceNumber,
		WarehouseID:     req.WarehouseID,
		DocDate:         docDate,
		Note:            req.Note,
		Lines:           lines,
	}, ""
}
