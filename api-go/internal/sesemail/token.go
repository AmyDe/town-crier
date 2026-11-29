package sesemail

import (
	"context"
	"fmt"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

const (
	tokenExchangeScope = "api://AzureADTokenExchange/.default" //nolint:gosec // G101: a public OAuth scope, not a credential
	tokenTimeout       = 30 * time.Second
)

type tokenCredential interface {
	GetToken(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error)
}

// tokenRetriever implements stscreds.IdentityTokenRetriever with an Entra
// managed identity token. The token is never logged or included in errors.
type tokenRetriever struct {
	cred tokenCredential
}

// GetIdentityToken returns a fresh managed identity token for the AWS web
// identity exchange. The interface carries no context, so it bounds the call
// with its own timeout.
func (r *tokenRetriever) GetIdentityToken() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tokenTimeout)
	defer cancel()

	tok, err := r.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{tokenExchangeScope}})
	if err != nil {
		return nil, fmt.Errorf("sesemail: get managed identity token: %w", err)
	}
	return []byte(tok.Token), nil
}
