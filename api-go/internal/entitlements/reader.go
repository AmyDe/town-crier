package entitlements

import (
	"context"
	"time"
)

// ActiveSubscription reports the source, auto-renew flag and paid period end of
// the user's winning grant. source is empty when no grant gives access.
// periodEnd excludes any access leeway, falls back to the grace end when the
// grant records no period end, and is nil for lifetime and open-ended grants.
func (s *Service) ActiveSubscription(ctx context.Context, userID string) (source string, autoRenew bool, periodEnd *time.Time, err error) {
	grants, err := s.store.ListByUser(ctx, s.db, userID)
	if err != nil {
		return "", false, nil, err
	}
	g := winner(grants, s.now())
	if g == nil {
		return "", false, nil, nil
	}
	if g.IsLifetime() {
		return string(g.Source), false, nil, nil
	}
	periodEnd = g.PeriodEnd
	if periodEnd == nil {
		periodEnd = g.GraceUntil
	}
	return string(g.Source), g.AutoRenew, periodEnd, nil
}
