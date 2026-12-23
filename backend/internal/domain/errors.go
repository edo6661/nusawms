package domain

import "errors"

type ErrorCode string

const (
	ErrCodeValidationError          ErrorCode = "VALIDATION_ERROR"
	ErrCodeNotFound                 ErrorCode = "NOT_FOUND"
	ErrCodeLocationCapacityExceeded ErrorCode = "LOCATION_CAPACITY_EXCEEDED"
	ErrCodeInsufficientStock        ErrorCode = "INSUFFICIENT_STOCK"
	ErrCodeOptimisticLockConflict   ErrorCode = "OPTIMISTIC_LOCK_CONFLICT"
	ErrCodeInvalidStateTransition   ErrorCode = "INVALID_STATE_TRANSITION"
	ErrCodeQtyBelowReserved         ErrorCode = "QTY_BELOW_RESERVED"
	ErrCodeCooldownActive           ErrorCode = "COOLDOWN_ACTIVE"
	ErrCodeCourierUnavailable       ErrorCode = "COURIER_UNAVAILABLE"
	ErrCodeInternalError            ErrorCode = "INTERNAL_ERROR"
)

type AppError struct {
	Code       ErrorCode
	Message    string
	HTTPStatus int
	Details    map[string]any
}

func (e *AppError) Error() string {
	return e.Message
}

func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

func NewValidationError(message string, details map[string]any) *AppError {
	return &AppError{
		Code:       ErrCodeValidationError,
		Message:    message,
		HTTPStatus: 400,
		Details:    details,
	}
}

func NewNotFoundError(resource, id string) *AppError {
	return &AppError{
		Code:       ErrCodeNotFound,
		Message:    resource + " not found",
		HTTPStatus: 404,
		Details: map[string]any{
			"resource": resource,
			"id":       id,
		},
	}
}

func NewInternalError(message string) *AppError {
	return &AppError{
		Code:       ErrCodeInternalError,
		Message:    message,
		HTTPStatus: 500,
	}
}
