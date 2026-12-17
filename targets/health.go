//go:build !minimal

package targets

import (
	"context"
	"reflect"
	"strings"
	"time"

	fallbackservice "github.com/AviaryDevs/solovey-component-fallback-html/service"
	componenthealth "github.com/AviaryDevs/solovey-host/componenthost/health"
	"github.com/AviaryDevs/solovey-host/componenthost/publicsurface"
)

// HealthChecker invokes the runtime directly. It bypasses HTTP and the
// observation pipeline, so health checks cannot create probe observations.
type HealthChecker struct {
	Runtime   *fallbackservice.Runtime
	HostFacts fallbackservice.HostFacts
}

func (HealthChecker) ResourceID() string { return "component:fallback-html:active" }
func (HealthChecker) Matches(resourceID string) bool {
	return strings.HasPrefix(strings.TrimSpace(resourceID), "component:fallback-html:site:")
}

func (c HealthChecker) Check(ctx context.Context) componenthealth.Result {
	if err := ctx.Err(); err != nil {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: "health_check_timeout"}
	}
	if c.Runtime == nil {
		return componenthealth.Result{Status: componenthealth.StatusMissingCapability, Check: "fallback_runtime", FactCode: "fallback_runtime_unavailable"}
	}
	before := c.Runtime.PublicationState()
	if before.Draining {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: "fallback_runtime_draining"}
	}
	if before.ListenerRequired && !before.ListenerReady {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: "fallback_listener_unavailable"}
	}
	status := c.Runtime.Status()
	if !status.Active {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: "fallback_site_inactive"}
	}
	// Standalone targets use the existing isolated route contract. Checking
	// them while a reservation transaction is open must not acquire a second
	// settings/database connection. Shared Panel health retains its host facts.
	report := c.Runtime.Health(publicsurface.Context{AdminBasePath: "/app/"})
	if !before.ListenerReady {
		report = c.Runtime.HealthForHost(c.HostFacts)
	}
	if !report.OK {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: fallbackHealthFact(report)}
	}
	after := c.Runtime.PublicationState()
	if !reflect.DeepEqual(before, after) || ctx.Err() != nil {
		return componenthealth.Result{Status: componenthealth.StatusDegraded, Check: "fallback_runtime", FactCode: "runtime_generation_changed"}
	}
	result := componenthealth.Result{ResourceID: before.Resource.ResourceID, Status: componenthealth.StatusOK, Check: "fallback_runtime", FactCode: "runtime_routes_ready"}
	return componenthealth.WithEvidence(result, id, componenthealth.RuntimeReady, "fallback-runtime", before.EvidenceRevision(), time.Now().UTC(), 30*time.Second)
}

func fallbackHealthFact(report fallbackservice.RuntimeHealth) string {
	if report.HomeStatus != 200 {
		return "fallback_home_unhealthy"
	}
	if report.NotFoundStatus != 404 {
		return "fallback_not_found_unhealthy"
	}
	if !report.AdminReserved || !report.ACMEReserved {
		return "fallback_reserved_route_conflict"
	}
	return "fallback_runtime_unhealthy"
}
