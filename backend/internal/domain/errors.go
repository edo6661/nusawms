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
	ErrCodeIdempotencyKeyReused     ErrorCode = "IDEMPOTENCY_KEY_REUSED"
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

// WithReasonCode adds a stable code clients can translate, details.reason stays for humans
func (e *AppError) WithReasonCode(code string) *AppError {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details["reason_code"] = code
	return e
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

func NewLocationCapacityExceededError(locationCode string, maxCapacity, currentOccupancy, incomingQty int) *AppError {
	return &AppError{
		Code:       ErrCodeLocationCapacityExceeded,
		Message:    "location capacity exceeded for " + locationCode,
		HTTPStatus: 409,
		Details: map[string]any{
			"location_code":     locationCode,
			"max_capacity":      maxCapacity,
			"current_occupancy": currentOccupancy,
			"incoming_qty":      incomingQty,
		},
	}
}

func NewOptimisticLockConflictError(batchID string, expectedVersion, currentVersion int) *AppError {
	return &AppError{
		Code:       ErrCodeOptimisticLockConflict,
		Message:    "concurrent modification detected for batch",
		HTTPStatus: 409,
		Details: map[string]any{
			"batch_id":         batchID,
			"expected_version": expectedVersion,
			"current_version":  currentVersion,
		},
	}
}

func NewInvalidStateTransitionError(resource, currentStatus, targetStatus, reason string) *AppError {
	details := map[string]any{
		"resource":       resource,
		"current_status": currentStatus,
		"target_status":  targetStatus,
	}
	if reason != "" {
		details["reason"] = reason
	}
	return &AppError{
		Code:       ErrCodeInvalidStateTransition,
		Message:    "invalid state transition from " + currentStatus + " to " + targetStatus,
		HTTPStatus: 409,
		Details:    details,
	}
}

func NewQtyBelowReservedError(batchID string, qtyOnHand, qtyReserved int) *AppError {
	return &AppError{
		Code:       ErrCodeQtyBelowReserved,
		Message:    "qty_on_hand cannot be lower than qty_reserved",
		HTTPStatus: 422,
		Details: map[string]any{
			"batch_id":     batchID,
			"qty_on_hand":  qtyOnHand,
			"qty_reserved": qtyReserved,
		},
	}
}

func NewInsufficientStockError(productID, sku string, requested, available int) *AppError {
	return &AppError{
		Code:       ErrCodeInsufficientStock,
		Message:    "available stock is not enough for " + sku,
		HTTPStatus: 409,
		Details: map[string]any{
			"product_id": productID,
			"sku":        sku,
			"requested":  requested,
			"available":  available,
		},
	}
}

func NewCooldownActiveError(action string, retryAfterSeconds int) *AppError {
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}
	return &AppError{
		Code:       ErrCodeCooldownActive,
		Message:    "chaos action is on cooldown",
		HTTPStatus: 429,
		Details: map[string]any{
			"action":              action,
			"retry_after_seconds": retryAfterSeconds,
		},
	}
}

func NewIdempotencyKeyReusedError(orderNo string) *AppError {
	return &AppError{
		Code:       ErrCodeIdempotencyKeyReused,
		Message:    "idempotency key was already used for a different order",
		HTTPStatus: 422,
		Details:    map[string]any{"order_no": orderNo},
	}
}

func NewCourierUnavailableError(breakerState CircuitBreakerState, mode CourierChaosMode) *AppError {
	message := "courier service is currently unavailable"
	if mode != CourierChaosModeHealthy {
		message = "simulated courier fault (" + string(mode) + ") is active"
	}
	return &AppError{
		Code:       ErrCodeCourierUnavailable,
		Message:    message,
		HTTPStatus: 503,
		Details: map[string]any{
			"breaker_state": string(breakerState),
			"mode":          string(mode),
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
