package profiles

import "context"

// The feature stores the GDPR export reads cannot be imported here without an
// import cycle (offercodes already imports profiles), so cmd/api supplies
// adapters that return the Exported* rows.

// WatchZoneReader reads a user's watch zones for the export.
type WatchZoneReader interface {
	WatchZonesByUser(ctx context.Context, userID string) ([]ExportedWatchZone, error)
}

// NotificationReader reads a user's dispatched notifications for the export.
type NotificationReader interface {
	NotificationsByUser(ctx context.Context, userID string) ([]ExportedNotification, error)
}

// SavedApplicationReader reads a user's saved applications for the export.
type SavedApplicationReader interface {
	SavedApplicationsByUser(ctx context.Context, userID string) ([]ExportedSavedApplication, error)
}

// DeviceRegistrationReader reads a user's device registrations for the export.
type DeviceRegistrationReader interface {
	DeviceRegistrationsByUser(ctx context.Context, userID string) ([]ExportedDeviceRegistration, error)
}

// OfferCodeRedemptionReader reads the offer codes a user redeemed for the export.
type OfferCodeRedemptionReader interface {
	OfferCodeRedemptionsByUser(ctx context.Context, userID string) ([]ExportedOfferCodeRedemption, error)
}

// WebhookReader reads a user's webhook settings for the export. The boolean is
// false when the user has none.
type WebhookReader interface {
	WebhookByUser(ctx context.Context, userID string) (ExportedWebhook, bool, error)
}

// SubscriptionLedgerReader reads a user's subscription ledger for the export.
// The export preserves the order of the rows, so each method must return them in
// the same order on every call.
type SubscriptionLedgerReader interface {
	SubscriptionGrantsByUser(ctx context.Context, userID string) ([]ExportedSubscriptionGrant, error)
	SubscriptionEventsByUser(ctx context.Context, userID string) ([]ExportedSubscriptionEvent, error)
}

// ExportReaders bundles the per-collection readers GET /v1/me/data uses to source
// the export's child records, mirroring CascadeDeleters. A nil field renders
// its collection as [] (never null), or a nil Webhook as null.
type ExportReaders struct {
	WatchZones           WatchZoneReader
	Notifications        NotificationReader
	SavedApplications    SavedApplicationReader
	DeviceRegistrations  DeviceRegistrationReader
	OfferCodeRedemptions OfferCodeRedemptionReader
	Webhook              WebhookReader
	SubscriptionLedger   SubscriptionLedgerReader
}
