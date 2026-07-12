package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound                = errors.New("not found")
	ErrDuplicateReference      = errors.New("reference number already exists")
	ErrInvalidStatusTransition = errors.New("invalid status transition")
	ErrBatchAlreadyConsumed    = errors.New("batch already consumed")
)

// ErrInsufficientStock carries Available/Requested so delivery can build the
// PRD.md §5 error message without string-matching err.Error().
type ErrInsufficientStock struct {
	Available int
	Requested int
}

func (e *ErrInsufficientStock) Error() string {
	return fmt.Sprintf("insufficient stock: available %d, requested %d", e.Available, e.Requested)
}
