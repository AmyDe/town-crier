package seopage

import (
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

func TestApplicationDateLine(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	decided := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	state := func(s string) *string { return &s }
	for _, tc := range []struct {
		name string
		app  applications.PlanningApplication
		want string
	}{
		{"decided date wins", applications.PlanningApplication{StartDate: &started, DecidedDate: &decided, AppState: state("Permitted")}, "Decided 1 Jun 2026"},
		{"undecided", applications.PlanningApplication{StartDate: &started, AppState: state("Undecided")}, "Started 4 May 2026 · Awaiting decision"},
		{"no state", applications.PlanningApplication{StartDate: &started}, "Started 4 May 2026 · Awaiting decision"},
		{"empty state", applications.PlanningApplication{StartDate: &started, AppState: state("")}, "Started 4 May 2026 · Awaiting decision"},
		{"granted without decided date", applications.PlanningApplication{StartDate: &started, AppState: state("Permitted")}, "Started 4 May 2026"},
		{"refused without decided date", applications.PlanningApplication{StartDate: &started, AppState: state("Rejected")}, "Started 4 May 2026"},
		{"withdrawn without decided date", applications.PlanningApplication{StartDate: &started, AppState: state("Withdrawn")}, "Started 4 May 2026"},
		{"no dates", applications.PlanningApplication{AppState: state("Permitted")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := applicationDateLine(&tc.app); got != tc.want {
				t.Errorf("date line = %q, want %q", got, tc.want)
			}
		})
	}
}
