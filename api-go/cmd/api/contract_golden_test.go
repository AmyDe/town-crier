package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
)

var update = flag.Bool("update", false, "rewrite testdata/contract response goldens")

const (
	contractUser    = "auth0|contract-user"
	contractZoneID  = "00000000-0000-4000-8000-0000000000a1"
	contractShapeID = "00000000-0000-4000-8000-0000000000a2"
	contractAppName = "24/00123/FUL"
	contractAppUID  = "9001/" + contractAppName
	// Croydon, a real area id, so that the authority slug resolves both ways.
	contractPublicArea = 301
)

type contractZoneStore struct {
	fakeWatchZoneStore
}

func (f *contractZoneStore) Get(_ context.Context, _, zoneID string) (watchzones.WatchZone, error) {
	for _, z := range f.zones {
		if z.ID == zoneID {
			return z, nil
		}
	}
	return watchzones.WatchZone{}, watchzones.ErrNotFound
}

func (f *contractZoneStore) Save(_ context.Context, z watchzones.WatchZone) error {
	for i := range f.zones {
		if f.zones[i].ID == z.ID {
			f.zones[i] = z
			return nil
		}
	}
	f.zones = append(f.zones, z)
	return nil
}

type contractSavedStore struct {
	fakeSavedStore
	rows []savedapplications.SavedApplication
}

func (f *contractSavedStore) Save(_ context.Context, s savedapplications.SavedApplication) error {
	f.rows = append(f.rows, s)
	return nil
}

func (f *contractSavedStore) GetByUserID(context.Context, string) ([]savedapplications.SavedApplication, error) {
	return f.rows, nil
}

type contractDeviceStore struct {
	devicetokens.Store
	fakeDeviceCounts
	rows    []devicetokens.DeviceRegistration
	removed string
}

func (f *contractDeviceStore) GetByToken(context.Context, string, string) (*devicetokens.DeviceRegistration, error) {
	return nil, nil
}

func (f *contractDeviceStore) Save(_ context.Context, r devicetokens.DeviceRegistration) error {
	f.rows = append(f.rows, r)
	return nil
}

func (f *contractDeviceStore) Delete(_ context.Context, userID, token string) error {
	if userID == contractUser {
		f.removed = token
	}
	return nil
}

type contractAppStore struct {
	fakeAppStore
	apps     []applications.PlanningApplication
	clusters []applications.Cluster
}

func (f contractAppStore) RecentNearPoint(context.Context, float64, float64, float64, int) ([]applications.PlanningApplication, error) {
	return f.apps, nil
}

func (f contractAppStore) FindClustersInZone(context.Context, applications.ClusterQuery) ([]applications.Cluster, error) {
	return f.clusters, nil
}

func (f contractAppStore) GetByAuthorityAndName(_ context.Context, authorityCode, name string) (applications.PlanningApplication, bool, error) {
	for _, a := range f.apps {
		if a.CanonicalUID() == authorityCode+"/"+name {
			return a, true, nil
		}
	}
	return applications.PlanningApplication{}, false, nil
}

func (f contractAppStore) FindNearbyPage(context.Context, float64, float64, float64, int, string) ([]applications.PlanningApplication, string, error) {
	return f.apps, "", nil
}

type contractUnread struct {
	notifStoreReader
}

func (contractUnread) GetLatestUnreadByApplications(context.Context, string, []string) (map[string]notifications.LatestUnread, error) {
	decision := "Permitted"
	return map[string]notifications.LatestUnread{"PlanIt-0001": {
		ApplicationUID: "PlanIt-0001",
		EventType:      notifications.EventType("DecisionUpdate"),
		Decision:       &decision,
		CreatedAt:      time.Date(2026, 3, 13, 9, 30, 0, 0, time.UTC),
	}}, nil
}

type contractWorld struct {
	profiles *fakeProfileStore
	zones    *contractZoneStore
	saved    *contractSavedStore
	apps     contractAppStore
	hooks    webhookDeps
	devices  *contractDeviceStore
	play     *playbilling.Service
	ledger   *contractLedger
}

func (w *contractWorld) router() http.Handler {
	validator := staticValidator{claims: auth.Claims{Subject: contractUser}}
	return newRouter(validator, nil, w.profiles, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{},
		w.devices, nil, contractUnread{}, w.zones, w.apps, w.saved,
		nil, nil, nil, nil, "", "", nil, nil, "", nil, metrics.New(noop.NewMeterProvider().Meter("contract")), nil, 60, 60,
		pollingAdminDeps{}, nil, nil, nil, nil, w.hooks, fakeHideStore{}, slog.New(slog.DiscardHandler), withPlayBilling(w.play))
}

func (w *contractWorld) profile() *profiles.UserProfile { return w.profiles.byID[contractUser] }

func ptr[T any](v T) *T { return &v }

func fullApplication() applications.PlanningApplication {
	day := func(month time.Month, d int) *time.Time { return ptr(time.Date(2026, month, d, 0, 0, 0, 0, time.UTC)) }
	return applications.PlanningApplication{
		Name:          contractAppName,
		UID:           "PlanIt-0001",
		AreaName:      "Exampleton",
		AreaID:        9001,
		Address:       "1 Example Street, Exampleton",
		Postcode:      ptr("ZZ1 1ZZ"),
		Description:   "Loft conversion with rear dormer and solar panels",
		AppType:       ptr("Full"),
		AppState:      ptr("Permitted"),
		AppSize:       ptr("Small"),
		StartDate:     day(time.January, 15),
		DecidedDate:   day(time.March, 12),
		ConsultedDate: day(time.February, 5),
		Longitude:     ptr(0.122),
		Latitude:      ptr(52.206),
		URL:           ptr("https://planning.example.org/24-00123-FUL"),
		Link:          ptr("https://planit.example.org/planapplic/24-00123-FUL"),
		LastDifferent: time.Date(2026, 3, 13, 9, 30, 0, 0, time.UTC),
	}
}

func sparseApplication() applications.PlanningApplication {
	return applications.PlanningApplication{
		Name:          "24/00456/LBC",
		UID:           "PlanIt-0002",
		AreaName:      "Exampleton",
		AreaID:        9001,
		Address:       "2 Example Street, Exampleton",
		Description:   "Replacement windows",
		LastDifferent: time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC),
	}
}

// publicApplications are one application in a known authority and one in an
// area that the authorities data does not hold.
func publicApplications() []applications.PlanningApplication {
	known := fullApplication()
	known.AreaID, known.AreaName = contractPublicArea, "Croydon"
	return []applications.PlanningApplication{known, sparseApplication()}
}

// publicClusters holds a pin, a splittable bubble, a stacked cell and a pin
// whose area has no authority slug.
func publicClusters() []applications.Cluster {
	id := func(area, name string) applications.PlanningApplicationID {
		return applications.PlanningApplicationID{Authority: area, Name: name}
	}
	return []applications.Cluster{
		{Latitude: 52.206, Longitude: 0.122, Count: 1, StatusCounts: map[string]int{"Permitted": 1}, Member: ptr(id("301", contractAppName))},
		{Latitude: 52.207, Longitude: 0.124, Count: 5, StatusCounts: map[string]int{"Undecided": 3, "Rejected": 2}},
		{Latitude: 52.208, Longitude: 0.125, Count: 2, StatusCounts: map[string]int{"Undecided": 2}, Members: []applications.PlanningApplicationID{id("301", "24/00789/HSE"), id("301", contractAppName)}},
		{Latitude: 52.204, Longitude: 0.119, Count: 1, StatusCounts: map[string]int{"Conditions": 1}, Member: ptr(id("9001", "24/00456/LBC"))},
	}
}

func contractBoundary() watchzones.Boundary {
	return watchzones.Boundary{
		{Longitude: 0.118, Latitude: 52.204},
		{Longitude: 0.126, Latitude: 52.204},
		{Longitude: 0.126, Latitude: 52.209},
		{Longitude: 0.118, Latitude: 52.209},
		{Longitude: 0.118, Latitude: 52.204},
	}
}

func contractZone(id string, created int, push, email bool) watchzones.WatchZone {
	return watchzones.WatchZone{
		ID: id, UserID: contractUser, Name: "Old name",
		Latitude: 51, Longitude: -1, RadiusMetres: 100,
		CreatedAt:   time.Date(2026, 1, created, 0, 0, 0, 0, time.UTC),
		PushEnabled: push, EmailInstantEnabled: email,
	}
}

func newContractWorld(tier profiles.SubscriptionTier) *contractWorld {
	store := newFakeProfileStore()
	p := &profiles.UserProfile{UserID: contractUser, Tier: tier}
	if tier != profiles.TierFree {
		p.SubscriptionExpiry = ptr(time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC))
		p.SubscriptionProductID = ptr("uk.towncrierapp.pro.monthly")
		p.OriginalTransactionID = ptr("contract-transaction")
		p.SubscriptionAutoRenew = ptr(true)
	}
	p.AppAccountToken = ptr("00000000-0000-4000-8000-0000000000b1")
	store.byID[contractUser] = p
	return &contractWorld{
		profiles: store,
		zones:    &contractZoneStore{},
		saved:    &contractSavedStore{},
		devices:  &contractDeviceStore{},
		apps:     contractAppStore{apps: []applications.PlanningApplication{fullApplication(), sparseApplication()}},
	}
}

// contractCase drives one contract through the real router. The request golden,
// when there is one, is the body; stored returns what the handler kept, keyed
// like the golden.
type contractCase struct {
	name   string
	route  string
	path   string
	status int
	setup  func() *contractWorld
	// request and response say which golden files the contract has.
	request, response bool
	stored            func(*contractWorld) map[string]any
	// expect adjusts the golden into the values the store must hold.
	expect func(t *testing.T, golden map[string]any)
	// redact fixes the response values that differ on every run.
	redact func([]byte) []byte
}

func storedZone(z watchzones.WatchZone) map[string]any {
	var boundary any
	if len(z.Boundary) > 0 {
		ring := make([][2]float64, len(z.Boundary))
		for i, v := range z.Boundary {
			ring[i] = [2]float64{v.Longitude, v.Latitude}
		}
		boundary = map[string]any{"type": "Polygon", "coordinates": []any{ring}}
	}
	return map[string]any{
		"name": z.Name, "latitude": z.Latitude, "longitude": z.Longitude, "radiusMetres": z.RadiusMetres,
		"pushEnabled": z.PushEnabled, "emailInstantEnabled": z.EmailInstantEnabled,
		"boundary": boundary, "workTags": append([]string{}, z.WorkTags...), "workTagGroups": append([]string{}, z.WorkTagGroups...),
	}
}

// expectZone allows the golden to omit the optional keys, and replaces the
// client's centre and radius with the ones the server derives from a polygon.
func expectZone(t *testing.T, golden map[string]any) {
	t.Helper()
	for key, untouched := range map[string]any{"boundary": nil, "workTags": []any{}, "workTagGroups": []any{}} {
		if _, ok := golden[key]; !ok {
			golden[key] = untouched
		}
	}
	if golden["boundary"] == nil {
		return
	}
	b, err := watchzones.NewBoundary(contractBoundary())
	if err != nil {
		t.Fatal(err)
	}
	golden["latitude"], golden["longitude"] = b.Centroid()
	golden["radiusMetres"] = b.EnclosingRadiusMetres()
}

func createCase(name string, response bool) contractCase {
	return contractCase{
		name: name, route: "POST /v1/me/watch-zones", path: "/v1/me/watch-zones", status: http.StatusCreated,
		setup:   func() *contractWorld { return newContractWorld(profiles.TierPro) },
		request: true, response: response,
		stored: func(w *contractWorld) map[string]any {
			if len(w.zones.zones) != 1 {
				return nil
			}
			return storedZone(w.zones.zones[0])
		},
		expect: expectZone,
	}
}

// patchCase starts from a zone that differs from the golden in every field the
// golden sets, so that a dropped field shows.
func patchCase(name string, setup func() *contractWorld) contractCase {
	const zoneID = contractZoneID
	return contractCase{
		name: name, route: "PATCH /v1/me/watch-zones/{zoneId}", path: "/v1/me/watch-zones/" + zoneID,
		status: http.StatusOK, setup: setup, request: true, response: true,
		stored: func(w *contractWorld) map[string]any {
			z, err := w.zones.Get(context.Background(), contractUser, zoneID)
			if err != nil {
				return nil
			}
			return storedZone(z)
		},
		expect: expectZone,
	}
}

func oneZone(tier profiles.SubscriptionTier, zone watchzones.WatchZone) func() *contractWorld {
	return func() *contractWorld {
		w := newContractWorld(tier)
		w.zones.zones = []watchzones.WatchZone{zone}
		return w
	}
}

func preferencesCase(name string, initial profiles.ZonePreferences) contractCase {
	return contractCase{
		name: name, route: "PUT /v1/me/watch-zones/{zoneId}/preferences",
		path: "/v1/me/watch-zones/" + contractZoneID + "/preferences", status: http.StatusOK,
		setup: func() *contractWorld {
			w := newContractWorld(profiles.TierPro)
			w.profile().SetZonePreferences(contractZoneID, initial)
			return w
		},
		request: true, response: true,
		stored: func(w *contractWorld) map[string]any {
			p := w.profile().GetZonePreferences(contractZoneID)
			return map[string]any{
				"zoneId":             contractZoneID,
				"newApplicationPush": p.NewApplicationPush, "newApplicationEmail": p.NewApplicationEmail,
				"decisionPush": p.DecisionPush, "decisionEmail": p.DecisionEmail,
			}
		},
	}
}

func meCase(name string, initial profiles.NotificationPreferences) contractCase {
	return contractCase{
		name: name, route: "PATCH /v1/me", path: "/v1/me", status: http.StatusOK,
		setup: func() *contractWorld {
			w := newContractWorld(profiles.TierPro)
			w.profile().Preferences = initial
			return w
		},
		request: true, response: true,
		stored: func(w *contractWorld) map[string]any {
			p := w.profile().Preferences
			return map[string]any{
				"pushEnabled": p.PushEnabled, "digestDay": p.DigestDay.String(), "emailDigestEnabled": p.EmailDigestEnabled,
				"savedDecisionPush": p.SavedDecisionPush, "savedDecisionEmail": p.SavedDecisionEmail,
			}
		},
	}
}

func saveCase(name string) contractCase {
	return contractCase{
		name: name, route: "PUT /v1/me/saved-applications/{applicationUid...}",
		path:   "/v1/me/saved-applications/" + strings.ReplaceAll(contractAppUID, "/", "%2F"),
		status: http.StatusNoContent,
		setup:  func() *contractWorld { return newContractWorld(profiles.TierFree) },

		request: true,
		stored: func(w *contractWorld) map[string]any {
			if len(w.saved.rows) != 1 || w.saved.rows[0].UserID != contractUser {
				return nil
			}
			row := w.saved.rows[0]
			return map[string]any{"uid": row.ApplicationUID, "areaId": row.AuthorityID, "name": row.Application.Name}
		},
		expect: func(_ *testing.T, golden map[string]any) {
			// A body-less save takes its identity from the path, and the
			// server ignores the rest of the legacy snapshot.
			golden["uid"], golden["areaId"], golden["name"] = orDefault(golden["uid"], contractAppUID), orDefault(golden["areaId"], 9001.0), orDefault(golden["name"], contractAppName)
			for key := range golden {
				if !slices.Contains([]string{"uid", "areaId", "name"}, key) {
					delete(golden, key)
				}
			}
		},
	}
}

func orDefault(v, fallback any) any {
	if v == nil {
		return fallback
	}
	return v
}

func registerDeviceCase(name, platform string) contractCase {
	return contractCase{
		name: name, route: "PUT /v1/me/device-token", path: "/v1/me/device-token",
		status:  http.StatusNoContent,
		setup:   func() *contractWorld { return newContractWorld(profiles.TierFree) },
		request: true,
		stored: func(w *contractWorld) map[string]any {
			if len(w.devices.rows) != 1 || w.devices.rows[0].UserID != contractUser {
				return nil
			}
			row := w.devices.rows[0]
			return map[string]any{"token": row.Token, "platform": row.Platform.String()}
		},
		expect: func(_ *testing.T, golden map[string]any) { golden["platform"] = platform },
	}
}

func removeDeviceCase(name string) contractCase {
	return contractCase{
		name: name, route: "DELETE /v1/me/device-token", path: "/v1/me/device-token",
		status:  http.StatusNoContent,
		setup:   func() *contractWorld { return newContractWorld(profiles.TierFree) },
		request: true,
		stored: func(w *contractWorld) map[string]any {
			return map[string]any{"token": w.devices.removed}
		},
	}
}

func getCase(name, route, path string, setup func() *contractWorld) contractCase {
	return contractCase{name: name, route: route, path: path, status: http.StatusOK, setup: setup, response: true}
}

func contractCases() []contractCase {
	free := func() *contractWorld { return newContractWorld(profiles.TierFree) }
	paid := func() *contractWorld {
		w := newContractWorld(profiles.TierPro)
		w.profile().Preferences = profiles.NotificationPreferences{
			PushEnabled: true, DigestDay: time.Wednesday, SavedDecisionEmail: true,
		}
		return w
	}

	anonymous := func() *contractWorld {
		w := newContractWorld(profiles.TierFree)
		w.apps = contractAppStore{apps: publicApplications(), clusters: publicClusters()}
		return w
	}

	// A Free caller with two zones: the newer one is paused.
	twoZones := func() *contractWorld {
		w := newContractWorld(profiles.TierFree)
		circle := contractZone(contractZoneID, 1, true, false)
		circle.Name, circle.Latitude, circle.Longitude, circle.RadiusMetres = "Example Square", 52.2053, 0.1218, 1500
		circle.WorkTags, circle.WorkTagGroups = []string{"loft_dormer"}, []string{"renewables"}
		shape := contractZone(contractShapeID, 2, false, true)
		shape.Name, shape.Boundary = "Example Field", contractBoundary()
		shape.Latitude, shape.Longitude = shape.Boundary.Centroid()
		shape.RadiusMetres = shape.Boundary.EnclosingRadiusMetres()
		shape.WorkTags, shape.WorkTagGroups = []string{"solar_pv"}, []string{"builders"}
		w.zones.zones = []watchzones.WatchZone{circle, shape}
		return w
	}
	pausedPatch := func() *contractWorld {
		w := newContractWorld(profiles.TierFree)
		older := contractZone(contractShapeID, 1, true, true)
		newer := contractZone(contractZoneID, 2, true, true)
		newer.Boundary = contractBoundary()
		newer.WorkTags, newer.WorkTagGroups = []string{"loft_dormer"}, []string{"renewables"}
		w.zones.zones = []watchzones.WatchZone{older, newer}
		return w
	}
	// The patch golden reverts to a circle and says nothing about work tags, so
	// the stored ones survive it.
	alertsOff := patchCase("zone-update-alerts-off", pausedPatch)
	alertsOff.expect = func(t *testing.T, golden map[string]any) {
		t.Helper()
		golden["workTags"], golden["workTagGroups"] = []any{"loft_dormer"}, []any{"renewables"}
		expectZone(t, golden)
	}

	circleWithShape := contractZone(contractZoneID, 1, false, false)
	circleWithShape.Boundary = contractBoundary()

	allOff := profiles.NotificationPreferences{DigestDay: time.Monday}
	allOn := profiles.NotificationPreferences{PushEnabled: true, DigestDay: time.Monday, EmailDigestEnabled: true, SavedDecisionPush: true, SavedDecisionEmail: true}

	return append(append(webhookContractCases(), playContractCases()...), []contractCase{
		saveCase("saved-application-save"),
		saveCase("saved-application-save-legacy"),
		registerDeviceCase("device-token-register-ios", "Ios"),
		registerDeviceCase("device-token-register-android", "Android"),
		removeDeviceCase("device-token-remove"),
		getCase("saved-application-list", "GET /v1/me/saved-applications", "/v1/me/saved-applications", func() *contractWorld {
			w := free()
			for _, a := range w.apps.apps {
				w.saved.rows = append(w.saved.rows, savedapplications.NewSavedApplication(contractUser, a, time.Date(2026, 4, 1, 10, 15, 30, 0, time.UTC)))
			}
			return w
		}),

		getCase("zone-preferences-get", "GET /v1/me/watch-zones/{zoneId}/preferences", "/v1/me/watch-zones/"+contractZoneID+"/preferences", func() *contractWorld {
			w := free()
			w.profile().SetZonePreferences(contractZoneID, profiles.ZonePreferences{NewApplicationEmail: true, DecisionPush: true})
			return w
		}),
		preferencesCase("zone-preferences-save", profiles.ZonePreferences{}),
		preferencesCase("zone-preferences-save-mixed", profiles.ZonePreferences{NewApplicationEmail: true, DecisionPush: true}),

		createCase("zone-create", true),
		createCase("zone-create-shape", true),
		createCase("zone-create-alerts-off", false),
		createCase("zone-create-work-tags", true),

		patchCase("zone-update", oneZone(profiles.TierPro, circleWithShape)),
		patchCase("zone-update-shape", oneZone(profiles.TierPro, contractZone(contractZoneID, 1, false, false))),
		alertsOff,
		patchCase("zone-update-work-tags", oneZone(profiles.TierPro, contractZone(contractZoneID, 1, false, false))),

		getCase("zone-list", "GET /v1/me/watch-zones", "/v1/me/watch-zones", twoZones),
		getCase("zone-application-list", "GET /v1/me/watch-zones/{zoneId}/applications", "/v1/me/watch-zones/"+contractZoneID+"/applications", twoZones),

		getCase("me-get", "GET /v1/me", "/v1/me", paid),
		getCase("me-get-free", "GET /v1/me", "/v1/me", func() *contractWorld {
			w := free()
			w.profile().AppAccountToken = nil
			w.profile().Preferences = profiles.NotificationPreferences{DigestDay: time.Friday, EmailDigestEnabled: true, SavedDecisionPush: true}
			return w
		}),
		getCase("public-near-point", "GET /v1/applications/near-point",
			"/v1/applications/near-point?lat=52.2053&lng=0.1218&radius=1500&limit=200&sort=recent", anonymous),
		getCase("public-clusters", "GET /v1/applications/clusters",
			"/v1/applications/clusters?lat=52.2053&lng=0.1218&radius=1500&bbox=0.1,52.19,0.14,52.22&zoom=14", anonymous),
		getCase("public-application-by-slug", "GET /v1/applications/by-slug/{authoritySlug}/{ref...}",
			"/v1/applications/by-slug/croydon/"+contractAppName, anonymous),

		meCase("me-update", allOff),
		meCase("me-update-off", allOn),
	}...)
}

func readGolden(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeJSON(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	return v
}

// sameJSON compares decoded JSON. Numbers may differ in the last bits because
// arm64 fuses the floating-point operations behind a polygon's centre and radius.
func sameJSON(a, b any) bool {
	switch a := a.(type) {
	case float64:
		b, ok := b.(float64)
		return ok && math.Abs(a-b) <= 1e-7*math.Max(1, math.Abs(a))
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, sameJSON)
	case map[string]any:
		b, ok := b.(map[string]any)
		return ok && maps.EqualFunc(a, b, sameJSON)
	default:
		return a == b
	}
}

func TestContract_Goldens(t *testing.T) {
	t.Parallel()

	for _, tc := range contractCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := tc.setup()
			method, _, _ := strings.Cut(tc.route, " ")
			var body []byte
			if tc.request {
				if raw := readGolden(t, tc.name+".request.json"); string(bytes.TrimSpace(raw)) != "null" {
					body = raw
				}
			}
			req := httptest.NewRequestWithContext(t.Context(), method, tc.path, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer contract")
			rec := httptest.NewRecorder()
			w.router().ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.status, rec.Body)
			}

			if tc.stored != nil {
				golden := map[string]any{}
				if body != nil {
					golden = decodeJSON(t, body).(map[string]any)
				}
				if tc.expect != nil {
					tc.expect(t, golden)
				}
				stored, err := json.Marshal(tc.stored(w))
				if err != nil {
					t.Fatal(err)
				}
				wanted, err := json.Marshal(golden)
				if err != nil {
					t.Fatal(err)
				}
				if got, want := decodeJSON(t, stored), decodeJSON(t, wanted); !sameJSON(got, want) {
					t.Errorf("stored values differ from %s.request.json\nstored: %s\n  want: %s", tc.name, stored, wanted)
				}
			}

			if !tc.response {
				return
			}
			file := tc.name + ".response.json"
			got := rec.Body.Bytes()
			if tc.redact != nil {
				got = tc.redact(got)
			}
			if *update {
				var indented bytes.Buffer
				if err := json.Indent(&indented, got, "", "  "); err != nil {
					t.Fatal(err)
				}
				indented.WriteByte('\n')
				if err := os.WriteFile(filepath.Join(contractDir, file), indented.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if !sameJSON(decodeJSON(t, got), decodeJSON(t, readGolden(t, file))) {
				t.Errorf("response differs from %s; rerun with -update and review the diff\ngot: %s", file, got)
			}
		})
	}
}

// Every golden file, contract in routes.json and Go case must match one to one.
func TestContract_EveryGoldenIsDeclaredAndExercised(t *testing.T) {
	t.Parallel()

	declared := map[string]string{}
	for _, r := range readContractRoutes(t) {
		for _, c := range r.Contracts {
			declared[c.Name] = r.pattern()
		}
	}
	files := map[string]bool{}
	for _, tc := range contractCases() {
		if declared[tc.name] != tc.route {
			t.Errorf("routes.json must list contract %q under %q", tc.name, tc.route)
		}
		delete(declared, tc.name)
		files[tc.name+".request.json"] = tc.request
		files[tc.name+".response.json"] = tc.response
	}
	for name := range declared {
		t.Errorf("contract %q has no Go case", name)
	}

	for file, wanted := range files {
		_, err := os.Stat(filepath.Join(contractDir, file))
		if wanted && errors.Is(err, fs.ErrNotExist) && !*update {
			t.Errorf("missing %s", file)
		}
	}
	entries, err := os.ReadDir(contractDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if name := e.Name(); name != "routes.json" && name != "README.md" && !files[name] {
			t.Errorf("%s belongs to no contract case", name)
		}
	}
}
