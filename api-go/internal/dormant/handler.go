// Package dormant implements the dormant-account cleanup worker mode
// (WORKER_MODE=dormant-cleanup): once a day it finds accounts inactive for the
// retention window and runs the shared internal/erasure cascade for each one
// that has no plan and has had none for planMarginDays.
package dormant

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// retentionMonths is the inactivity window after which an account is erased; it
// is a constant, not configuration, so the retention promise is uniform.
const retentionMonths = 12

// planMarginDays is how long an account is kept after its plan ends, so a late
// renewal or a fixed card does not cost the customer the account.
const planMarginDays = 30

// Finder returns the dormant-account set: every profile last active strictly
// before the cutoff with no plan that ended after planEndedAfter.
type Finder interface {
	Dormant(ctx context.Context, cutoff, planEndedAfter time.Time) ([]*profiles.UserProfile, error)
}

// Handler runs one dormant-cleanup cycle.
type Handler struct {
	finder   Finder
	deleters erasure.Deleters
	logger   *slog.Logger
	now      func() time.Time
}

// New builds a dormant-cleanup handler.
func New(finder Finder, deleters erasure.Deleters, logger *slog.Logger, now func() time.Time) *Handler {
	return &Handler{finder: finder, deleters: deleters, logger: logger, now: now}
}

// Run executes one cleanup cycle and returns the number of accounts fully erased.
// An account whose plan is still live, lifetime included, is kept however long it
// has been inactive, and so is one whose plan ended in the last planMarginDays.
// A scan failure is an error. A failed erasure step leaves the profile intact for
// the next daily run, is logged and is not counted; a profile already deleted
// concurrently still counts.
func (h *Handler) Run(ctx context.Context) (int, error) {
	now := h.now()
	cutoff := now.AddDate(0, -retentionMonths, 0)
	dormant, err := h.finder.Dormant(ctx, cutoff, now.AddDate(0, 0, -planMarginDays))
	if err != nil {
		return 0, fmt.Errorf("find dormant accounts: %w", err)
	}

	deleted, kept := 0, 0
	for _, p := range dormant {
		if p.EffectiveTier(now).IsPaid() {
			kept++
			continue
		}
		if err := erasure.Cascade(ctx, p.UserID, h.deleters); err != nil {
			h.logger.ErrorContext(ctx, "dormant account erasure failed; will retry next cycle", "user", p.UserID, "error", err)
			continue
		}
		deleted++
	}
	h.logger.InfoContext(ctx, "dormant cleanup cycle complete", "scanned", len(dormant), "keptWithPlan", kept, "deleted", deleted)
	return deleted, nil
}
