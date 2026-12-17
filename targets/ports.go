//go:build !minimal

package targets

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	fallbackdomain "github.com/AviaryDevs/solovey-component-fallback-html/domain"
	fallbackservice "github.com/AviaryDevs/solovey-component-fallback-html/service"
	neutral "github.com/AviaryDevs/solovey-host/componenthost/fallbacktargets"
)

var ErrRecordNotFound = errors.New("fallback provider record not found")
var ErrInvalidReservation = errors.New("fallback provider could not decode reservation")

// Facts exposes current read-only TLS and publication evidence. The provider
// never substitutes persisted configuration for a live observation.
type Facts struct {
	Observer         fallbackservice.TargetObserver
	VerifyServerName func(listen string, port int, name string) bool
	Now              func() time.Time
}

// TargetReader reads published targets and admitted reservation usage. Queries
// include only enabled, published sites and their active publications in stable order.
type TargetReader interface {
	PublishedSite(context.Context, uint) (fallbackdomain.Site, error)
	CountGuardingTarget(context.Context, string, time.Time) (uint32, error)
}

// ReservationStore belongs to one admitted write transaction. UpdateReservation
// must update only if the previous reservation revision still matches.
type ReservationStore interface {
	TargetReader
	CountAllGuarding(context.Context, time.Time) (uint32, error)
	GetReservation(context.Context, string) (neutral.ProviderTargetReservationV1, error)
	InsertReservation(context.Context, neutral.ProviderTargetReservationV1, time.Time) error
	UpdateReservation(context.Context, neutral.ProviderTargetReservationV1, neutral.ProviderTargetReservationV1, time.Time) (bool, error)
	LoadReplay(string, string) (neutral.ProviderTargetReservationV1, bool, error)
	SaveReplay(string, string, neutral.ProviderTargetReservationV1, time.Time) error
}

// Store supplies an already admitted data generation. Write serializes with
// publication mutation and commits reservation and replay together, or neither.
type Store interface {
	TargetReader
	PublishedSites(context.Context, bool) ([]fallbackdomain.Site, error)
	GuardingCounts(context.Context, time.Time) (map[string]uint32, uint32, error)
	GetReservation(context.Context, string) (neutral.ProviderTargetReservationV1, error)
	ListReservations(context.Context, neutral.ListReservationsQueryV1) ([]neutral.ProviderTargetReservationV1, bool, error)
	Write(context.Context, func(ReservationStore) error) error
}

// Provider executes Fallback's target and reservation contracts without opening
// a database or bind socket. The composition owns registration and admission.
type Provider struct {
	store Store
	facts Facts
}

func NewProvider(store Store, facts Facts) Provider { return Provider{store: store, facts: facts} }

var _ neutral.ProviderV2 = Provider{}

// NewOpaqueID returns an unpredictable reservation or revision identity.
func NewOpaqueID(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value[:]), nil
}

// RequestRevision identifies the exact replay request bytes.
func RequestRevision(value any) string {
	payload, _ := json.Marshal(value)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
