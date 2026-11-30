package email

// Message is the email a caller asks the client to deliver. The HTML body and
// subject are pre-built by the caller.
type Message struct {
	// Sender is the verified sender address (e.g. hello@towncrierapp.uk).
	Sender string
	// Recipient is the single destination address.
	Recipient string
	// Subject is the email subject line.
	Subject string
	// HTMLBody is the rendered HTML email body.
	HTMLBody string
	// RepeatabilityKey identifies the logical send. When set, providers that support
	// idempotent sends use it to de-duplicate a repeat of the same send.
	RepeatabilityKey string
}
