package domain

type LocationType string

const (
	LocationTypeStorage LocationType = "STORAGE"
	LocationTypePacking LocationType = "PACKING"
)

func (t LocationType) IsValid() bool {
	return t == LocationTypeStorage || t == LocationTypePacking
}

type BatchStatus string

const (
	BatchStatusAvailable BatchStatus = "AVAILABLE"
	BatchStatusHold      BatchStatus = "HOLD"
)

func (s BatchStatus) IsValid() bool {
	return s == BatchStatusAvailable || s == BatchStatusHold
}

type MovementType string

const (
	MovementTypeReceivePutaway MovementType = "RECEIVE_PUTAWAY"
	MovementTypeReserve        MovementType = "RESERVE"
	MovementTypeRelease        MovementType = "RELEASE"
	MovementTypeDispatch       MovementType = "DISPATCH"
	MovementTypeOpnameAdj      MovementType = "OPNAME_ADJ"
	MovementTypeStatusChange   MovementType = "STATUS_CHANGE"
)

func (m MovementType) IsValid() bool {
	switch m {
	case MovementTypeReceivePutaway,
		MovementTypeReserve,
		MovementTypeRelease,
		MovementTypeDispatch,
		MovementTypeOpnameAdj,
		MovementTypeStatusChange:
		return true
	default:
		return false
	}
}

type OutboundOrderStatus string

const (
	OutboundOrderStatusPending    OutboundOrderStatus = "PENDING"
	OutboundOrderStatusAllocated  OutboundOrderStatus = "ALLOCATED"
	OutboundOrderStatusPicked     OutboundOrderStatus = "PICKED"
	OutboundOrderStatusDispatched OutboundOrderStatus = "DISPATCHED"
	OutboundOrderStatusCancelled  OutboundOrderStatus = "CANCELLED"
)

func (s OutboundOrderStatus) IsValid() bool {
	switch s {
	case OutboundOrderStatusPending,
		OutboundOrderStatusAllocated,
		OutboundOrderStatusPicked,
		OutboundOrderStatusDispatched,
		OutboundOrderStatusCancelled:
		return true
	default:
		return false
	}
}

type OutboundAllocationStatus string

const (
	OutboundAllocationStatusReserved   OutboundAllocationStatus = "RESERVED"
	OutboundAllocationStatusPicked     OutboundAllocationStatus = "PICKED"
	OutboundAllocationStatusReleased   OutboundAllocationStatus = "RELEASED"
	OutboundAllocationStatusDispatched OutboundAllocationStatus = "DISPATCHED"
)

type OutboxEventStatus string

const (
	OutboxEventStatusPending   OutboxEventStatus = "PENDING"
	OutboxEventStatusPublished OutboxEventStatus = "PUBLISHED"
	OutboxEventStatusFailed    OutboxEventStatus = "FAILED"
)

type OutboxEventType string

const (
	OutboxEventTypeOutboundDispatched OutboxEventType = "outbound.dispatched"
	OutboxEventTypeChaosPoisonPill    OutboxEventType = "chaos.poison_pill"
)

type DeadLetterEventStatus string

const (
	DeadLetterEventStatusPendingReplay DeadLetterEventStatus = "PENDING_REPLAY"
	DeadLetterEventStatusReplayed      DeadLetterEventStatus = "REPLAYED"
	DeadLetterEventStatusDiscarded     DeadLetterEventStatus = "DISCARDED"
)

func (s DeadLetterEventStatus) IsValid() bool {
	return s == DeadLetterEventStatusPendingReplay ||
		s == DeadLetterEventStatusReplayed ||
		s == DeadLetterEventStatusDiscarded
}

type CourierChaosMode string

const (
	CourierChaosModeHealthy CourierChaosMode = "HEALTHY"
	CourierChaosModeError   CourierChaosMode = "ERROR"
	CourierChaosModeDelay5S CourierChaosMode = "DELAY_5S"
)

func (m CourierChaosMode) IsValid() bool {
	return m == CourierChaosModeHealthy ||
		m == CourierChaosModeError ||
		m == CourierChaosModeDelay5S
}

type CircuitBreakerState string

const (
	CircuitBreakerStateClosed   CircuitBreakerState = "CLOSED"
	CircuitBreakerStateOpen     CircuitBreakerState = "OPEN"
	CircuitBreakerStateHalfOpen CircuitBreakerState = "HALF_OPEN"
)

type CapacityAlertLevel string

const (
	CapacityAlertNormal   CapacityAlertLevel = "NORMAL"
	CapacityAlertWarning  CapacityAlertLevel = "WARNING"
	CapacityAlertCritical CapacityAlertLevel = "CRITICAL"
)

type ExpiryAlertLevel string

const (
	ExpiryAlertNonPerishable ExpiryAlertLevel = "NON_PERISHABLE"
	ExpiryAlertExpired       ExpiryAlertLevel = "EXPIRED"
	ExpiryAlertCritical      ExpiryAlertLevel = "CRITICAL"
	ExpiryAlertWarning       ExpiryAlertLevel = "WARNING"
	ExpiryAlertOK            ExpiryAlertLevel = "OK"
)

const DefaultDemoActor = "demo-operator"
