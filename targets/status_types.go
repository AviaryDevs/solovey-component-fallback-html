//go:build !minimal

package targets

type ProviderReservationStateView struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type ProviderStatusView struct {
	TargetID           string                         `json:"targetId"`
	EndpointMode       string                         `json:"endpointMode"`
	Readiness          string                         `json:"readiness"`
	HealthFreshness    string                         `json:"healthFreshness"`
	HealthObservedAt   int64                          `json:"healthObservedAt"`
	HealthExpiresAt    int64                          `json:"healthExpiresAt"`
	CapacityState      string                         `json:"capacityState"`
	CapacitySlotsUsed  uint32                         `json:"capacitySlotsUsed"`
	CapacitySlotsTotal uint32                         `json:"capacitySlotsTotal"`
	InUse              bool                           `json:"inUse"`
	ReconcileRequired  bool                           `json:"reconcileRequired"`
	Reservations       []ProviderReservationStateView `json:"reservations"`
	ReasonCodes        []string                       `json:"reasonCodes"`
}
