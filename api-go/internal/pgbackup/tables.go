package pgbackup

// Table is one table in the backup. OrderBy is its primary key so a dump is
// deterministic.
type Table struct {
	Name    string
	OrderBy string
}

// Tables lists the tables that cannot be rebuilt from public data (user-owned
// rows and the address hide rules) in restore load order, parents before
// children. Adding a table here also needs a SELECT line in
// cmd/pgbootstrap/grants_backup.sql; cmd/pgmigrate grants it from this list.
var Tables = []Table{
	{Name: "users", OrderBy: "user_id"},
	{Name: "watch_zones", OrderBy: "id"},
	{Name: "saved_applications", OrderBy: "user_id, application_uid"},
	{Name: "notifications", OrderBy: "id"},
	{Name: "notification_state", OrderBy: "user_id"},
	{Name: "device_registrations", OrderBy: "user_id, token"},
	{Name: "offer_codes", OrderBy: "code"},
	{Name: "offer_code_redemptions", OrderBy: "id"},
	{Name: "subscription_reminders", OrderBy: "user_id, kind, period_end"},
	{Name: "subscription_grants", OrderBy: "id"},
	{Name: "subscription_events", OrderBy: "id"},
	{Name: "address_hides", OrderBy: "id"},
	{Name: "stats_excluded_domains", OrderBy: "domain"},
}

// Excluded lists the tables deliberately left out of the backup: public data
// or data derived from it, anonymous totals, short-lived operational state, and
// schema metadata.
// Every table in the schema must be in exactly one of Tables or Excluded.
var Excluded = []string{
	"application_locations",
	"applications",
	"apple_notifications",
	"application_event",
	"delta_seen",
	"goose_db_version",
	"leases",
	"planit_call",
	"poll_control",
	"poll_event",
	"poll_oracle_diff",
	"poll_window",
	"poll_window_member",
	"read_path_control",
	"seo_pages",
	"seo_redirects",
	"seo_state",
	"seo_town_applications",
	"seo_towns",
	"share_event_totals",
	"share_page_click_totals",
	"spatial_ref_sys",
	"webhook_deliveries",
	"webhook_endpoints",
}
