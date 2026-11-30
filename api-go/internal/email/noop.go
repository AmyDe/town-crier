package email

import "context"

// NoOpSender is wired when no email provider is configured, so a local
// dev or email-less job boots cleanly without provider credentials. It drops every
// email.
type NoOpSender struct{}

// NewNoOpSender returns a sender that does nothing.
func NewNoOpSender() *NoOpSender { return &NoOpSender{} }

// Send discards the message.
func (NoOpSender) Send(context.Context, Message) error { return nil }
