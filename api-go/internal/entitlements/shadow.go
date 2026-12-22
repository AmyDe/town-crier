package entitlements

import (
	"context"
	"log/slog"
	"time"
)

const shadowTimeout = 5 * time.Second

type ledger interface {
	Apply(ctx context.Context, userID string, changes ...Change) (Result, error)
	ApplyFunc(ctx context.Context, userID string, build Builder) (Result, error)
	Record(ctx context.Context, e Event) (Outcome, error)
}

// Shadow writes the ledger beside the authoritative users-row writers. No
// failure reaches the caller: it is logged, and each write is detached from the
// caller's cancellation and bounded to five seconds. A nil *Shadow does
// nothing, which is how the ledger is switched off.
type Shadow struct {
	ledger ledger
	logger *slog.Logger
}

// NewShadow returns a Shadow over a Service.
func NewShadow(l ledger, logger *slog.Logger) *Shadow {
	return &Shadow{ledger: l, logger: logger}
}

// Apply is Service.Apply.
func (s *Shadow) Apply(ctx context.Context, userID string, changes ...Change) {
	if s == nil || len(changes) == 0 {
		return
	}
	about := changes[0].Event
	s.run(ctx, about.Source, about.EventType, func(ctx context.Context) error {
		_, err := s.ledger.Apply(ctx, userID, changes...)
		return err
	})
}

// ApplyFunc is Service.ApplyFunc. source and eventType label a failure log.
func (s *Shadow) ApplyFunc(ctx context.Context, userID string, source EventSource, eventType string, build Builder) {
	if s == nil {
		return
	}
	s.run(ctx, source, eventType, func(ctx context.Context) error {
		_, err := s.ledger.ApplyFunc(ctx, userID, build)
		return err
	})
}

// Record is Service.Record.
func (s *Shadow) Record(ctx context.Context, e Event) {
	if s == nil {
		return
	}
	s.run(ctx, e.Source, e.EventType, func(ctx context.Context) error {
		_, err := s.ledger.Record(ctx, e)
		return err
	})
}

func (s *Shadow) run(ctx context.Context, source EventSource, eventType string, write func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shadowTimeout)
	defer cancel()
	if err := write(ctx); err != nil {
		s.logger.ErrorContext(ctx, "subscription ledger shadow write failed",
			"eventType", eventType, "source", source, "error", err)
	}
}
