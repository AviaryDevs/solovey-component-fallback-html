//go:build !minimal

package targets

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"

	neutral "github.com/AviaryDevs/solovey-host/componenthost/fallbacktargets"
)

// ReservationStatus identifies a decoded row or an invalid authority record.
// Corrupt rows must remain guarding until explicitly reconciled.
type ReservationStatus struct {
	Reservation neutral.ProviderTargetReservationV1
	Corrupt     bool
}

// Status projects the feature status without exposing reservation payloads.
func (p Provider) Status(ctx context.Context, siteID uint, now time.Time, read func(context.Context, string) ([]ReservationStatus, error)) (ProviderStatusView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.store == nil || read == nil || siteID == 0 {
		return ProviderStatusView{}, errors.New("provider status is unavailable")
	}
	targetID := "site:" + strconv.FormatUint(uint64(siteID), 10)
	view := ProviderStatusView{
		TargetID:           targetID,
		EndpointMode:       "UNKNOWN",
		Readiness:          "UNKNOWN",
		HealthFreshness:    "UNKNOWN",
		CapacityState:      "UNKNOWN",
		CapacitySlotsTotal: SlotsPerTarget,
		Reservations:       []ProviderReservationStateView{},
		ReasonCodes:        []string{},
	}
	p.facts.Now = func() time.Time { return now }
	inventory, providerErr := p.InventoryV2(ctx, neutral.InventoryV2Request{Limit: neutral.MaxTargetsV2})
	if providerErr != nil {
		view.ReasonCodes = append(view.ReasonCodes, providerErr.ReasonCode)
	} else {
		view.ReasonCodes = append(view.ReasonCodes, inventory.ReasonCodes...)
		for _, target := range inventory.Targets {
			if target.Identity.TargetID != targetID {
				continue
			}
			view.EndpointMode = string(target.Endpoint.TransportSecurity)
			view.Readiness = string(target.Health.Readiness)
			view.HealthObservedAt = target.Health.ObservedAt
			view.HealthExpiresAt = target.Health.ExpiresAt
			view.HealthFreshness = "FRESH"
			if target.Health.ExpiresAt <= now.Unix() {
				view.HealthFreshness = "STALE"
			}
			view.CapacityState = string(target.Capacity.State)
			view.CapacitySlotsUsed = target.Capacity.ReservationSlotsUsed
			view.CapacitySlotsTotal = target.Capacity.ReservationSlotsTotal
			view.ReasonCodes = append(view.ReasonCodes, target.Health.ReasonCodes...)
			view.ReasonCodes = append(view.ReasonCodes, target.Capacity.ReasonCodes...)
			break
		}
	}
	if view.Readiness == "UNKNOWN" {
		view.ReasonCodes = append(view.ReasonCodes, "target_not_published_or_ready")
	}
	rows, err := read(ctx, targetID)
	if err != nil {
		return ProviderStatusView{}, err
	}
	counts := map[string]int{}
	for _, row := range rows {
		if row.Corrupt {
			view.InUse = true
			view.ReconcileRequired = true
			view.ReasonCodes = append(view.ReasonCodes, "reservation_authority_invalid")
			continue
		}
		status := row.Reservation.Status(now)
		if !status.BlocksMutation {
			continue
		}
		state := string(status.EffectiveState)
		counts[state]++
		view.InUse = true
		if state == string(neutral.ReservationReconcileRequired) {
			view.ReconcileRequired = true
		}
	}
	states := make([]string, 0, len(counts))
	for state := range counts {
		states = append(states, state)
	}
	sort.Strings(states)
	for _, state := range states {
		view.Reservations = append(view.Reservations, ProviderReservationStateView{State: state, Count: counts[state]})
	}
	sort.Strings(view.ReasonCodes)
	view.ReasonCodes = compactProviderReasons(view.ReasonCodes)
	return view, nil
}

func compactProviderReasons(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || (len(result) > 0 && result[len(result)-1] == value) {
			continue
		}
		result = append(result, value)
		if len(result) == 16 {
			break
		}
	}
	return result
}
