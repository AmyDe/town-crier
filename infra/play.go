package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

const (
	playReconcileMode    = "play-reconcile"
	playServiceSecretRef = "play-service-account"
)

// playSettings is a stack's Google Play billing config. Every value is optional
// while enabled is false, and an unset value produces no secret and no env var.
type playSettings struct {
	enabled            bool
	packageName        string
	serviceAccountJSON *pulumi.StringOutput
	rtdnAudience       string
	rtdnServiceAccount string
	allowTestPurchases bool
}

func loadPlaySettings(conf *config.Config, env string) (playSettings, error) {
	enabled := conf.GetBool("playBillingEnabled")
	if err := checkPlayConfig(env, enabled, conf.Get); err != nil {
		return playSettings{}, err
	}
	var serviceAccountJSON *pulumi.StringOutput
	if conf.Get("playServiceAccountJson") != "" {
		v := conf.RequireSecret("playServiceAccountJson")
		serviceAccountJSON = &v
	}
	return playSettings{
		enabled:            enabled,
		packageName:        conf.Get("playPackageName"),
		serviceAccountJSON: serviceAccountJSON,
		rtdnAudience:       conf.Get("playRtdnAudience"),
		rtdnServiceAccount: conf.Get("playRtdnServiceAccount"),
		allowTestPurchases: conf.GetBool("playAllowTestPurchases"),
	}, nil
}

// checkPlayConfig stops a deploy that would roll out containers which refuse to
// start for lack of a Play value, or let test purchases grant a tier in prod.
func checkPlayConfig(env string, enabled bool, get func(string) string) error {
	if allow, err := strconv.ParseBool(get("playAllowTestPurchases")); err == nil && allow && env == "prod" {
		return fmt.Errorf("town-crier:playAllowTestPurchases must not be true in prod")
	}
	if !enabled {
		return nil
	}
	var missing []string
	for _, key := range []string{
		"playPackageName",
		"playServiceAccountJson",
		"playRtdnAudience",
		"playRtdnServiceAccount",
	} {
		if get(key) == "" {
			missing = append(missing, "town-crier:"+key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("playBillingEnabled is true but these config keys are unset: %s", strings.Join(missing, ", "))
	}
	return nil
}

func (p playSettings) secrets() app.SecretArray {
	if p.serviceAccountJSON == nil {
		return nil
	}
	return app.SecretArray{&app.SecretArgs{Name: pulumi.String(playServiceSecretRef), Value: *p.serviceAccountJSON}}
}

// erasureEnv is what account erasure needs to cancel a Play subscription.
func (p playSettings) erasureEnv() app.EnvironmentVarArray {
	var vars app.EnvironmentVarArray
	if p.packageName != "" {
		vars = append(vars, app.EnvironmentVarArgs{Name: pulumi.String("PLAY_PACKAGE_NAME"), Value: pulumi.String(p.packageName)})
	}
	if p.serviceAccountJSON != nil {
		vars = append(vars, app.EnvironmentVarArgs{Name: pulumi.String("PLAY_SERVICE_ACCOUNT_JSON"), SecretRef: pulumi.String(playServiceSecretRef), Value: pulumi.String("")})
	}
	return vars
}

// envVars is the whole Play set: a process with Play billing on exits at startup
// if a required one is missing.
func (p playSettings) envVars() app.EnvironmentVarArray {
	vars := p.erasureEnv()
	plain := func(name, value string) {
		if value != "" {
			vars = append(vars, app.EnvironmentVarArgs{Name: pulumi.String(name), Value: pulumi.String(value)})
		}
	}
	plain("PLAY_RTDN_AUDIENCE", p.rtdnAudience)
	plain("PLAY_RTDN_SERVICE_ACCOUNT", p.rtdnServiceAccount)
	if p.allowTestPurchases {
		plain("PLAY_ALLOW_TEST_PURCHASES", "true")
	}
	if p.enabled {
		plain("PLAY_BILLING_ENABLED", "true")
	}
	return vars
}
