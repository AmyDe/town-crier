package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

type grantRequest struct {
	Email string `json:"email"`
	Tier  string `json:"tier"`
}

type grantResult struct {
	UserID string  `json:"userId"`
	Email  *string `json:"email"`
	Tier   string  `json:"tier"`
}

// grantSubscription implements PUT /v1/admin/subscriptions: set a user's tier by
// email. Granting Free expires the subscription; any paid tier activates it to
// the far-future expiry. A missing profile is a bodyless 404.
func (h *handler) grantSubscription(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req grantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	tier, err := profiles.ParseSubscriptionTier(req.Tier)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if h.ledger != nil {
		h.grantThroughLedger(w, r, req.Email, tier)
		return
	}

	var (
		profile *profiles.UserProfile
		before  subscriptionevents.Snapshot
	)
	err = profiles.RetryOnConflict(r.Context(), profiles.DefaultSaveAttempts, func(ctx context.Context) error {
		current, err := h.profiles.GetByEmail(ctx, req.Email)
		if err != nil {
			return err
		}
		before = subscriptionevents.SnapshotOf(current)
		if tier == profiles.TierFree {
			current.ExpireSubscription()
		} else {
			current.ActivateSubscription(tier, profiles.AdminGrantExpiry)
		}
		profile = current
		return h.profiles.Save(ctx, current)
	})
	if err != nil {
		if errors.Is(err, profiles.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		failRequest(h.logger, w, r, "save profile", err)
		return
	}
	h.recordGrant(r.Context(), profile.UserID, tier)
	h.finishGrant(w, r, profile, before)
}

// grantThroughLedger is grantSubscription for primary ledger mode. The result
// carries the tier the user ends up with, which a paid source that is not ours
// can keep above the one asked for.
func (h *handler) grantThroughLedger(w http.ResponseWriter, r *http.Request, email string, tier profiles.SubscriptionTier) {
	current, err := h.profiles.GetByEmail(r.Context(), email)
	var res entitlements.WriteResult
	if err == nil {
		res, err = h.ledger.Write(r.Context(), current.UserID, h.adminChanges(tier))
	}
	if errors.Is(err, profiles.ErrNotFound) || errors.Is(err, entitlements.ErrUserNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		failRequest(h.logger, w, r, "write subscription ledger", err)
		return
	}
	before, written := *current, *current
	before.ApplyLedger(res.Before)
	written.ApplyLedger(res.After)
	h.finishGrant(w, r, &written, subscriptionevents.SnapshotOf(&before))
}

func (h *handler) finishGrant(w http.ResponseWriter, r *http.Request, profile *profiles.UserProfile, before subscriptionevents.Snapshot) {
	if h.notifier != nil {
		h.notifier.Changed(r.Context(), before, subscriptionevents.SnapshotOf(profile), subscriptionevents.SourceAdmin)
	}
	// Postgres is the authority. A failed sync is a 500 so the admin re-sends
	// the same grant, which is idempotent.
	if err := h.auth0.UpdateSubscriptionTier(r.Context(), profile.UserID, profile.Tier.String()); err != nil {
		failRequest(h.logger, w, r, "sync auth0 tier", err)
		return
	}

	h.writeJSON(r, w, grantResult{UserID: profile.UserID, Email: profile.Email, Tier: profile.Tier.String()})
}
