package apperrors

import "errors"

var (
	ErrNotFound     = errors.New("task not found")
	ErrInvalidInput = errors.New("invalid task input")
	ErrInvalidID    = errors.New("invalid task id")
	ErrMissingID    = errors.New("missing task id")
)
