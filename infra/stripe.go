package main

import (
	"fmt"
	"strings"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

const (
	stripeReconcileMode    = "stripe-reconcile"
	appStoreReconcileMode  = "appstore-reconcile"
	stripeSecretKeyRef     = "stripe-secret-key"
	stripeWebhookSecretRef = "stripe-webhook-secret"
)

// stripeSettings is a stack's web billing config. Every value is optional while
// enabled is false, and an unset value produces no secret and no env var.
type stripeSettings struct {
	enabled              bool
	secretKey            *pulumi.StringOutput
	webhookSecret        *pulumi.StringOutput
	pricePersonalMonthly string
	priceProMonthly      string
	priceProAnnual       string
	priceProLifetime     string
	webBaseURL           string
}

func loadStripeSettings(conf *config.Config, frontendDomain string) (stripeSettings, error) {
	enabled := conf.GetBool("stripeEnabled")
	if err := checkStripeConfig(enabled, conf.Get); err != nil {
		return stripeSettings{}, err
	}
	optionalSecret := func(key string) *pulumi.StringOutput {
		if conf.Get(key) == "" {
			return nil
		}
		v := conf.RequireSecret(key)
		return &v
	}
	return stripeSettings{
		enabled:              enabled,
		secretKey:            optionalSecret("stripeSecretKey"),
		webhookSecret:        optionalSecret("stripeWebhookSecret"),
		pricePersonalMonthly: conf.Get("stripePricePersonalMonthly"),
		priceProMonthly:      conf.Get("stripePriceProMonthly"),
		priceProAnnual:       conf.Get("stripePriceProAnnual"),
		priceProLifetime:     conf.Get("stripePriceProLifetime"),
		webBaseURL:           "https://" + frontendDomain,
	}, nil
}

// checkStripeConfig stops a deploy that would roll out containers which refuse
// to start for lack of a billing value.
func checkStripeConfig(enabled bool, get func(string) string) error {
	if !enabled {
		return nil
	}
	var missing []string
	for _, key := range []string{
		"stripeSecretKey",
		"stripeWebhookSecret",
		"stripePricePersonalMonthly",
		"stripePriceProMonthly",
		"stripePriceProAnnual",
		"stripePriceProLifetime",
	} {
		if get(key) == "" {
			missing = append(missing, "town-crier:"+key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("stripeEnabled is true but these config keys are unset: %s", strings.Join(missing, ", "))
	}
	return nil
}

func (s stripeSettings) secretKeySecrets() app.SecretArray {
	if s.secretKey == nil {
		return nil
	}
	return app.SecretArray{&app.SecretArgs{Name: pulumi.String(stripeSecretKeyRef), Value: *s.secretKey}}
}

func (s stripeSettings) secretKeyEnv() app.EnvironmentVarArray {
	if s.secretKey == nil {
		return nil
	}
	return app.EnvironmentVarArray{
		app.EnvironmentVarArgs{Name: pulumi.String("STRIPE_SECRET_KEY"), SecretRef: pulumi.String(stripeSecretKeyRef), Value: pulumi.String("")},
	}
}

func (s stripeSettings) secrets() app.SecretArray {
	secrets := s.secretKeySecrets()
	if s.webhookSecret != nil {
		secrets = append(secrets, &app.SecretArgs{Name: pulumi.String(stripeWebhookSecretRef), Value: *s.webhookSecret})
	}
	return secrets
}

// envVars is the whole billing set: a process with billing on exits at startup
// if any one of them is missing.
func (s stripeSettings) envVars() app.EnvironmentVarArray {
	vars := s.secretKeyEnv()
	if s.webhookSecret != nil {
		vars = append(vars, app.EnvironmentVarArgs{Name: pulumi.String("STRIPE_WEBHOOK_SECRET"), SecretRef: pulumi.String(stripeWebhookSecretRef), Value: pulumi.String("")})
	}
	plain := func(name, value string) {
		if value != "" {
			vars = append(vars, app.EnvironmentVarArgs{Name: pulumi.String(name), Value: pulumi.String(value)})
		}
	}
	plain("STRIPE_PRICE_PERSONAL_MONTHLY", s.pricePersonalMonthly)
	plain("STRIPE_PRICE_PRO_MONTHLY", s.priceProMonthly)
	plain("STRIPE_PRICE_PRO_ANNUAL", s.priceProAnnual)
	plain("STRIPE_PRICE_PRO_LIFETIME", s.priceProLifetime)
	if s.enabled {
		plain("STRIPE_ENABLED", "true")
		plain("WEB_BASE_URL", s.webBaseURL)
	}
	return vars
}

// usesBilling reports whether a worker job moves Stripe money. App Store
// reconcile does so only once billing is on, and Play reconcile only once both
// Play and Stripe billing are on.
func usesBilling(ec envContext, workerMode string) bool {
	switch workerMode {
	case stripeReconcileMode:
		return true
	case appStoreReconcileMode:
		return ec.stripe.enabled
	case playReconcileMode:
		return ec.play.enabled && ec.stripe.enabled
	}
	return false
}

func reconcilesPlay(ec envContext, workerMode string) bool {
	return workerMode == playReconcileMode && ec.play.enabled
}

func needsAuth0M2M(ec envContext, workerMode string) bool {
	return workerMode == "dormant-cleanup" || workerMode == "subscription-sweep" || usesBilling(ec, workerMode) || reconcilesPlay(ec, workerMode)
}

func needsOwnerWebhooks(ec envContext, workerMode string) bool {
	return ec.subscriptionWebhooks != nil && (workerMode == "subscription-sweep" || usesBilling(ec, workerMode) || reconcilesPlay(ec, workerMode))
}
