package sesemail

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/AmyDe/town-crier/api-go/internal/email"
)

type fakeSES struct {
	inputs []*sesv2.SendEmailInput
	err    error
}

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.inputs = append(f.inputs, in)
	if f.err != nil {
		return nil, f.err
	}
	return &sesv2.SendEmailOutput{}, nil
}

func testMessage() email.Message {
	return email.Message{
		Sender:    "hello@towncrierapp.uk",
		Recipient: "user@example.com",
		Subject:   "Planning update",
		HTMLBody:  "<p>hi</p>",
	}
}

func TestClient_SendBuildsSimpleEmailInput(t *testing.T) {
	t.Parallel()

	api := &fakeSES{}
	c := newClient(api, "town-crier-transactional")

	if err := c.Send(context.Background(), testMessage()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(api.inputs) != 1 {
		t.Fatalf("SendEmail calls = %d, want 1", len(api.inputs))
	}
	in := api.inputs[0]
	if got := deref(in.FromEmailAddress); got != "hello@towncrierapp.uk" {
		t.Errorf("FromEmailAddress = %q", got)
	}
	if in.Destination == nil || len(in.Destination.ToAddresses) != 1 || in.Destination.ToAddresses[0] != "user@example.com" {
		t.Errorf("Destination = %+v, want single to user@example.com", in.Destination)
	}
	if got := deref(in.ConfigurationSetName); got != "town-crier-transactional" {
		t.Errorf("ConfigurationSetName = %q", got)
	}
	simple := in.Content.Simple
	if simple == nil {
		t.Fatal("Content.Simple is nil")
	}
	if got := deref(simple.Subject.Data); got != "Planning update" {
		t.Errorf("Subject = %q", got)
	}
	if got := deref(simple.Body.Html.Data); got != "<p>hi</p>" {
		t.Errorf("Html body = %q", got)
	}
	if simple.Body.Text != nil {
		t.Errorf("Text body = %+v, want nil", simple.Body.Text)
	}
}

func TestClient_SendOmitsEmptyConfigurationSet(t *testing.T) {
	t.Parallel()

	api := &fakeSES{}
	if err := newClient(api, "").Send(context.Background(), testMessage()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if api.inputs[0].ConfigurationSetName != nil {
		t.Errorf("ConfigurationSetName = %q, want nil", deref(api.inputs[0].ConfigurationSetName))
	}
}

func TestClient_SendWrapsFailure(t *testing.T) {
	t.Parallel()

	cause := errors.New("MessageRejected")
	err := newClient(&fakeSES{err: cause}, "").Send(context.Background(), testMessage())
	if !errors.Is(err, ErrSendFailed) {
		t.Errorf("err = %v, want ErrSendFailed", err)
	}
	if !errors.Is(err, cause) {
		t.Errorf("err = %v, want it to wrap the cause", err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
