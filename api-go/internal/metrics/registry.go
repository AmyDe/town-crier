// Package metrics holds the towncrier.* OpenTelemetry business-metric
// instruments, registered against the global MeterProvider.
//
// Instrument names and tag keys are stable: changing them would
// break the App Insights dashboards and alerts that key on them.
//
// A nil *Registry is a no-op on every method.
package metrics

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// MeterName is the instrumentation scope for the business metrics. The OTel
// agent maps it to the App Insights AppMetrics SDK version tag; the towncrier.*
// instrument names are what dashboards key on, so the scope name itself is not
// load-bearing.
const MeterName = "towncrier"

// Registry holds the registered towncrier.* instruments. Build it once at boot
// from otel.Meter(MeterName) (after platform.SetupTelemetry has installed the
// global MeterProvider) and inject it through constructors.
type Registry struct {
	planitHTTPErrors metric.Int64Counter

	notificationsCreated metric.Int64Counter

	watchZonesCreated metric.Int64Counter
	watchZonesUpdated metric.Int64Counter
	watchZonesDeleted metric.Int64Counter

	pushDeliveryFailed metric.Int64Counter

	pushRecovered      metric.Int64Counter
	pushExpired        metric.Int64Counter
	pushResentInflight metric.Int64Counter
}

// New builds the registry from a meter. Construction errors are deliberately
// dropped: a missing instrument no-ops on record rather than aborting startup.
func New(meter metric.Meter) *Registry {
	r := &Registry{}

	counter := func(name string, opts ...metric.Int64CounterOption) metric.Int64Counter {
		inst, err := meter.Int64Counter(name, opts...)
		if err != nil {
			return nil
		}
		return inst
	}

	r.planitHTTPErrors = counter(
		"towncrier.planit.http_errors",
		metric.WithDescription("Non-2xx HTTP responses from PlanIt API"),
	)

	r.notificationsCreated = counter(
		"towncrier.notifications.created",
		metric.WithDescription("Notification records created (may or may not result in push)"),
	)

	r.watchZonesCreated = counter("towncrier.watchzones.created")
	r.watchZonesUpdated = counter("towncrier.watchzones.updated")
	r.watchZonesDeleted = counter("towncrier.watchzones.deleted")

	r.pushDeliveryFailed = counter(
		"towncrier.push.delivery_failed",
		metric.WithDescription("Per-device push send delivery failures (APNs or FCM), tagged by platform. Excludes routine invalid-token rejections (410/BadDeviceToken/UNREGISTERED etc.), which are expected churn the caller prunes, not a failure."),
	)

	r.pushRecovered = counter(
		"towncrier.push.recovered",
		metric.WithDescription("Pending pushes re-queued by recovery after an interrupted run"),
	)
	r.pushExpired = counter(
		"towncrier.push.expired",
		metric.WithDescription("Pending pushes dropped by recovery for exceeding the age limit"),
	)
	r.pushResentInflight = counter(
		"towncrier.push.resent_inflight",
		metric.WithDescription("Recovered pushes that an earlier run had attempted but never marked sent"),
	)

	return r
}

// PlanItHTTPError counts a non-2xx PlanIt response, tagged with the status code
// and authority. The tag keys (http.response.status_code, planit.authority_code)
// are stable so existing App Insights queries keep working.
func (r *Registry) PlanItHTTPError(ctx context.Context, statusCode, authorityID int) {
	if r == nil || r.planitHTTPErrors == nil {
		return
	}
	r.planitHTTPErrors.Add(ctx, 1, metric.WithAttributes(
		attribute.Int("http.response.status_code", statusCode),
		attribute.Int("planit.authority_code", authorityID),
	))
}

// NotificationCreated counts a notification record created, tagged by event_type
// ("NewApplication" | "DecisionUpdate") and sources ("Zone" | "Saved" | both).
func (r *Registry) NotificationCreated(ctx context.Context, eventType, sources string) {
	if r == nil || r.notificationsCreated == nil {
		return
	}
	r.notificationsCreated.Add(ctx, 1, metric.WithAttributes(
		attribute.String("event_type", eventType),
		attribute.String("sources", sources),
	))
}

// WatchZoneCreated counts a watch zone created.
func (r *Registry) WatchZoneCreated(ctx context.Context) {
	if r == nil || r.watchZonesCreated == nil {
		return
	}
	r.watchZonesCreated.Add(ctx, 1)
}

// WatchZoneUpdated counts a watch zone updated.
func (r *Registry) WatchZoneUpdated(ctx context.Context) {
	if r == nil || r.watchZonesUpdated == nil {
		return
	}
	r.watchZonesUpdated.Add(ctx, 1)
}

// WatchZoneDeleted counts a watch zone deleted.
func (r *Registry) WatchZoneDeleted(ctx context.Context) {
	if r == nil || r.watchZonesDeleted == nil {
		return
	}
	r.watchZonesDeleted.Add(ctx, 1)
}

// PushDeliveryFailed counts a per-device push send delivery failure (JWT/token
// mint failure, transport error, or exhausted retries) for the given platform
// ("apns" | "fcm"). Deliberately excludes a routine invalid-token rejection
// (410 Unregistered, 400 BadDeviceToken, UNREGISTERED, ...) — that is expected
// token churn the caller prunes, not a failure worth alerting on.
func (r *Registry) PushDeliveryFailed(ctx context.Context, platform string) {
	if r == nil || r.pushDeliveryFailed == nil {
		return
	}
	r.pushDeliveryFailed.Add(ctx, 1, metric.WithAttributes(attribute.String("platform", platform)))
}

// PushRecovered counts n pending pushes re-queued by recovery.
func (r *Registry) PushRecovered(ctx context.Context, n int) {
	if r == nil || r.pushRecovered == nil {
		return
	}
	r.pushRecovered.Add(ctx, int64(n))
}

// PushExpired counts n pending pushes dropped by recovery as too old.
func (r *Registry) PushExpired(ctx context.Context, n int) {
	if r == nil || r.pushExpired == nil {
		return
	}
	r.pushExpired.Add(ctx, int64(n))
}

// PushResentInflight counts n recovered pushes an earlier run had attempted
// but never marked sent, so a duplicate delivery is possible.
func (r *Registry) PushResentInflight(ctx context.Context, n int) {
	if r == nil || r.pushResentInflight == nil {
		return
	}
	r.pushResentInflight.Add(ctx, int64(n))
}
