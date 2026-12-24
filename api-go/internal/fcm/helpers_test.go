package fcm

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"testing"
	"time"
)

// newTestKeyPEM generates an RSA-2048 key encoded as a PKCS8 PEM block, the same
// shape a Google service-account key carries in its private_key field. Returned
// alongside the public half so a test can verify the assertion signature.
func newTestKeyPEM(t *testing.T) (pemBytes []byte, pub *rsa.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	pemBytes = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return pemBytes, &key.PublicKey
}

// newTestServiceAccountJSON builds a service-account key JSON pointing its token
// endpoint at tokenURI, with the given PEM private key.
func newTestServiceAccountJSON(t *testing.T, tokenURI string, pemBytes []byte) string {
	t.Helper()
	sa := map[string]string{
		"type":         "service_account",
		"project_id":   "town-crier-test",
		"client_email": "fcm@town-crier-test.iam.gserviceaccount.com",
		"private_key":  string(pemBytes),
		"token_uri":    tokenURI,
	}
	raw, err := json.Marshal(sa)
	if err != nil {
		t.Fatalf("marshal service account: %v", err)
	}
	return string(raw)
}

func fixedClock() func() time.Time {
	return func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
}
