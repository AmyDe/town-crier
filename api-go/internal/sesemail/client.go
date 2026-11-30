// Package sesemail sends email through Amazon SES, authenticating to AWS by
// exchanging an Azure managed identity token for short-lived credentials.
package sesemail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/AmyDe/town-crier/api-go/internal/email"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

const requestTimeout = 30 * time.Second

// ErrSendFailed wraps every Client.Send error where SES did not accept the
// message.
var ErrSendFailed = errors.New("sesemail: send failed")

// Options configures NewClient.
type Options struct {
	// Region is the SES and STS region (e.g. eu-west-2).
	Region string
	// RoleARN is the AWS role assumed via web identity.
	RoleARN string
	// ConfigurationSet is applied to every send; empty omits it.
	ConfigurationSet string
	// ManagedIdentityClientID selects the user-assigned managed identity.
	ManagedIdentityClientID string
}

type sesAPI interface {
	SendEmail(ctx context.Context, in *sesv2.SendEmailInput, opts ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// Client implements email.EmailSender over SES SendEmail.
type Client struct {
	api       sesAPI
	configSet string
}

// NewClient builds a Client whose AWS credentials come from exchanging the
// worker's managed identity token for role credentials, cached until expiry.
func NewClient(opts Options) (*Client, error) {
	cred, err := azidentity.NewManagedIdentityCredential(&azidentity.ManagedIdentityCredentialOptions{
		ID: azidentity.ClientID(opts.ManagedIdentityClientID),
	})
	if err != nil {
		return nil, fmt.Errorf("sesemail: managed identity credential: %w", err)
	}

	httpClient := platform.WrapHTTPClient(
		&http.Client{Timeout: requestTimeout},
		func(string, *http.Request) string { return "SES email send" },
	)
	stsClient := sts.New(sts.Options{Region: opts.Region, HTTPClient: httpClient})
	provider := stscreds.NewWebIdentityRoleProvider(stsClient, opts.RoleARN, &tokenRetriever{cred: cred})

	api := sesv2.New(sendOptions(opts.Region, aws.NewCredentialsCache(provider), httpClient))
	return newClient(api, opts.ConfigurationSet), nil
}

// sendOptions retries only throttling: SendEmail is not idempotent, so repeating
// an attempt SES may have accepted can deliver the email twice.
func sendOptions(region string, creds aws.CredentialsProvider, httpClient *http.Client) sesv2.Options {
	return sesv2.Options{
		Region:      region,
		Credentials: creds,
		HTTPClient:  httpClient,
		Retryer: retry.NewStandard(func(o *retry.StandardOptions) {
			o.Retryables = []retry.IsErrorRetryable{
				retry.RetryableErrorCode{Codes: retry.DefaultThrottleErrorCodes},
			}
		}),
	}
}

func newClient(api sesAPI, configSet string) *Client {
	return &Client{api: api, configSet: configSet}
}

// Send delivers msg synchronously. A definite failure wraps ErrSendFailed, and
// throttling that outlasts the SDK retries also wraps email.ErrRateLimited. When
// SES may have accepted the message (a 5xx, an unreadable response, or a timeout
// or dropped connection after the request was written), the error wraps
// email.ErrAcceptedStatusUnknown instead and the caller must not resend.
// The error never carries SES error text. msg.RepeatabilityKey is ignored: SES
// SendEmail has no idempotency token.
func (c *Client) Send(ctx context.Context, msg email.Message) error {
	in := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(msg.Sender),
		Destination:      &types.Destination{ToAddresses: []string{msg.Recipient}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: aws.String(msg.Subject), Charset: aws.String("UTF-8")},
			Body:    &types.Body{Html: &types.Content{Data: aws.String(msg.HTMLBody), Charset: aws.String("UTF-8")}},
		}},
	}
	if c.configSet != "" {
		in.ConfigurationSetName = aws.String(c.configSet)
	}
	tracker := &outcomeTracker{}
	_, err := c.api.SendEmail(ctx, in, func(o *sesv2.Options) {
		tracker.next = o.HTTPClient
		o.HTTPClient = tracker
	})
	if err != nil {
		if tracker.unconfirmed.Load() {
			return fmt.Errorf("sesemail: %w: %w", email.ErrAcceptedStatusUnknown, sanitise(err))
		}
		var throttled *types.TooManyRequestsException
		if errors.As(err, &throttled) {
			return fmt.Errorf("%w: %w: %w", ErrSendFailed, email.ErrRateLimited, sanitise(err))
		}
		return fmt.Errorf("%w: %w", ErrSendFailed, sanitise(err))
	}
	return nil
}

var _ email.EmailSender = (*Client)(nil)
