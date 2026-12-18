package digest

import "github.com/AmyDe/town-crier/api-go/internal/notifications"

// dedupApplicationKey identifies duplicate notification records for the same
// application within one digest email. Identity is (ApplicationUID,
// AuthorityID) — the same PlanIt uid under two different authorities is a
// coincidence, not a duplicate.
type dedupApplicationKey struct {
	applicationUID string
	authorityID    int
}

// dedupByApplication collapses notifications that share an (ApplicationUID,
// AuthorityID) to the record preferNotification picks, so each application
// renders once in the email even though the in-app feed keeps both its
// NewApplication and DecisionUpdate records. The winner is kept whole (fields
// are never merged) and first-appearance order is preserved for groupByZone.
func dedupByApplication(notifs []notifications.DigestNotification) []notifications.DigestNotification {
	order := make([]dedupApplicationKey, 0, len(notifs))
	winners := make(map[dedupApplicationKey]notifications.DigestNotification, len(notifs))

	for _, n := range notifs {
		key := dedupApplicationKey{applicationUID: n.ApplicationUID, authorityID: n.AuthorityID}
		incumbent, seen := winners[key]
		if !seen {
			order = append(order, key)
			winners[key] = n
			continue
		}
		if preferNotification(n, incumbent) {
			winners[key] = n
		}
	}

	deduped := make([]notifications.DigestNotification, 0, len(order))
	for _, key := range order {
		deduped = append(deduped, winners[key])
	}
	return deduped
}

// preferNotification reports whether candidate should replace incumbent as
// the winning record for a duplicate (ApplicationUID, AuthorityID) pair.
func preferNotification(candidate, incumbent notifications.DigestNotification) bool {
	if candidateScore, incumbentScore := eventTypeScore(candidate.EventType), eventTypeScore(incumbent.EventType); candidateScore != incumbentScore {
		return candidateScore > incumbentScore
	}
	if candidateZoned, incumbentZoned := candidate.WatchZoneID != nil, incumbent.WatchZoneID != nil; candidateZoned != incumbentZoned {
		return candidateZoned
	}
	return candidate.CreatedAt.After(incumbent.CreatedAt)
}

// eventTypeScore ranks DecisionUpdate above NewApplication because it carries
// the decision stamp.
func eventTypeScore(t notifications.EventType) int {
	if t == notifications.EventDecisionUpdate {
		return 1
	}
	return 0
}
