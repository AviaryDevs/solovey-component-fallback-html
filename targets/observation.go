//go:build !minimal

package targets

import (
	"context"
	"errors"
	"reflect"
	"time"

	fallbackservice "github.com/AviaryDevs/solovey-component-fallback-html/service"
	componenthealth "github.com/AviaryDevs/solovey-host/componenthost/health"
	hostresources "github.com/AviaryDevs/solovey-host/componenthost/resources"
)

// Observer binds a published generation to exact evidence from the existing
// host health registry; configured inventory alone cannot prove readiness.
type Observer struct {
	Runtime *fallbackservice.Runtime
	Health  *componenthealth.Registry
}

func (o Observer) Generation() uint64 {
	if o.Runtime == nil {
		return 0
	}
	return o.Runtime.PublicationState().Generation
}

func (o Observer) ObserveTarget(ctx context.Context, request fallbackservice.TargetObservationRequest) (fallbackservice.TargetObservation, error) {
	unknown := fallbackservice.TargetObservation{Availability: hostresources.CapabilityUnknown}
	if ctx == nil {
		return unknown, errors.New("target observation context is required")
	}
	if err := ctx.Err(); err != nil {
		return unknown, err
	}
	if !request.Resource.Host.IsLocal() || request.Resource.Owner != id || request.Resource.ResourceID == "" || request.ExpectedGeneration == 0 {
		return unknown, errors.New("target observation scope is invalid")
	}
	if o.Runtime == nil || o.Health == nil {
		return unknown, errors.New("target observation is unavailable")
	}
	before := o.Runtime.PublicationState()
	if !reflect.DeepEqual(before.Resource, request.Resource) || before.PublicationRevision != request.PublicationRevision || before.Generation != request.ExpectedGeneration {
		return unknown, errors.New("target observation reference is stale or foreign")
	}
	requirement := componenthealth.Requirement{Owner: id, Source: "fallback-runtime", ProofKind: componenthealth.RuntimeReady,
		DesiredRevision: before.EvidenceRevision(), MaxAge: 30 * time.Second}
	result := o.Health.Require(ctx, request.Resource.ResourceID, requirement)
	after := o.Runtime.PublicationState()
	if !reflect.DeepEqual(before, after) || ctx.Err() != nil {
		return unknown, errors.New("target observation generation changed")
	}
	unknown.Generation, unknown.Health = before.Generation, result
	if result.Satisfies(requirement, time.Now()) && before.ListenerReady {
		unknown.Availability = hostresources.CapabilityYes
	}
	return unknown, nil
}
