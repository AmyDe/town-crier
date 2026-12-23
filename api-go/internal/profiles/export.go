package profiles

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// exportUserData is the GDPR data-export contract returned by GET /v1/me/data.
// JSON keys are camelCase and the tier enum renders as its string name. Child
// collections come from the consumer-side ExportReaders, are deterministically
// ordered so successive exports are byte-stable, and are [] rather than null
// when empty.
type exportUserData struct {
	UserID                  string                        `json:"userId"`
	Email                   *string                       `json:"email"`
	NotificationPreferences exportedNotificationPrefs     `json:"notificationPreferences"`
	Subscription            exportedSubscription          `json:"subscription"`
	WatchZones              []ExportedWatchZone           `json:"watchZones"`
	Notifications           []ExportedNotification        `json:"notifications"`
	SavedApplications       []ExportedSavedApplication    `json:"savedApplications"`
	DeviceRegistrations     []ExportedDeviceRegistration  `json:"deviceRegistrations"`
	OfferCodeRedemptions    []ExportedOfferCodeRedemption `json:"offerCodeRedemptions"`
	Webhook                 *ExportedWebhook              `json:"webhook"`
	SubscriptionGrants      []ExportedSubscriptionGrant   `json:"subscriptionGrants"`
	SubscriptionEvents      []ExportedSubscriptionEvent   `json:"subscriptionEvents"`
}

type exportedNotificationPrefs struct {
	PushEnabled        bool                     `json:"pushEnabled"`
	DigestDay          weekdayName              `json:"digestDay"`
	EmailDigestEnabled bool                     `json:"emailDigestEnabled"`
	SavedDecisionPush  bool                     `json:"savedDecisionPush"`
	SavedDecisionEmail bool                     `json:"savedDecisionEmail"`
	ZonePreferences    []exportedZonePreference `json:"zonePreferences"`
}

type exportedZonePreference struct {
	ZoneID              string `json:"zoneId"`
	NewApplicationPush  bool   `json:"newApplicationPush"`
	NewApplicationEmail bool   `json:"newApplicationEmail"`
	DecisionPush        bool   `json:"decisionPush"`
	DecisionEmail       bool   `json:"decisionEmail"`
}

type exportedSubscription struct {
	Tier                          string               `json:"tier"`
	ExpiresAt                     *platform.DotNetTime `json:"expiresAt"`
	OriginalTransactionID         *string              `json:"originalTransactionId"`
	GracePeriodExpiresAt          *platform.DotNetTime `json:"gracePeriodExpiresAt"`
	ProductID                     *string              `json:"productId"`
	InTrial                       bool                 `json:"inTrial"`
	LifetimeTier                  string               `json:"lifetimeTier"`
	LifetimeOriginalTransactionID *string              `json:"lifetimeOriginalTransactionId"`
	LifetimePurchasedAt           *platform.DotNetTime `json:"lifetimePurchasedAt"`
	StripeCustomerID              *string              `json:"stripeCustomerId"`
	AppAccountToken               *string              `json:"appAccountToken"`
}

// The Exported* shapes are returned by the consumer-side ExportReaders; they are
// exported because cmd/api's adapters build them, as profiles cannot import the
// feature packages.
type ExportedWatchZone struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Latitude     float64             `json:"latitude"`
	Longitude    float64             `json:"longitude"`
	RadiusMetres float64             `json:"radiusMetres"`
	CreatedAt    platform.DotNetTime `json:"createdAt"`
	// Boundary is null for a circle zone and a GeoJSON Polygon for a
	// custom-shape one, mirroring the HTTP watch-zone handlers'
	// "boundary" field.
	Boundary *ExportedBoundary `json:"boundary"`
}

// ExportedBoundary is the GeoJSON Polygon wire form of a custom-shape watch
// zone's boundary, matching the watch-zone handlers' output. It is declared
// here because profiles cannot import watchzones (import cycle).
type ExportedBoundary struct {
	Type        string         `json:"type"`
	Coordinates [][][2]float64 `json:"coordinates"`
}

type ExportedNotification struct {
	ID                     string  `json:"id"`
	ApplicationName        string  `json:"applicationName"`
	WatchZoneID            *string `json:"watchZoneId"`
	ApplicationAddress     string  `json:"applicationAddress"`
	ApplicationDescription string  `json:"applicationDescription"`
	ApplicationType        *string `json:"applicationType"`
	AuthorityID            int     `json:"authorityId"`
	Decision               *string `json:"decision"`
	// PushSent means a push was queued for this notification, not that it was
	// delivered.
	PushSent  bool                `json:"pushSent"`
	EmailSent bool                `json:"emailSent"`
	CreatedAt platform.DotNetTime `json:"createdAt"`
}

type ExportedSavedApplication struct {
	ApplicationUID string              `json:"applicationUid"`
	SavedAt        platform.DotNetTime `json:"savedAt"`
}

type ExportedDeviceRegistration struct {
	Token        string              `json:"token"`
	Platform     string              `json:"platform"`
	RegisteredAt platform.DotNetTime `json:"registeredAt"`
}

type ExportedOfferCodeRedemption struct {
	Code         string              `json:"code"`
	Tier         string              `json:"tier"`
	DurationDays int                 `json:"durationDays"`
	RedeemedAt   platform.DotNetTime `json:"redeemedAt"`
}

// ExportedWebhook is the user's webhook in the export. It deliberately has no
// field for the signing secret.
type ExportedWebhook struct {
	URL       string              `json:"url"`
	Format    string              `json:"format"`
	Status    string              `json:"status"`
	CreatedAt platform.DotNetTime `json:"createdAt"`
}

// ExportedSubscriptionGrant is one payment source's entitlement in the user's
// subscription ledger.
type ExportedSubscriptionGrant struct {
	Source          string               `json:"source"`
	ExternalID      string               `json:"externalId"`
	Tier            string               `json:"tier"`
	ProductID       *string              `json:"productId"`
	BillingInterval *string              `json:"billingInterval"`
	Status          string               `json:"status"`
	PeriodEnd       *platform.DotNetTime `json:"periodEnd"`
	GraceUntil      *platform.DotNetTime `json:"graceUntil"`
	AutoRenew       bool                 `json:"autoRenew"`
	InTrial         bool                 `json:"inTrial"`
	HadTrial        bool                 `json:"hadTrial"`
	PurchasedAt     *platform.DotNetTime `json:"purchasedAt"`
	RevokeReason    *string              `json:"revokeReason"`
	LastEventAt     platform.DotNetTime  `json:"lastEventAt"`
	CreatedAt       platform.DotNetTime  `json:"createdAt"`
	UpdatedAt       platform.DotNetTime  `json:"updatedAt"`
}

// ExportedSubscriptionEvent is one audit record in the user's subscription
// ledger. Detail is embedded as JSON, null when the record has none.
type ExportedSubscriptionEvent struct {
	Source          string              `json:"source"`
	ExternalEventID *string             `json:"externalEventId"`
	EventType       string              `json:"eventType"`
	GrantExternalID *string             `json:"grantExternalId"`
	Outcome         string              `json:"outcome"`
	Detail          json.RawMessage     `json:"detail"`
	OccurredAt      platform.DotNetTime `json:"occurredAt"`
}

// newExportUserData builds the export. A nil reader yields an empty collection; a
// reader failure is returned so the handler renders a 500, not an empty section.
func newExportUserData(ctx context.Context, p *UserProfile, readers ExportReaders) (exportUserData, error) {
	zones := make([]exportedZonePreference, 0, len(p.ZonePreferences))
	for id, z := range p.ZonePreferences {
		zones = append(zones, exportedZonePreference{
			ZoneID:              id,
			NewApplicationPush:  z.NewApplicationPush,
			NewApplicationEmail: z.NewApplicationEmail,
			DecisionPush:        z.DecisionPush,
			DecisionEmail:       z.DecisionEmail,
		})
	}
	// The iOS share fetches the export repeatedly and ZonePreferences is a map.
	slices.SortFunc(zones, func(a, b exportedZonePreference) int {
		return cmp.Compare(a.ZoneID, b.ZoneID)
	})

	watchZones := []ExportedWatchZone{}
	if readers.WatchZones != nil {
		rows, err := readers.WatchZones.WatchZonesByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export watch zones: %w", err)
		}
		watchZones = rows
	}
	slices.SortFunc(watchZones, func(a, b ExportedWatchZone) int { return cmp.Compare(a.ID, b.ID) })

	notifs := []ExportedNotification{}
	if readers.Notifications != nil {
		rows, err := readers.Notifications.NotificationsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export notifications: %w", err)
		}
		notifs = rows
	}
	slices.SortFunc(notifs, func(a, b ExportedNotification) int { return cmp.Compare(a.ID, b.ID) })

	saved := []ExportedSavedApplication{}
	if readers.SavedApplications != nil {
		rows, err := readers.SavedApplications.SavedApplicationsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export saved applications: %w", err)
		}
		saved = rows
	}
	slices.SortFunc(saved, func(a, b ExportedSavedApplication) int { return cmp.Compare(a.ApplicationUID, b.ApplicationUID) })

	devices := []ExportedDeviceRegistration{}
	if readers.DeviceRegistrations != nil {
		rows, err := readers.DeviceRegistrations.DeviceRegistrationsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export device registrations: %w", err)
		}
		devices = rows
	}
	slices.SortFunc(devices, func(a, b ExportedDeviceRegistration) int { return cmp.Compare(a.Token, b.Token) })

	codes := []ExportedOfferCodeRedemption{}
	if readers.OfferCodeRedemptions != nil {
		rows, err := readers.OfferCodeRedemptions.OfferCodeRedemptionsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export offer-code redemptions: %w", err)
		}
		codes = rows
	}
	slices.SortFunc(codes, func(a, b ExportedOfferCodeRedemption) int { return cmp.Compare(a.Code, b.Code) })

	var webhook *ExportedWebhook
	if readers.Webhook != nil {
		row, found, err := readers.Webhook.WebhookByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export webhook: %w", err)
		}
		if found {
			webhook = &row
		}
	}

	grants := []ExportedSubscriptionGrant{}
	events := []ExportedSubscriptionEvent{}
	if readers.SubscriptionLedger != nil {
		grantRows, err := readers.SubscriptionLedger.SubscriptionGrantsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export subscription grants: %w", err)
		}
		eventRows, err := readers.SubscriptionLedger.SubscriptionEventsByUser(ctx, p.UserID)
		if err != nil {
			return exportUserData{}, fmt.Errorf("export subscription events: %w", err)
		}
		grants = append(grants, grantRows...)
		events = append(events, eventRows...)
	}

	return exportUserData{
		UserID: p.UserID,
		Email:  p.Email,
		NotificationPreferences: exportedNotificationPrefs{
			PushEnabled:        p.Preferences.PushEnabled,
			DigestDay:          weekdayName(p.Preferences.DigestDay),
			EmailDigestEnabled: p.Preferences.EmailDigestEnabled,
			SavedDecisionPush:  p.Preferences.SavedDecisionPush,
			SavedDecisionEmail: p.Preferences.SavedDecisionEmail,
			ZonePreferences:    zones,
		},
		Subscription: exportedSubscription{
			Tier:                          p.Tier.String(),
			ExpiresAt:                     platform.DotNetTimePtr(p.SubscriptionExpiry),
			OriginalTransactionID:         p.OriginalTransactionID,
			GracePeriodExpiresAt:          platform.DotNetTimePtr(p.GracePeriodExpiry),
			ProductID:                     p.SubscriptionProductID,
			InTrial:                       p.SubscriptionInTrial,
			LifetimeTier:                  p.LifetimeTier.String(),
			LifetimeOriginalTransactionID: p.LifetimeOriginalTransactionID,
			LifetimePurchasedAt:           platform.DotNetTimePtr(p.LifetimePurchasedAt),
			StripeCustomerID:              p.StripeCustomerID,
			AppAccountToken:               p.AppAccountToken,
		},
		WatchZones:           watchZones,
		Notifications:        notifs,
		SavedApplications:    saved,
		DeviceRegistrations:  devices,
		OfferCodeRedemptions: codes,
		Webhook:              webhook,
		SubscriptionGrants:   grants,
		SubscriptionEvents:   events,
	}, nil
}
