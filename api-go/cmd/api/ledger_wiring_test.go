package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

func TestBuildShadow(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	if buildShadow(platform.LedgerModeOff, nil, logger) != nil {
		t.Error("off mode built a shadow")
	}
	if buildShadow(platform.LedgerModeShadow, nil, logger) == nil {
		t.Error("shadow mode built none")
	}
}

type recordingLedger struct{ sources []entitlements.EventSource }

func (l *recordingLedger) Apply(_ context.Context, _ string, changes ...entitlements.Change) (entitlements.Result, error) {
	l.sources = append(l.sources, changes[0].Event.Source)
	return entitlements.Result{}, nil
}

func (l *recordingLedger) ApplyFunc(_ context.Context, _ string, build entitlements.Builder) (entitlements.Result, error) {
	changes, err := build(entitlements.Cache{}, nil)
	if err != nil {
		return entitlements.Result{}, err
	}
	l.sources = append(l.sources, changes[0].Event.Source)
	return entitlements.Result{}, nil
}

func (l *recordingLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	l.sources = append(l.sources, e.Source)
	return e.Outcome, nil
}

func (l *recordingLedger) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	return "", entitlements.ErrGrantNotFound
}

type emailAdminStore struct {
	fakeAdminStore
	profile profiles.UserProfile
}

func (s emailAdminStore) GetByEmail(context.Context, string) (*profiles.UserProfile, error) {
	p := s.profile
	return &p, nil
}

type redeemableOfferStore struct{ fakeOfferStore }

func (redeemableOfferStore) Get(context.Context, string) (offercodes.OfferCode, error) {
	return offercodes.OfferCode{Code: "ABCDEFGHJKMN", Tier: profiles.TierPro, DurationDays: 30, MaxRedemptions: 1}, nil
}

func (redeemableOfferStore) RedeemWithCAS(context.Context, string, string, time.Time) error {
	return nil
}

// testAppleChain signs JWS payloads the way App Store Server does, under a
// throwaway root.
type testAppleChain struct {
	certs []*x509.Certificate
	key   *ecdsa.PrivateKey
}

func newTestAppleChain(t *testing.T) testAppleChain {
	t.Helper()
	var chain testAppleChain
	var parent *x509.Certificate
	var parentKey *ecdsa.PrivateKey
	for i, marker := range []asn1.ObjectIdentifier{nil, {1, 2, 840, 113635, 100, 6, 2, 1}, {1, 2, 840, 113635, 100, 6, 11, 1}} {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(int64(i + 1)), Subject: pkix.Name{CommonName: fmt.Sprint("test ", i)},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		}
		if i < 2 {
			tmpl.IsCA, tmpl.BasicConstraintsValid, tmpl.KeyUsage = true, true, x509.KeyUsageCertSign
		}
		if marker != nil {
			tmpl.ExtraExtensions = []pkix.Extension{{Id: marker, Value: []byte{0x05, 0x00}}}
		}
		if parent == nil {
			parent, parentKey = tmpl, key
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		chain.certs = append([]*x509.Certificate{cert}, chain.certs...)
		parent, parentKey, chain.key = cert, key, key
	}
	return chain
}

func (c testAppleChain) sign(t *testing.T, payload string) string {
	t.Helper()
	x5c := make([]string, len(c.certs))
	for i, cert := range c.certs {
		x5c[i] = base64.StdEncoding.EncodeToString(cert.Raw)
	}
	header, err := json.Marshal(map[string]any{"alg": "ES256", "x5c": x5c})
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
	digest := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, c.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestRouter_EveryWriterFeedsTheShadow(t *testing.T) {
	t.Parallel()
	for name, on := range map[string]bool{"shadow": true, "off": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			logger := slog.New(slog.DiscardHandler)
			ledger := &recordingLedger{}
			var opts []routerOption
			if on {
				opts = append(opts, withShadow(entitlements.NewShadow(ledger, logger)))
			}
			chain := newTestAppleChain(t)
			verifier, err := subscriptions.NewJWSVerifier(chain.certs[2:], time.Now)
			if err != nil {
				t.Fatal(err)
			}
			const userID = "auth0|ledgerwire"
			store := newFakeProfileStore()
			profile, err := profiles.NewProfile(userID, "u@example.com", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			store.byID[userID] = profile
			h := newRouter(staticValidator{claims: auth.Claims{Subject: userID}}, []string{"https://towncrierapp.uk"}, store, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), redeemableOfferStore{}, emailAdminStore{profile: *profile}, "s3cret", "", verifier, fakeSubNotifStore{}, "uk.towncrierapp.mobile", []string{"Production"}, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger, opts...)

			txn := chain.sign(t, fmt.Sprintf(`{"transactionId":"t","originalTransactionId":"o","productId":%q,"bundleId":"uk.towncrierapp.mobile","purchaseDate":1,"expiresDate":%d,"environment":"Production"}`,
				subscriptions.ProductProMonthly, time.Now().AddDate(0, 1, 0).UnixMilli()))
			note := chain.sign(t, fmt.Sprintf(`{"notificationType":"DID_RENEW","notificationUUID":"n","data":{"signedTransactionInfo":%q}}`, txn))

			serve := func(method, path, body string) {
				req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer tok")
				req.Header.Set("X-Admin-Key", "s3cret")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
				}
			}
			serve(http.MethodPost, "/v1/offer-codes/redeem", `{"code":"ABCDEFGHJKMN"}`)
			serve(http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)
			serve(http.MethodPost, "/v1/subscriptions/verify", fmt.Sprintf(`{"signedTransaction":%q}`, txn))
			serve(http.MethodPost, "/v1/webhooks/appstore", fmt.Sprintf(`{"signedPayload":%q}`, note))

			var want []entitlements.EventSource
			if on {
				want = []entitlements.EventSource{entitlements.EventSourceOfferCode, entitlements.EventSourceAdmin,
					entitlements.EventSourceApple, entitlements.EventSourceApple}
			}
			if !reflect.DeepEqual(ledger.sources, want) {
				t.Errorf("ledger writes = %v, want %v", ledger.sources, want)
			}
		})
	}
}
