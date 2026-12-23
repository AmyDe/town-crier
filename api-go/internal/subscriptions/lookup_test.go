package subscriptions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

const testAccountToken = "0b7a2c4e-1111-4222-8333-944445555666"

func TestDecodeTransaction_AppAccountToken(t *testing.T) {
	t.Parallel()
	const txn = `{"transactionId":"t","originalTransactionId":"o","productId":"p","bundleId":"b","environment":"e"`
	for name, tc := range map[string]struct{ suffix, want string }{
		"absent":    {`}`, ""},
		"present":   {`,"appAccountToken":"` + testAccountToken + `"}`, testAccountToken},
		"uppercase": {`,"appAccountToken":"` + strings.ToUpper(testAccountToken) + `"}`, testAccountToken},
		"not uuid":  {`,"appAccountToken":"someone"}`, ""},
		"number":    {`,"appAccountToken":7}`, ""},
		"null":      {`,"appAccountToken":null}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := DecodeTransaction(txn + tc.suffix)
			if err != nil {
				t.Fatalf("DecodeTransaction: %v", err)
			}
			if got.AppAccountToken != tc.want {
				t.Errorf("AppAccountToken = %q, want %q", got.AppAccountToken, tc.want)
			}
		})
	}
}

type fakeGrantOwners struct {
	owner string
	err   error
}

func (f fakeGrantOwners) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.owner == "" {
		return "", entitlements.ErrGrantNotFound
	}
	return f.owner, nil
}

type fakeUsers map[string]*profiles.UserProfile

func (f fakeUsers) Get(_ context.Context, userID string) (*profiles.UserProfile, error) {
	if p, ok := f[userID]; ok {
		return p, nil
	}
	return nil, profiles.ErrNotFound
}

func (f fakeUsers) GetByAppAccountToken(_ context.Context, token string) (*profiles.UserProfile, error) {
	for _, p := range f {
		if p.AppAccountToken != nil && *p.AppAccountToken == token {
			return p, nil
		}
	}
	return nil, profiles.ErrNotFound
}

func TestNotificationProcessor_LocateSubscriber(t *testing.T) {
	t.Parallel()
	token := testAccountToken
	users := fakeUsers{
		"owner": {UserID: "owner"},
		"token": {UserID: "token", AppAccountToken: &token},
	}
	linked := &profiles.UserProfile{UserID: "linked"}
	broken := errors.New("db down")

	tests := []struct {
		name    string
		options []Option
		linked  *profiles.UserProfile
		token   string
		want    string
		wantErr error
	}{
		{name: "without the lookup the token is ignored", token: token, wantErr: profiles.ErrNotFound},
		{name: "without the lookup the users row decides", linked: linked, token: token, want: "linked"},
		{name: "grant owner beats the users row", options: []Option{WithPrimaryLookup(fakeGrantOwners{owner: "owner"}, users, users)},
			linked: linked, token: token, want: "owner"},
		{name: "users row beats the token", options: []Option{WithPrimaryLookup(fakeGrantOwners{}, users, users)},
			linked: linked, token: token, want: "linked"},
		{name: "token is the last resort", options: []Option{WithPrimaryLookup(fakeGrantOwners{}, users, users)},
			token: token, want: "token"},
		{name: "no token", options: []Option{WithPrimaryLookup(fakeGrantOwners{}, users, users)},
			wantErr: profiles.ErrNotFound},
		{name: "an erased grant owner is not replaced", options: []Option{WithPrimaryLookup(fakeGrantOwners{owner: "gone"}, users, users)},
			token: token, wantErr: profiles.ErrNotFound},
		{name: "owner lookup failure", options: []Option{WithPrimaryLookup(fakeGrantOwners{err: broken}, users, users)},
			token: token, wantErr: broken},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			byTxn := &fakeProfileByTxn{profile: tc.linked}
			p := NewNotificationProcessor(nil, byTxn, nil, nil, testBundleID, testAllowedEnvs, nil, nil, tc.options...)

			got, err := p.locateSubscriber(context.Background(), DecodedTransaction{
				OriginalTransactionID: "orig-1", AppAccountToken: tc.token,
			})

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && got.UserID != tc.want {
				t.Errorf("user = %q, want %q", got.UserID, tc.want)
			}
		})
	}
}
