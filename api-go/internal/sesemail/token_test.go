package sesemail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

type fakeTokenCredential struct {
	token string
	err   error
	opts  []policy.TokenRequestOptions
}

func (f *fakeTokenCredential) GetToken(_ context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	f.opts = append(f.opts, opts)
	if f.err != nil {
		return azcore.AccessToken{}, f.err
	}
	return azcore.AccessToken{Token: f.token, ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func TestTokenRetriever_ReturnsManagedIdentityToken(t *testing.T) {
	t.Parallel()

	cred := &fakeTokenCredential{token: "eyJ.fake.token"}
	got, err := (&tokenRetriever{cred: cred}).GetIdentityToken()
	if err != nil {
		t.Fatalf("GetIdentityToken: %v", err)
	}
	if string(got) != "eyJ.fake.token" {
		t.Errorf("token = %q", got)
	}
	if len(cred.opts) != 1 || len(cred.opts[0].Scopes) != 1 || cred.opts[0].Scopes[0] != "api://AzureADTokenExchange/.default" {
		t.Errorf("token request opts = %+v, want scope api://AzureADTokenExchange/.default", cred.opts)
	}
}

func TestTokenRetriever_PropagatesError(t *testing.T) {
	t.Parallel()

	cause := errors.New("imds unavailable")
	_, err := (&tokenRetriever{cred: &fakeTokenCredential{err: cause}}).GetIdentityToken()
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want it to wrap the cause", err)
	}
	if strings.Contains(err.Error(), "eyJ") {
		t.Errorf("error leaks token material: %v", err)
	}
}
