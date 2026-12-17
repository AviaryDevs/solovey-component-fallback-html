//go:build !minimal

package repository

import (
	"context"
	"errors"
	"time"

	"github.com/AviaryDevs/solovey-component-fallback-html/authority"
	fallbackdomain "github.com/AviaryDevs/solovey-component-fallback-html/domain"
	fallbackservice "github.com/AviaryDevs/solovey-component-fallback-html/service"
	"github.com/AviaryDevs/solovey-component-fallback-html/targets"
	neutral "github.com/AviaryDevs/solovey-host/componenthost/fallbacktargets"
	"gorm.io/gorm"
)

// NewTargetProvider binds the feature to the admitted database generation. It
// does not open a connection or register a provider in a host.
func NewTargetProvider(db *gorm.DB, facts targets.Facts) targets.Provider {
	if db == nil {
		return targets.NewProvider(nil, facts)
	}
	return targets.NewProvider(targetStore{db}, facts)
}

// NewPublicSiteResources reads published resources from the same database scope.
func NewPublicSiteResources(db *gorm.DB, current func(context.Context) (fallbackservice.TargetView, error)) targets.PublicSiteResources {
	result := targets.PublicSiteResources{LegacyWebTarget: current}
	if db != nil {
		result.ReadSites = func(ctx context.Context) ([]fallbackdomain.Site, error) {
			return (targetStore{db}).PublishedSites(ctx, false)
		}
	}
	return result
}

type targetStore struct{ db *gorm.DB }

var _ targets.Store = targetStore{}
var _ targets.ReservationStore = targetStore{}

func (s targetStore) published(ctx context.Context, includePublication bool) *gorm.DB {
	db := s.db.WithContext(ctx).Where("enabled = ? AND status = ?", true, "published").
		Preload("Targets", func(tx *gorm.DB) *gorm.DB { return tx.Order("id ASC") })
	if includePublication {
		db = db.Preload("Publishes", func(tx *gorm.DB) *gorm.DB { return tx.Where("active = ?", true).Order("id ASC") }).
			Preload("Publishes.Files", func(tx *gorm.DB) *gorm.DB { return tx.Order("public_path ASC, id ASC") }).
			Preload("Publishes.Redirects", func(tx *gorm.DB) *gorm.DB { return tx.Order("from_path ASC, id ASC") })
	}
	return db
}
func (s targetStore) PublishedSites(ctx context.Context, includePublication bool) ([]fallbackdomain.Site, error) {
	var sites []fallbackdomain.Site
	err := s.published(ctx, includePublication).Order("id ASC").Find(&sites).Error
	return sites, err
}
func (s targetStore) PublishedSite(ctx context.Context, siteID uint) (fallbackdomain.Site, error) {
	var site fallbackdomain.Site
	err := s.published(ctx, true).First(&site, siteID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = targets.ErrRecordNotFound
	}
	return site, err
}
func (s targetStore) GuardingCounts(ctx context.Context, now time.Time) (map[string]uint32, uint32, error) {
	return authority.GuardingCounts(s.db.WithContext(ctx), authority.ProviderID, now)
}
func (s targetStore) CountGuardingTarget(ctx context.Context, targetID string, now time.Time) (uint32, error) {
	return authority.CountGuardingTarget(s.db.WithContext(ctx), authority.ProviderID, targetID, now)
}
func (s targetStore) CountAllGuarding(ctx context.Context, now time.Time) (uint32, error) {
	return authority.CountAllGuarding(s.db.WithContext(ctx), now)
}
func (s targetStore) GetReservation(ctx context.Context, reservationID string) (neutral.ProviderTargetReservationV1, error) {
	var row authority.ReservationModel
	err := s.db.WithContext(ctx).Where("reservation_id = ?", reservationID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = targets.ErrRecordNotFound
	}
	if err != nil {
		return neutral.ProviderTargetReservationV1{}, err
	}
	value, err := authority.DecodeReservation(row)
	if err != nil {
		err = errors.Join(targets.ErrInvalidReservation, err)
	}
	return value, err
}
func (s targetStore) ListReservations(ctx context.Context, query neutral.ListReservationsQueryV1) ([]neutral.ProviderTargetReservationV1, bool, error) {
	db := s.db.WithContext(ctx).Where("provider_id = ?", authority.ProviderID)
	if query.TargetID != "" {
		db = db.Where("target_id = ?", query.TargetID)
	}
	if query.HolderID != "" {
		db = db.Where("holder_id = ?", query.HolderID)
	}
	if query.State != "" {
		db = db.Where("state = ?", string(query.State))
	}
	if query.Continuation != "" {
		db = db.Where("reservation_id > ?", query.Continuation)
	}
	var rows []authority.ReservationModel
	if err := db.Order("reservation_id ASC").Limit(int(query.Limit) + 1).Find(&rows).Error; err != nil {
		return nil, false, err
	}
	truncated := len(rows) > int(query.Limit)
	if truncated {
		rows = rows[:query.Limit]
	}
	result := make([]neutral.ProviderTargetReservationV1, 0, len(rows))
	for _, row := range rows {
		value, err := authority.DecodeReservation(row)
		if err != nil {
			return nil, false, errors.Join(targets.ErrInvalidReservation, err)
		}
		result = append(result, value)
	}
	return result, truncated, nil
}
func (s targetStore) Write(ctx context.Context, write func(targets.ReservationStore) error) error {
	return authority.WithMutationLockContext(ctx, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return write(targetStore{tx}) })
	})
}
func (s targetStore) InsertReservation(ctx context.Context, reservation neutral.ProviderTargetReservationV1, now time.Time) error {
	row, err := authority.EncodeReservation(reservation, now.Unix(), now.Unix())
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Create(&row).Error
}
func (s targetStore) UpdateReservation(ctx context.Context, current, next neutral.ProviderTargetReservationV1, now time.Time) (bool, error) {
	// CreatedAt is not written by this CAS; the original row keeps its timestamp.
	row, err := authority.EncodeReservation(next, 0, now.Unix())
	if err != nil {
		return false, err
	}
	write := s.db.WithContext(ctx).Model(&authority.ReservationModel{}).
		Where("reservation_id = ? AND reservation_revision = ?", current.ReservationID, current.ReservationRevision).
		Select("reservation_revision", "state", "renewed_at", "freshness_expires_at", "released_at", "reason_codes_json", "updated_at").Updates(row)
	return write.RowsAffected == 1, write.Error
}
func (s targetStore) LoadReplay(requestID, revision string) (neutral.ProviderTargetReservationV1, bool, error) {
	return authority.LoadReplay(s.db, requestID, revision)
}
func (s targetStore) SaveReplay(requestID, revision string, result neutral.ProviderTargetReservationV1, now time.Time) error {
	return authority.SaveReplay(s.db, requestID, revision, result, now.Unix())
}

// TargetStatus reads feature-owned reservation evidence without making absent
// schema an error during lifecycle transitions.
func TargetStatus(ctx context.Context, db *gorm.DB, provider targets.Provider, siteID uint, now time.Time) (targets.ProviderStatusView, error) {
	return provider.Status(ctx, siteID, now, func(ctx context.Context, targetID string) ([]targets.ReservationStatus, error) {
		var rows []authority.ReservationModel
		if db.Migrator().HasTable(&authority.ReservationModel{}) {
			if err := db.WithContext(ctx).Where("provider_id = ? AND target_id = ?", authority.ProviderID, targetID).Order("reservation_id ASC").Find(&rows).Error; err != nil {
				return nil, err
			}
		}
		result := make([]targets.ReservationStatus, 0, len(rows))
		for _, row := range rows {
			value, err := authority.DecodeReservation(row)
			result = append(result, targets.ReservationStatus{Reservation: value, Corrupt: err != nil})
		}
		return result, nil
	})
}
