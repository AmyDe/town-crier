package acsemail

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// tracerName labels the "Email send" wrapper span this package emits.
const tracerName = "github.com/AmyDe/town-crier/api-go/internal/acsemail"

// InstrumentedSender wraps an EmailSender in exactly one "Email send" span per
// call, tagged email.kind, so each email is one dependency however many
// transport-level "ACS email send" spans (a POST plus status polls) it emits.
// It never alters the wrapped spans.
type InstrumentedSender struct {
	next EmailSender
}

// NewInstrumentedSender wraps next.
func NewInstrumentedSender(next EmailSender) *InstrumentedSender {
	return &InstrumentedSender{next: next}
}

// Send starts the "Email send" wrapper span tagged with kind, delegates to
// the wrapped sender, and — on failure — records the error and Error status
// on the span before returning it, so the dependency's success flag reflects
// the outcome.
func (s *InstrumentedSender) Send(ctx context.Context, kind string, msg Message) error {
	tracer := otel.Tracer(tracerName)
	ctx, span := tracer.Start(ctx, "Email send")
	defer span.End()
	span.SetAttributes(attribute.String("email.kind", kind))

	if err := s.next.Send(ctx, msg); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}
