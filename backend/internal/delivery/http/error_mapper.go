package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"inventory/backend/internal/domain"
)

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// mapError is the single place domain errors are translated to HTTP status
// + error code (PRD.md §5). It never string-matches err.Error() — only
// sentinel/typed domain errors; *pq.Error is already handled at the
// repository layer before it ever reaches here.
func mapError(c *fiber.Ctx, err error) error {
	var insufficientStock *domain.ErrInsufficientStock

	switch {
	case errors.Is(err, domain.ErrNotFound):
		return respondError(c, fiber.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrDuplicateReference):
		return respondError(c, fiber.StatusConflict, "DUPLICATE_REFERENCE", err.Error())
	case errors.Is(err, domain.ErrInvalidStatusTransition):
		return respondError(c, fiber.StatusUnprocessableEntity, "INVALID_STATUS_TRANSITION", err.Error())
	case errors.Is(err, domain.ErrBatchAlreadyConsumed):
		return respondError(c, fiber.StatusUnprocessableEntity, "BATCH_ALREADY_CONSUMED", err.Error())
	case errors.As(err, &insufficientStock):
		return respondError(c, fiber.StatusUnprocessableEntity, "INSUFFICIENT_STOCK", insufficientStock.Error())
	default:
		return respondError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func respondValidationError(c *fiber.Ctx, message string) error {
	return respondError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", message)
}

func respondError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(errorResponse{Error: errorBody{Code: code, Message: message}})
}
