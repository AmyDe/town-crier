package main

import (
	"context"
	"errors"

	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
)

// gdprWiring bundles the per-store erasure steps that DELETE /v1/me and
// POST /v1/admin/users/erase run, and the readers GET /v1/me/data uses. The
// watch-zone deleter and reader bind to the same store the routes use.
func gdprWiring(
	notifs *notifications.PostgresStore,
	zones watchzones.Store,
	saved savedapplications.Store,
	devices devicetokens.Store,
	state *notificationstate.PostgresStore,
	offers offercodes.Store,
	hooks *webhooks.PostgresStore,
	ledger *entitlements.Eraser,
	ledgerDB entitlements.DBTX,
	billingEraser erasure.BillingEraser,
) (profiles.CascadeDeleters, profiles.ExportReaders) {
	zoneDeleter, zoneReader := gdprWatchZoneWiring(zones)
	cascade := profiles.CascadeDeleters{
		Notifications:       notifs,
		WatchZones:          zoneDeleter,
		SavedApplications:   saved,
		DeviceRegistrations: devices,
		NotificationState:   erasure.NotificationStateChild(state),
		Webhooks:            hooks,
		OfferCodes:          offers,
		Billing:             billingEraser,
		SubscriptionLedger:  ledger,
	}
	readers := profiles.ExportReaders{
		WatchZones:           zoneReader,
		Notifications:        notificationExportReader{store: notifs},
		SavedApplications:    savedApplicationExportReader{store: saved},
		DeviceRegistrations:  deviceRegistrationExportReader{store: devices},
		OfferCodeRedemptions: offerCodeExportReader{store: offers},
		Webhook:              webhookExportReader{store: hooks},
		SubscriptionLedger: subscriptionLedgerExportReader{
			store: entitlements.NewPostgresStore(),
			db:    ledgerDB,
		},
	}
	return cascade, readers
}

type webhookByUserReader interface {
	ByUserID(ctx context.Context, userID string) (webhooks.Endpoint, error)
}

// webhookExportReader adapts the webhook store to profiles.WebhookReader. The
// signing secret is never copied into the export.
type webhookExportReader struct{ store webhookByUserReader }

func (r webhookExportReader) WebhookByUser(ctx context.Context, userID string) (profiles.ExportedWebhook, bool, error) {
	e, err := r.store.ByUserID(ctx, userID)
	if errors.Is(err, webhooks.ErrNotFound) {
		return profiles.ExportedWebhook{}, false, nil
	}
	if err != nil {
		return profiles.ExportedWebhook{}, false, err
	}
	return profiles.ExportedWebhook{
		URL:       e.URL,
		Format:    string(e.Format),
		Status:    string(e.Status),
		CreatedAt: platform.DotNetTime(e.CreatedAt),
	}, true, nil
}

// gdprWatchZoneWiring binds the GDPR erasure cascade (DELETE /v1/me) and the data
// export (GET /v1/me/data) to the same watch-zone store the routes use. A nil
// store yields genuine nil wiring so the caller's guards leave the GDPR paths
// unbuilt rather than holding a nil deleter the cascade would dereference.
func gdprWatchZoneWiring(store watchzones.Store) (erasure.ChildDeleter, profiles.WatchZoneReader) {
	if store == nil {
		return nil, nil
	}
	return store, watchZoneExportReader{store: store}
}

// The export adapters live in cmd/api because profiles cannot import the
// per-feature store packages without closing an import cycle.
type watchZoneExportReader struct{ store watchzones.Store }

func (r watchZoneExportReader) WatchZonesByUser(ctx context.Context, userID string) ([]profiles.ExportedWatchZone, error) {
	zones, err := r.store.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedWatchZone, 0, len(zones))
	for _, z := range zones {
		rows = append(rows, profiles.ExportedWatchZone{
			ID:           z.ID,
			Name:         z.Name,
			Latitude:     z.Latitude,
			Longitude:    z.Longitude,
			RadiusMetres: z.RadiusMetres,
			CreatedAt:    platform.DotNetTime(z.CreatedAt),
			Boundary:     exportedBoundaryOf(z.Boundary),
		})
	}
	return rows, nil
}

// exportedBoundaryOf converts a watch zone's domain Boundary to its GDPR
// export wire representation, or nil for a circle zone (nil or
// empty Boundary) -- matching a null "boundary" field on the exported row.
func exportedBoundaryOf(b watchzones.Boundary) *profiles.ExportedBoundary {
	if len(b) == 0 {
		return nil
	}
	ring := make([][2]float64, len(b))
	for i, v := range b {
		ring[i] = [2]float64{v.Longitude, v.Latitude}
	}
	return &profiles.ExportedBoundary{Type: "Polygon", Coordinates: [][][2]float64{ring}}
}

type allByUserReader interface {
	AllByUser(ctx context.Context, userID string) ([]notifications.DigestNotification, error)
}

type notificationExportReader struct{ store allByUserReader }

func (r notificationExportReader) NotificationsByUser(ctx context.Context, userID string) ([]profiles.ExportedNotification, error) {
	notifs, err := r.store.AllByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedNotification, 0, len(notifs))
	for _, n := range notifs {
		rows = append(rows, profiles.ExportedNotification{
			ID:                     n.ID,
			ApplicationName:        n.ApplicationName,
			WatchZoneID:            n.WatchZoneID,
			ApplicationAddress:     n.ApplicationAddress,
			ApplicationDescription: n.ApplicationDescription,
			ApplicationType:        n.ApplicationType,
			AuthorityID:            n.AuthorityID,
			Decision:               n.Decision,
			PushSent:               n.PushSent,
			EmailSent:              n.EmailSent,
			CreatedAt:              platform.DotNetTime(n.CreatedAt),
		})
	}
	return rows, nil
}

type savedApplicationExportReader struct {
	store savedapplications.Store
}

func (r savedApplicationExportReader) SavedApplicationsByUser(ctx context.Context, userID string) ([]profiles.ExportedSavedApplication, error) {
	saved, err := r.store.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedSavedApplication, 0, len(saved))
	for _, s := range saved {
		rows = append(rows, profiles.ExportedSavedApplication{
			ApplicationUID: s.ApplicationUID,
			SavedAt:        platform.DotNetTime(s.SavedAt),
		})
	}
	return rows, nil
}

type deviceRegistrationExportReader struct{ store devicetokens.Store }

func (r deviceRegistrationExportReader) DeviceRegistrationsByUser(ctx context.Context, userID string) ([]profiles.ExportedDeviceRegistration, error) {
	regs, err := r.store.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedDeviceRegistration, 0, len(regs))
	for _, d := range regs {
		rows = append(rows, profiles.ExportedDeviceRegistration{
			Token:        d.Token,
			Platform:     d.Platform.String(),
			RegisteredAt: platform.DotNetTime(d.RegisteredAt),
		})
	}
	return rows, nil
}

// offerCodeExportReader adapts the offer-code store to
// profiles.OfferCodeRedemptionReader via the consumer-side offercodes.Store
// interface. A redeemed-by-user code always has a RedeemedAt set, but a nil is
// guarded (it serialises as the zero instant) so a malformed record can never
// panic the export.
type offerCodeExportReader struct{ store offercodes.Store }

func (r offerCodeExportReader) OfferCodeRedemptionsByUser(ctx context.Context, userID string) ([]profiles.ExportedOfferCodeRedemption, error) {
	codes, err := r.store.RedeemedByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedOfferCodeRedemption, 0, len(codes))
	for _, c := range codes {
		var redeemedAt platform.DotNetTime
		if c.RedeemedAt != nil {
			redeemedAt = platform.DotNetTime(*c.RedeemedAt)
		}
		rows = append(rows, profiles.ExportedOfferCodeRedemption{
			Code:         c.Code,
			Tier:         c.Tier.String(),
			DurationDays: c.DurationDays,
			RedeemedAt:   redeemedAt,
		})
	}
	return rows, nil
}

type subscriptionLedgerExportReader struct {
	store *entitlements.PostgresStore
	db    entitlements.DBTX
}

func (r subscriptionLedgerExportReader) SubscriptionGrantsByUser(ctx context.Context, userID string) ([]profiles.ExportedSubscriptionGrant, error) {
	grants, err := r.store.ListByUser(ctx, r.db, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedSubscriptionGrant, 0, len(grants))
	for _, g := range grants {
		rows = append(rows, profiles.ExportedSubscriptionGrant{
			Source:          string(g.Source),
			ExternalID:      g.ExternalID,
			Tier:            string(g.Tier),
			ProductID:       nilIfEmpty(g.ProductID),
			BillingInterval: nilIfEmpty(string(g.BillingInterval)),
			Status:          string(g.Status),
			PeriodEnd:       platform.DotNetTimePtr(g.PeriodEnd),
			GraceUntil:      platform.DotNetTimePtr(g.GraceUntil),
			AutoRenew:       g.AutoRenew,
			InTrial:         g.InTrial,
			HadTrial:        g.HadTrial,
			PurchasedAt:     platform.DotNetTimePtr(g.PurchasedAt),
			RevokeReason:    nilIfEmpty(string(g.RevokeReason)),
			LastEventAt:     platform.DotNetTime(g.LastEventAt),
			CreatedAt:       platform.DotNetTime(g.CreatedAt),
			UpdatedAt:       platform.DotNetTime(g.UpdatedAt),
		})
	}
	return rows, nil
}

func (r subscriptionLedgerExportReader) SubscriptionEventsByUser(ctx context.Context, userID string) ([]profiles.ExportedSubscriptionEvent, error) {
	events, err := r.store.ListEventsByUser(ctx, r.db, userID)
	if err != nil {
		return nil, err
	}
	rows := make([]profiles.ExportedSubscriptionEvent, 0, len(events))
	for _, e := range events {
		rows = append(rows, profiles.ExportedSubscriptionEvent{
			Source:          string(e.Source),
			ExternalEventID: nilIfEmpty(e.ExternalEventID),
			EventType:       e.EventType,
			GrantExternalID: nilIfEmpty(e.GrantExternalID),
			Outcome:         string(e.Outcome),
			Detail:          e.Detail,
			OccurredAt:      platform.DotNetTime(e.OccurredAt),
		})
	}
	return rows, nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
