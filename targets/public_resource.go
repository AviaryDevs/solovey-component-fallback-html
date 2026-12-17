//go:build !minimal

package targets

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	fallbackdomain "github.com/AviaryDevs/solovey-component-fallback-html/domain"
	fallbackservice "github.com/AviaryDevs/solovey-component-fallback-html/service"
	hostresources "github.com/AviaryDevs/solovey-host/componenthost/resources"
)

// PublicSiteResources projects only published component resources. The optional
// legacy target resolver supplies the current web listener for old site rows.
type PublicSiteResources struct {
	ReadSites       func(context.Context) ([]fallbackdomain.Site, error)
	LegacyWebTarget func(context.Context) (fallbackservice.TargetView, error)
}

func (PublicSiteResources) Owner() string { return id }

func (c PublicSiteResources) ListProtectableResources(ctx context.Context) ([]hostresources.ProtectableResource, error) {
	if c.ReadSites == nil {
		return nil, fmt.Errorf("fallback-html database is unavailable")
	}
	sites, err := c.ReadSites(ctx)
	if err != nil {
		return nil, fmt.Errorf("list published fallback sites: %w", err)
	}
	result := make([]hostresources.ProtectableResource, 0, len(sites))
	for _, site := range sites {
		target, warnings, err := c.siteResourceTarget(ctx, site)
		if err != nil {
			return nil, fmt.Errorf("resolve public site %d target: %w", site.ID, err)
		}
		result = append(result, publicSiteResource(site, target, warnings))
	}
	return result, nil
}

func (c PublicSiteResources) siteResourceTarget(ctx context.Context, site fallbackdomain.Site) (fallbackdomain.RuntimeTarget, []string, error) {
	if len(site.Targets) > 0 {
		targets := append([]fallbackdomain.RuntimeTarget(nil), site.Targets...)
		sort.Slice(targets, func(i, j int) bool { return targets[i].ID < targets[j].ID })
		warnings := []string(nil)
		if len(targets) > 1 {
			warnings = append(warnings, "site has multiple legacy runtime targets; inventory uses the first stable target")
		}
		return targets[0], warnings, nil
	}
	if c.LegacyWebTarget == nil {
		return fallbackdomain.RuntimeTarget{}, nil, fmt.Errorf("current web target is unavailable")
	}
	current, err := c.LegacyWebTarget(ctx)
	if err != nil {
		return fallbackdomain.RuntimeTarget{}, nil, err
	}
	return fallbackdomain.RuntimeTarget{
		SiteID: site.ID, Kind: current.Kind, Host: current.Host, Listen: current.Listen, Port: current.Port,
		RootPath: current.RootPath, Runtime: current.Runtime, TLS: current.TLS,
	}, []string{"site uses the current panel listener because no explicit runtime target is stored"}, nil
}

func publicSiteResource(site fallbackdomain.Site, target fallbackdomain.RuntimeTarget, warnings []string) hostresources.ProtectableResource {
	normalized := hostresources.NormalizeListen(target.Listen)
	hostnames := make([]string, 0, 2)
	for _, hostname := range []string{site.Hostname, target.Host} {
		if hostname = strings.TrimSpace(hostname); hostname != "" {
			hostnames = append(hostnames, hostname)
		}
	}
	routeHints := []string{"surface:public-site", "path:configured"}
	if strings.EqualFold(strings.TrimSpace(target.Kind), "web-current") {
		routeHints = append(routeHints, "shares-listener:web-publicsurface")
	}
	revision := fallbackservice.ConfiguredTargetIdentity(site.ID, target).DesiredRevision
	name := strings.TrimSpace(site.Name)
	if name == "" {
		name = "Public site " + strconv.FormatUint(uint64(site.ID), 10)
	}
	resource := hostresources.ProtectableResource{
		ID:          "component:fallback-html:site:" + strconv.FormatUint(uint64(site.ID), 10),
		Kind:        "public_site",
		Owner:       id,
		Name:        name,
		Protocol:    "http",
		Listen:      normalized.Value,
		Port:        target.Port,
		Public:      normalized.Public(),
		TLS:         target.TLS,
		Source:      "component",
		ComponentID: id,
		Capabilities: hostresources.ProtectableResourceCapabilities{
			Known:                 target.Port > 0,
			AcceptsProxyProtocol:  hostresources.CapabilityNo,
			SupportsGracefulDrain: hostresources.CapabilityUnknown,
			CanServeFallback:      hostresources.CapabilityYes,
			RequiresACMEHTTP01:    hostresources.CapabilityUnknown,
			RequiresTLSALPN01:     hostresources.CapabilityUnknown,
			PublicHostnames:       hostnames,
			RouteHints:            routeHints,
			TLSMode:               fallbackTLSMode(target.TLS),
			OwnerRevision:         revision,
			ConfigRevision:        revision,
		},
		Warnings: warnings,
	}
	resource.Identity = hostresources.LocalConfiguredIdentity(resource.ConfiguredResource())
	return resource
}

func fallbackTLSMode(enabled bool) string {
	if enabled {
		return "configured"
	}
	return "disabled"
}
