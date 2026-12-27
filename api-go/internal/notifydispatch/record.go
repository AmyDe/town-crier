package notifydispatch

import (
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
)

// Flag names for the stored sources string (comma-joined when both apply),
// preserved verbatim because the digest worker's HasSavedSource and the web API read them.
const (
	sourceZone  = "Zone"
	sourceSaved = "Saved"
)

type recordInput struct {
	id          string
	userID      string
	app         applications.PlanningApplication
	watchZoneID *string
	eventType   notifications.EventType
	sources     string
	now         time.Time
}

func newRecord(in recordInput) notifications.DigestNotification {
	n := notifications.DigestNotification{
		ID:                     in.id,
		UserID:                 in.userID,
		ApplicationUID:         in.app.UID,
		ApplicationName:        in.app.Name,
		WatchZoneID:            in.watchZoneID,
		ApplicationAddress:     in.app.Address,
		ApplicationDescription: in.app.Description,
		ApplicationType:        in.app.AppType,
		AuthorityID:            in.app.AreaID,
		EventType:              in.eventType,
		Sources:                in.sources,
		CreatedAt:              in.now,
	}
	if in.eventType == notifications.EventDecisionUpdate {
		n.Decision = in.app.AppState
	}
	return n
}
