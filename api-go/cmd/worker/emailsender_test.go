package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/email"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/sesemail"
)

type markerSender struct{ name string }

func (markerSender) Send(context.Context, email.Message) error { return nil }

func testEmailBuilders(sesOpts *sesemail.Options) emailBuilders {
	return emailBuilders{
		acs: func(platform.Config, *slog.Logger) email.EmailSender { return markerSender{"acs"} },
		ses: func(opts sesemail.Options) (email.EmailSender, error) {
			if sesOpts != nil {
				*sesOpts = opts
			}
			return markerSender{"ses"}, nil
		},
	}
}

func TestBuildEmailSender_ProviderSelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		cfg        platform.Config
		want       string
		wantLogged string
	}{
		{name: "empty provider defaults to acs", cfg: platform.Config{}, want: "acs"},
		{name: "acs", cfg: platform.Config{EmailProvider: "acs"}, want: "acs"},
		{
			name: "ses with role arn",
			cfg:  platform.Config{EmailProvider: "ses", SESSenderRoleARN: "arn:aws:iam::1:role/r", SESRegion: "eu-west-2"},
			want: "ses",
		},
		{
			name:       "ses without role arn falls back to noop",
			cfg:        platform.Config{EmailProvider: "ses"},
			want:       "noop",
			wantLogged: "level=ERROR",
		},
		{
			name:       "unknown provider falls back to acs",
			cfg:        platform.Config{EmailProvider: "sendgrid"},
			want:       "acs",
			wantLogged: "level=ERROR",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&buf, nil))

			got := buildEmailSenderWith(tt.cfg, logger, testEmailBuilders(nil))

			switch tt.want {
			case "noop":
				if _, ok := got.(*email.NoOpSender); !ok {
					t.Errorf("sender = %T, want *email.NoOpSender", got)
				}
			default:
				if m, ok := got.(markerSender); !ok || m.name != tt.want {
					t.Errorf("sender = %#v, want %s", got, tt.want)
				}
			}
			if tt.wantLogged != "" && !strings.Contains(buf.String(), tt.wantLogged) {
				t.Errorf("log = %q, want it to contain %q", buf.String(), tt.wantLogged)
			}
		})
	}
}

func TestBuildEmailSender_PassesSESOptions(t *testing.T) {
	t.Parallel()

	var got sesemail.Options
	cfg := platform.Config{
		EmailProvider:       "ses",
		SESSenderRoleARN:    "arn:aws:iam::1:role/r",
		SESConfigurationSet: "cs",
		SESRegion:           "eu-west-2",
		AzureClientID:       "client-id",
	}
	buildEmailSenderWith(cfg, slog.New(slog.DiscardHandler), testEmailBuilders(&got))

	want := sesemail.Options{Region: "eu-west-2", RoleARN: "arn:aws:iam::1:role/r", ConfigurationSet: "cs", ManagedIdentityClientID: "client-id"}
	if got != want {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}
