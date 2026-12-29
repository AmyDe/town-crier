package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

// statsResponse is the pinned JSON contract for GET /v1/admin/stats. The field
// order and names are load-bearing: the tc CLI mirrors this shape byte-for-field.
type statsResponse struct {
	Users    statsUsers    `json:"users"`
	Paying   statsPaying   `json:"paying"`
	Signups  statsSignups  `json:"signups"`
	Activity statsActivity `json:"activity"`
	Reach    statsReach    `json:"reach"`
	Excluded statsExcluded `json:"excluded"`
}

// statsExcluded counts accounts left out of every other figure. An account
// matching both an excluded domain and the flag counts once, under ByDomain.
type statsExcluded struct {
	Total    int `json:"total"`
	ByDomain int `json:"byDomain"`
	ByFlag   int `json:"byFlag"`
}

type statsUsers struct {
	Total  int         `json:"total"`
	ByTier statsByTier `json:"byTier"`
}

// statsByTier is an explicit struct (not a map) so the three tier keys always
// render, in a fixed order, even when a tier has zero users.
type statsByTier struct {
	Free     int `json:"Free"`
	Personal int `json:"Personal"`
	Pro      int `json:"Pro"`
}

type statsPaying struct {
	EffectivePaid     int                 `json:"effectivePaid"`
	AppStore          int                 `json:"appStore"`
	Comped            int                 `json:"comped"`
	Lapsed            int                 `json:"lapsed"`
	InGrace           int                 `json:"inGrace"`
	AppStoreByTier    statsAppStoreByTier `json:"appStoreByTier"`
	Lifetime          int                 `json:"lifetime"`
	AppStoreProAnnual int                 `json:"appStoreProAnnual"`
	InTrial           int                 `json:"inTrial"`
	Stripe            int                 `json:"stripe"`
	GooglePlay        int                 `json:"googlePlay,omitempty"`
	Plans             statsPlans          `json:"plans"`
	RenewalUnknown    int                 `json:"renewalUnknown"`
}

// statsPlans counts non-trial, non-lifetime payers per priced plan across App
// Store, Stripe and Google Play. It is the input to the CLI's MRR and ARR estimates.
type statsPlans struct {
	PersonalMonthly statsPlan `json:"personalMonthly"`
	ProMonthly      statsPlan `json:"proMonthly"`
	ProAnnual       statsPlan `json:"proAnnual"`
}

// statsPlan is one plan's payer count, of which RenewalOff have auto-renew
// known to be off and RenewalUnknown have no recorded status. Unknown payers
// are inside Count and are treated as renewing by consumers.
type statsPlan struct {
	Count          int `json:"count"`
	RenewalOff     int `json:"renewalOff"`
	RenewalUnknown int `json:"renewalUnknown"`
}

func (p *statsPlan) add(autoRenew *bool) {
	p.Count++
	switch {
	case autoRenew == nil:
		p.RenewalUnknown++
	case !*autoRenew:
		p.RenewalOff++
	}
}

// statsAppStoreByTier is an explicit struct (not a map) so the two paid tier
// keys always render, in a fixed order, even when a tier has zero App
// Store-backed payers. It is a subset of statsByTier: Free is never a paid
// tier, so it has no place here.
type statsAppStoreByTier struct {
	Personal int `json:"Personal"`
	Pro      int `json:"Pro"`
}

type statsSignups struct {
	Last24h    int              `json:"last24h"`
	Last7d     int              `json:"last7d"`
	Last30d    int              `json:"last30d"`
	MostRecent *statsMostRecent `json:"mostRecent"`
}

// statsMostRecent is null when the user base is empty; Email is null when the
// most-recent account has none (e.g. a Sign-in-with-Apple withheld email).
type statsMostRecent struct {
	UserID    string  `json:"userId"`
	Email     *string `json:"email"`
	CreatedAt string  `json:"createdAt"` // RFC3339
}

type statsActivity struct {
	Active24h      int `json:"active24h"`
	Active7d       int `json:"active7d"`
	ZeroWatchZones int `json:"zeroWatchZones"`
	NoEmail        int `json:"noEmail"`
}

type statsReach struct {
	WatchZones          int `json:"watchZones"`
	SavedApplications   int `json:"savedApplications"`
	DeviceRegistrations int `json:"deviceRegistrations"`
	NotificationsSent   int `json:"notificationsSent"`
	NotificationsUnread int `json:"notificationsUnread"`
}

// stats implements GET /v1/admin/stats. The paying block is classified in Go via
// EffectiveTier so the expiry and grace rule stays in the domain. A nil reach
// store contributes zero, never a 500.
func (h *handler) stats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := h.now()

	excludedIDs, err := h.profiles.ExcludedUserIDs(ctx)
	if err != nil {
		failRequest(h.logger, w, r, "stats: excluded users", err)
		return
	}

	us, err := h.profiles.UserStats(ctx, now)
	if err != nil {
		failRequest(h.logger, w, r, "stats: user stats", err)
		return
	}

	candidates, err := h.profiles.PaidCandidates(ctx)
	if err != nil {
		failRequest(h.logger, w, r, "stats: paid candidates", err)
		return
	}

	candidateIDs := make([]string, 0, len(candidates))
	for _, c := range candidates {
		candidateIDs = append(candidateIDs, c.UserID)
	}
	storeGrants, err := h.profiles.StripeGrants(ctx, candidateIDs)
	if err != nil {
		failRequest(h.logger, w, r, "stats: store grants", err)
		return
	}

	savedTotal, err := countTotal(ctx, h.savedCounts, excludedIDs)
	if err != nil {
		failRequest(h.logger, w, r, "stats: saved total", err)
		return
	}
	deviceTotal, err := countTotal(ctx, h.deviceCounts, excludedIDs)
	if err != nil {
		failRequest(h.logger, w, r, "stats: device total", err)
		return
	}
	notifTotals, err := h.notifTotals(ctx, excludedIDs)
	if err != nil {
		failRequest(h.logger, w, r, "stats: notification totals", err)
		return
	}

	resp := statsResponse{
		Users: statsUsers{
			Total: us.Total,
			ByTier: statsByTier{
				Free:     us.ByTier["Free"],
				Personal: us.ByTier["Personal"],
				Pro:      us.ByTier["Pro"],
			},
		},
		Paying: classifyPaying(candidates, storeGrants, now),
		Signups: statsSignups{
			Last24h:    us.Signups24h,
			Last7d:     us.Signups7d,
			Last30d:    us.Signups30d,
			MostRecent: mostRecent(us.MostRecent),
		},
		Activity: statsActivity{
			Active24h:      us.Active24h,
			Active7d:       us.Active7d,
			ZeroWatchZones: us.ZeroWatchZones,
			NoEmail:        us.NoEmail,
		},
		Reach: statsReach{
			WatchZones:          us.TotalWatchZones,
			SavedApplications:   savedTotal,
			DeviceRegistrations: deviceTotal,
			NotificationsSent:   notifTotals.Sent,
			NotificationsUnread: notifTotals.Unread,
		},
		Excluded: statsExcluded{
			Total:    us.ExcludedByDomain + us.ExcludedByFlag,
			ByDomain: us.ExcludedByDomain,
			ByFlag:   us.ExcludedByFlag,
		},
	}
	h.writeJSON(r, w, resp)
}

// classifyPaying buckets the paid-tier candidates by EffectiveTier(now), not
// the raw stored tier. Every effective-paid profile counts in effectivePaid and
// then in exactly one of lifetime, inTrial, appStore, stripe, googlePlay or
// comped, tested in that order so no user is counted twice across sources:
//   - lifetime: holds an Apple lifetime purchase or a live Stripe or Google
//     Play lifetime grant.
//   - inTrial: Apple-, Stripe- or Google Play-backed and in a free-trial window.
//   - appStore: has an Apple original transaction id; appStoreByTier sums to it
//     and appStoreProAnnual counts the annual Pro payers within it.
//   - stripe and googlePlay: has a live non-lifetime grant from that store and
//     is not App Store-backed.
//   - comped: none of these (offer or admin grant).
//
// Non-trial appStore, stripe and googlePlay payers are also tallied per plan in plans, for
// the MRR and ARR estimates. lapsed counts stored-paid profiles whose effective
// tier is Free. inGrace counts effective-paid profiles held alive only by a
// live grace period and overlaps the buckets above.
func classifyPaying(candidates []*profiles.UserProfile, grants map[string][]entitlements.Grant, now time.Time) statsPaying {
	var p statsPaying
	for _, c := range candidates {
		effective := c.EffectiveTier(now)
		switch {
		case effective.IsPaid():
			p.EffectivePaid++
			sg := liveStoreGrant(grants[c.UserID], now)
			apple := appleBacked(c)
			switch {
			case c.LifetimeOriginalTransactionID != nil && c.LifetimeTier.IsPaid(),
				sg != nil && sg.IsLifetime():
				p.Lifetime++
			case apple && c.SubscriptionInTrial,
				!apple && sg != nil && sg.InTrial:
				p.InTrial++
			case apple:
				p.AppStore++
				annual := c.SubscriptionProductID != nil && *c.SubscriptionProductID == subscriptions.ProductProAnnual
				switch effective {
				case profiles.TierPersonal:
					p.AppStoreByTier.Personal++
					p.Plans.PersonalMonthly.add(c.SubscriptionAutoRenew)
				case profiles.TierPro:
					p.AppStoreByTier.Pro++
					if annual {
						p.Plans.ProAnnual.add(c.SubscriptionAutoRenew)
					} else {
						p.Plans.ProMonthly.add(c.SubscriptionAutoRenew)
					}
				}
				if annual {
					p.AppStoreProAnnual++
				}
			case sg != nil:
				if sg.Source == entitlements.SourceGoogle {
					p.GooglePlay++
				} else {
					p.Stripe++
				}
				renew := sg.AutoRenew
				switch {
				case sg.Tier == entitlements.TierPersonal && sg.BillingInterval == entitlements.IntervalMonth:
					p.Plans.PersonalMonthly.add(&renew)
				case sg.Tier == entitlements.TierPro && sg.BillingInterval == entitlements.IntervalMonth:
					p.Plans.ProMonthly.add(&renew)
				case sg.Tier == entitlements.TierPro && sg.BillingInterval == entitlements.IntervalYear:
					p.Plans.ProAnnual.add(&renew)
				}
			default:
				p.Comped++
			}
			if inGrace(c, now) {
				p.InGrace++
			}
		case c.Tier.IsPaid():
			p.Lapsed++
		}
	}
	p.RenewalUnknown = p.Plans.PersonalMonthly.RenewalUnknown + p.Plans.ProMonthly.RenewalUnknown + p.Plans.ProAnnual.RenewalUnknown
	return p
}

// appleBacked reports whether the App Store pays for the profile. The users row
// keeps its Apple transaction id after a move to the web, where the cached
// product id is then a Stripe plan key.
func appleBacked(c *profiles.UserProfile) bool {
	return c.OriginalTransactionID != nil &&
		(c.SubscriptionProductID == nil || subscriptions.IsAppStoreProduct(*c.SubscriptionProductID))
}

// liveStoreGrant returns the highest-tier Stripe or Google Play grant giving access at now,
// preferring lifetime on a tie, or nil when there is none.
func liveStoreGrant(grants []entitlements.Grant, now time.Time) *entitlements.Grant {
	var best *entitlements.Grant
	for i := range grants {
		g := &grants[i]
		if !g.GivesAccessAt(now) {
			continue
		}
		if best == nil || (g.Tier == entitlements.TierPro && best.Tier != entitlements.TierPro) ||
			(g.Tier == best.Tier && g.IsLifetime() && !best.IsLifetime()) {
			best = g
		}
	}
	return best
}

// inGrace reports whether the profile is kept effective-paid solely by a live
// grace period: its subscription expiry has passed but its grace-period end is
// still ahead of now.
func inGrace(c *profiles.UserProfile, now time.Time) bool {
	return c.SubscriptionExpiry != nil && !c.SubscriptionExpiry.After(now) &&
		c.GracePeriodExpiry != nil && c.GracePeriodExpiry.After(now)
}

func mostRecent(r *profiles.RecentSignup) *statsMostRecent {
	if r == nil {
		return nil
	}
	return &statsMostRecent{
		UserID:    r.UserID,
		Email:     r.Email,
		CreatedAt: r.CreatedAt.Format(time.RFC3339),
	}
}

func countTotal(ctx context.Context, r countReader, excluded []string) (int, error) {
	if r == nil {
		return 0, nil
	}
	return r.Count(ctx, excluded)
}

func (h *handler) notifTotals(ctx context.Context, excluded []string) (notifications.NotificationTotals, error) {
	if h.notifCounts == nil {
		return notifications.NotificationTotals{}, nil
	}
	return h.notifCounts.Totals(ctx, excluded)
}
