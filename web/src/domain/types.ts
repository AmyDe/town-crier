type Brand<T, B extends string> = T & { readonly __brand: B };

export type ApplicationUid = Brand<string, "ApplicationUid">;
export type WatchZoneId = Brand<string, "WatchZoneId">;
export type AuthorityId = Brand<number, "AuthorityId">;

export function asApplicationUid(value: string): ApplicationUid {
  return value as ApplicationUid;
}

export function asWatchZoneId(value: string): WatchZoneId {
  return value as WatchZoneId;
}

export function asAuthorityId(value: number): AuthorityId {
  return value as AuthorityId;
}

/**
 * PlanIt application state vocabulary. Identifiers are PascalCase and match the
 * exact wire string PlanIt sends in `app_state`.
 *
 * The four states that trigger decision alerts are:
 * Permitted, Conditions, Rejected, Appealed.
 */
export type ApplicationStatus =
  | "Undecided"
  | "Permitted"
  | "Conditions"
  | "Rejected"
  | "Withdrawn"
  | "Appealed"
  | "Unresolved"
  | "Referred"
  | "Not Available";

/**
 * Wire-format tag distinguishing the lifecycle event a notification was raised
 * for. Matches the API's `NotificationEventType`, which serialises as a string.
 *
 * - `NewApplication` — a new planning application appeared in PlanIt.
 * - `DecisionUpdate` — a previously-tracked application transitioned to a
 *   decision state (Permitted, Conditions, Rejected, Appealed).
 */
export type NotificationEventType = "NewApplication" | "DecisionUpdate";

export type SubscriptionTier = "Free" | "Personal" | "Pro";

/**
 * Server-side sort vocabulary for the watch-zone applications list. These map
 * one-to-one onto the `?sort=` values the API accepts
 * (`GET /v1/me/watch-zones/{zoneId}/applications`); an absent param defaults to
 * `distance` (nearest-first).
 */
export type ApplicationsSort =
  | "recent-activity"
  | "newest"
  | "oldest"
  | "status"
  | "distance";

/**
 * Matches the API's numeric day-of-week enum.
 * 0 = Sunday, 1 = Monday, ..., 6 = Saturday.
 */
export type DayOfWeek = 0 | 1 | 2 | 3 | 4 | 5 | 6;

export const DAY_OF_WEEK_LABELS: Record<DayOfWeek, string> = {
  0: 'Sunday',
  1: 'Monday',
  2: 'Tuesday',
  3: 'Wednesday',
  4: 'Thursday',
  5: 'Friday',
  6: 'Saturday',
};

export interface Coordinates {
  readonly latitude: number;
  readonly longitude: number;
}

export interface UserProfile {
  readonly userId: string;
  readonly pushEnabled: boolean;
  readonly emailDigestEnabled: boolean;
  readonly digestDay: DayOfWeek;
  /**
   * Profile-level toggle for push notifications when a saved application's
   * decision changes (Permitted, Conditions, Rejected, Appealed). Defaults
   * to true on the API for new and legacy users.
   */
  readonly savedDecisionPush: boolean;
  /**
   * Profile-level toggle for email notifications when a saved application's
   * decision changes. Defaults to true on the API for new and legacy users.
   */
  readonly savedDecisionEmail: boolean;
  readonly tier: SubscriptionTier;
  /** Absent from an API that predates billing. Null when Free. */
  readonly subscriptionSource?: SubscriptionSource | null;
  readonly subscriptionAutoRenew?: boolean;
  /**
   * RFC 3339. Null for Free, lifetime and open-ended grants. In the past while
   * a failed renewal payment is being retried.
   */
  readonly subscriptionPeriodEnd?: string | null;
  readonly appAccountToken?: string;
}

export type SubscriptionSource =
  | "apple"
  | "apple_lifetime"
  | "google"
  | "google_lifetime"
  | "stripe"
  | "stripe_lifetime"
  | "offer_code"
  | "admin";

export type BillingPlan = "personal_monthly" | "pro_monthly" | "pro_annual" | "pro_lifetime";

export type CheckoutOutcome = "pending" | "active" | "rejected_non_uk_card";

export interface BillingStatus {
  readonly available: boolean;
  readonly lastCheckoutOutcome: CheckoutOutcome | null;
  /** False once the user has had their one free trial, from any seller. */
  readonly trialAvailable: boolean;
  /** Present while a plan change waits for the end of the paid period. */
  readonly scheduledChange?: ScheduledPlanChange;
}

export interface ScheduledPlanChange {
  readonly plan: BillingPlan;
  /** RFC 3339. */
  readonly startsAt: string;
}

export interface ZoneNotificationPreferences {
  readonly zoneId: WatchZoneId;
  readonly newApplicationPush: boolean;
  readonly newApplicationEmail: boolean;
  readonly decisionPush: boolean;
  readonly decisionEmail: boolean;
}

/**
 * GeoJSON `Polygon` wire shape for a custom-shape watch zone's boundary.
 * `coordinates` holds exactly one ring (no holes, no multi-polygon), and each
 * vertex is `[longitude, latitude]` (RFC 7946 order), the reverse of
 * `Coordinates`.
 */
export interface WatchZoneBoundary {
  readonly type: 'Polygon';
  readonly coordinates: readonly (readonly (readonly [number, number])[])[];
}

export interface WatchZoneSummary {
  readonly id: WatchZoneId;
  readonly name: string;
  readonly latitude: number;
  readonly longitude: number;
  readonly radiusMetres: number;
  readonly pushEnabled: boolean;
  readonly emailInstantEnabled: boolean;
  /**
   * True when the zone exceeds the caller's tier zone limit and no longer
   * generates notifications. Derived server-side; never compute it client-side.
   */
  readonly paused: boolean;
  /**
   * `null` for a circle zone, a GeoJSON `Polygon` for a custom shape.
   * `latitude`/`longitude`/`radiusMetres` stay the derived centroid and
   * enclosing radius either way.
   */
  readonly boundary: WatchZoneBoundary | null;
  /** Keys of the single work tags the zone alerts about; `[]` means every application. */
  readonly workTags: readonly string[];
  /** Keys of the work tag groups the zone alerts about; `[]` means none selected. */
  readonly workTagGroups: readonly string[];
}

export interface WorkTag {
  readonly key: string;
  readonly label: string;
}

export interface WorkTagGroup {
  readonly key: string;
  readonly label: string;
  readonly tags: readonly string[];
}

/** Server-owned vocabulary from `GET /v1/work-tags`: tags in vocabulary order, groups in display order. */
export interface WorkTagCatalog {
  readonly version: number;
  readonly tags: readonly WorkTag[];
  readonly groups: readonly WorkTagGroup[];
}

export interface PlanningApplication {
  readonly name: string;
  readonly uid: ApplicationUid;
  readonly areaName: string;
  readonly areaId: AuthorityId;
  readonly address: string;
  readonly postcode: string | null;
  readonly description: string;
  readonly appType: string;
  readonly appState: string;
  readonly appSize: string | null;
  readonly startDate: string | null;
  readonly decidedDate: string | null;
  readonly consultedDate: string | null;
  readonly longitude: number | null;
  readonly latitude: number | null;
  readonly url: string | null;
  readonly link: string | null;
  readonly lastDifferent: string;
  /**
   * Populated only by the per-zone applications endpoint — `null` for
   * applications fetched by uid or via paths that do not surface the
   * watermark-aware row data.
   */
  readonly latestUnreadEvent: LatestUnreadEvent | null;
}

/**
 * Per-row unread-notification descriptor surfaced by
 * `GET /v1/me/watch-zones/{zoneId}/applications`. `null` when no notification
 * exists strictly after the user's `lastReadAt` watermark for this row, or the
 * user has no watermark document yet (first-touch path; clients seed via
 * `GET /v1/me/notification-state`).
 */
export interface LatestUnreadEvent {
  readonly type: NotificationEventType;
  /** Raw PlanIt decision string for `DecisionUpdate` events; `null` otherwise. */
  readonly decision: string | null;
  /** ISO-8601 instant the notification was raised. */
  readonly createdAt: string;
}

export interface PlanningApplicationSummary {
  readonly uid: ApplicationUid;
  readonly name: string;
  readonly address: string;
  readonly postcode: string | null;
  readonly description: string;
  readonly appType: string;
  readonly appState: string;
  readonly areaName: string;
  /**
   * Numeric authority (PlanIt area) id. Together with `name` it forms the
   * composite key the detail page point-reads via
   * `GET /v1/applications/{authority}/{name...}` — carried in router navigation
   * state so a tapped list row resolves without a uid endpoint.
   */
  readonly areaId: AuthorityId;
  readonly startDate: string | null;
  readonly url: string | null;
  /**
   * Geographic location, when the upstream PlanIt record carried one.
   * Drives the distance sort on the Applications list.
   */
  readonly latitude: number | null;
  readonly longitude: number | null;
  /**
   * The latest notification raised for this application that is strictly
   * newer than the user's read-state watermark. `null` for already-read rows
   * and first-touch users (no watermark yet).
   */
  readonly latestUnreadEvent: LatestUnreadEvent | null;
}

/**
 * One ranked row of the anonymous `GET /v1/applications/search` endpoint.
 * `reference` is `planit_name`, NOT `uid` — the API returns it that way
 * specifically so `domain/share-link.ts` can build a resolving share URL
 * without any further lookup or transformation.
 */
export interface SearchResult {
  readonly reference: string;
  readonly authoritySlug: string;
  readonly authorityName: string;
  readonly address: string;
  readonly appState: string | null;
  readonly startDate: string | null;
  readonly decidedDate: string | null;
}

/**
 * The composite key of the lone application in a single-member cluster cell,
 * present iff `count == 1`. `authority` is the areaId as a decimal string and
 * `name` is the PlanIt case reference (which may contain slashes). Together they
 * point-read the full record via `GET /v1/applications/{authority}/{name...}`.
 */
export interface ClusterMember {
  readonly authority: string;
  readonly name: string;
}

/**
 * A server-computed aggregate of planning applications for one grid cell of the
 * watch-zone map.
 *
 * When `count > 1` the cell renders as an amber count bubble and `member` is
 * `null`; a tap zooms in. When `count == 1` the cell holds a single application,
 * so `member` carries its identity and `statusCounts` its lone status — enough
 * to draw a status-coloured pin and, on tap, point-read the full record.
 */
export interface MapCluster {
  /** Cell centroid latitude — the mean position of the cell's members. */
  readonly latitude: number;
  /** Cell centroid longitude — the mean position of the cell's members. */
  readonly longitude: number;
  /** Number of applications collapsed into this cell. */
  readonly count: number;
  /** Per-status breakdown of the cell's members; the values sum to `count`. */
  readonly statusCounts: Readonly<Record<string, number>>;
  /** The single member's identity, present iff `count == 1`. */
  readonly member: ClusterMember | null;
}

/** Whether this cell holds exactly one application (a pin, not a bubble). */
export function clusterIsSingleMember(cluster: MapCluster): boolean {
  return cluster.count === 1;
}

/**
 * The lone application's PlanIt `app_state` for a single-member cell — drives
 * the status-coloured pin. `null` for multi-member cells (which render as an
 * amber bubble) and for a single cell that carries no status counts.
 */
export function clusterMemberStatus(cluster: MapCluster): string | null {
  if (cluster.count !== 1) {
    return null;
  }
  const keys = Object.keys(cluster.statusCounts);
  return keys[0] ?? null;
}

export interface SavedApplication {
  readonly applicationUid: ApplicationUid;
  readonly savedAt: string;
  readonly application: PlanningApplicationSummary;
}

export interface GeocodeResult {
  readonly latitude: number;
  readonly longitude: number;
}

export interface DesignationContext {
  readonly isWithinConservationArea: boolean;
  readonly conservationAreaName: string | null;
  readonly isWithinListedBuildingCurtilage: boolean;
  readonly listedBuildingGrade: string | null;
  readonly isWithinArticle4Area: boolean;
}

export interface CreateWatchZoneRequest {
  readonly name: string;
  readonly latitude: number;
  readonly longitude: number;
  readonly radiusMetres: number;
  readonly pushEnabled?: boolean;
  readonly emailInstantEnabled?: boolean;
  /**
   * Optional GeoJSON `Polygon`. When present, `latitude`/`longitude`/
   * `radiusMetres` above are ignored — the server derives them from the
   * boundary's centroid/enclosing radius.
   */
  readonly boundary?: WatchZoneBoundary;
  /** Omit the key entirely when empty; never set it to `undefined` explicitly. */
  readonly workTags?: readonly string[];
  /** Omit the key entirely when empty; never set it to `undefined` explicitly. */
  readonly workTagGroups?: readonly string[];
}

export interface UpdateProfileRequest {
  readonly pushEnabled: boolean;
  readonly emailDigestEnabled: boolean;
  readonly digestDay: DayOfWeek;
  readonly savedDecisionPush: boolean;
  readonly savedDecisionEmail: boolean;
}

export interface UpdateWatchZoneRequest {
  readonly name?: string;
  readonly radiusMetres?: number;
  readonly pushEnabled?: boolean;
  readonly emailInstantEnabled?: boolean;
  /**
   * Tri-state, matching the API's `json.RawMessage` PATCH field: the key
   * being absent from the serialised body means "leave the shape untouched"
   * (do not set this to `undefined` explicitly — `JSON.stringify` must see
   * the key genuinely missing, not present with an `undefined` value); an
   * explicit `null` means "convert this zone back to a circle, preserving
   * its current centre/radius"; a `WatchZoneBoundary` value means "set/
   * replace the shape".
   */
  readonly boundary?: WatchZoneBoundary | null;
  /**
   * Absent key leaves the filter unchanged (never set to `undefined`
   * explicitly), `[]` clears it, an array replaces it. Always sent together
   * with `workTagGroups`.
   */
  readonly workTags?: readonly string[];
  readonly workTagGroups?: readonly string[];
}

export interface UpdateZonePreferencesRequest {
  readonly newApplicationPush: boolean;
  readonly newApplicationEmail: boolean;
  readonly decisionPush: boolean;
  readonly decisionEmail: boolean;
}

export interface LegalDocumentSection {
  readonly heading: string;
  readonly body: string;
}

export interface LegalDocument {
  readonly documentType: string;
  readonly title: string;
  readonly lastUpdated: string;
  readonly sections: readonly LegalDocumentSection[];
}

export type WebhookFormat = 'json' | 'slack' | 'discord';

export type WebhookFailureReason =
  | 'gone'
  | 'http_status'
  | 'blocked_address'
  | 'timeout'
  | 'tls'
  | 'connection';

export interface Webhook {
  readonly url: string;
  readonly format: WebhookFormat;
  readonly status: 'active' | 'disabled';
  readonly disabledReason: 'failures' | 'gone' | null;
  /** True while the account is not on Pro, so no alerts are queued. */
  readonly paused: boolean;
  readonly createdAt: string;
  readonly lastSuccessAt: string | null;
  readonly lastFailureAt: string | null;
  readonly lastFailureReason: WebhookFailureReason | null;
  readonly lastFailureStatus: number | null;
}

export interface SaveWebhookRequest {
  readonly url: string;
  readonly format: WebhookFormat;
}

export interface SavedWebhook {
  readonly webhook: Webhook;
  /** Set only when the save created the webhook. The API never returns it again. */
  readonly secret: string | null;
}

export interface WebhookTestResult {
  readonly delivered: boolean;
  readonly status: number | null;
  readonly failureReason: WebhookFailureReason | null;
}

export type WebhookErrorCode =
  | 'webhook_not_found'
  | 'webhook_requires_pro'
  | 'webhook_url_invalid'
  | 'webhook_format_invalid'
  | 'webhook_test_cooldown';

export class WebhookError extends Error {
  readonly code: WebhookErrorCode;

  constructor(code: WebhookErrorCode) {
    super(code);
    this.name = 'WebhookError';
    this.code = code;
  }
}
