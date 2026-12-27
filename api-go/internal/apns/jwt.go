package apns

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"sync"
	"time"
)

// refreshInterval is how long a minted provider JWT is reused before a fresh
// one is signed. Apple rejects a token older than 60 minutes (403
// ExpiredProviderToken) and rejects re-mints more often than once per 20 minutes
// (429 TooManyProviderTokenUpdates). Refreshing at 50 minutes stays safely
// inside both bounds.
const refreshInterval = 50 * time.Minute

// jwtHeader is the JWS header Apple expects: ES256 with the 10-character key id.
type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

// jwtClaims is the JWS payload: the team id as issuer and the issued-at epoch.
type jwtClaims struct {
	Iss string `json:"iss"`
	Iat int64  `json:"iat"`
}

type jwtProvider struct {
	key    *ecdsa.PrivateKey
	keyID  string
	teamID string
	now    func() time.Time

	mu       sync.Mutex
	cached   string
	mintedAt time.Time
}

func newJWTProvider(pemBytes []byte, keyID, teamID string, now func() time.Time) (*jwtProvider, error) {
	key, err := parseP8Key(pemBytes)
	if err != nil {
		return nil, err
	}
	return &jwtProvider{key: key, keyID: keyID, teamID: teamID, now: now}, nil
}

func parseP8Key(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("apns: %w", ErrInvalidAuthKey)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("apns: parse pkcs8 auth key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("apns: %w: auth key is not an ECDSA key", ErrInvalidAuthKey)
	}
	return key, nil
}

func (p *jwtProvider) current() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.now()
	if p.cached != "" && now.Sub(p.mintedAt) <= refreshInterval {
		return p.cached, nil
	}

	token, err := p.mint(now)
	if err != nil {
		return "", err
	}
	p.cached = token
	p.mintedAt = now
	return token, nil
}

func (p *jwtProvider) invalidate() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cached = ""
}

func (p *jwtProvider) mint(now time.Time) (string, error) {
	headerJSON, err := json.Marshal(jwtHeader{Alg: "ES256", Kid: p.keyID})
	if err != nil {
		return "", fmt.Errorf("apns: marshal jwt header: %w", err)
	}
	claimsJSON, err := json.Marshal(jwtClaims{Iss: p.teamID, Iat: now.Unix()})
	if err != nil {
		return "", fmt.Errorf("apns: marshal jwt claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, digest[:])
	if err != nil {
		return "", fmt.Errorf("apns: sign jwt: %w", err)
	}

	sig := jwsSignature(r, s)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// jwsSignature encodes an ECDSA (r, s) pair as the 64-byte r||s form ES256
// requires, left-padding each integer to 32 bytes.
func jwsSignature(r, s *big.Int) []byte {
	const size = 32
	sig := make([]byte, 2*size)
	r.FillBytes(sig[:size])
	s.FillBytes(sig[size:])
	return sig
}
