// Package auth verifies sign-in tokens (ID tokens) issued by AWS Cognito.
//
// The backend never calls Cognito for every request: it downloads the public
// keys of your user pool (JWKS) once, keeps them in memory, and verifies the
// token signature itself. No external dependencies: only the Go standard
// library.
package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Claims holds what the backend keeps from a valid token.
type Claims struct {
	Sub   string // unique and permanent identifier of the person in Cognito
	Phone string // phone number in +223... format, empty if absent

	// AuthTime is the time when the person last entered their PIN
	// (Unix seconds). A simple automatic session refresh does not
	// change it: only a real new PIN updates it. 0 if absent.
	AuthTime int64
}

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

const (
	jwksCacheTTL        = time.Hour        // lifetime of keys in memory
	jwksMinRefetchEvery = time.Minute      // rate limit: at most 1 download/minute if kid is unknown
	clockLeeway         = 30 * time.Second // clock tolerance
	maxTokenBytes       = 8 * 1024
)

// Verifier verifies ID tokens for a specific Cognito user pool.
type Verifier struct {
	issuer   string
	jwksURL  string
	clientID string
	http     *http.Client
	now      func() time.Time

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

// NewVerifier prepares verification for your user pool.
// region = "eu-west-3", userPoolID = "eu-west-3_xxxxxxxxx", clientID = application identifier.
func NewVerifier(region, userPoolID, clientID string) (*Verifier, error) {
	if region == "" || userPoolID == "" || clientID == "" {
		return nil, errors.New("auth: COGNITO_REGION, COGNITO_USER_POOL_ID and COGNITO_CLIENT_ID are required")
	}
	if !strings.HasPrefix(userPoolID, region+"_") {
		return nil, fmt.Errorf("auth: user pool %q does not belong to region %q", userPoolID, region)
	}
	issuer := "https://cognito-idp." + region + ".amazonaws.com/" + userPoolID
	return newVerifier(issuer, issuer+"/.well-known/jwks.json", clientID), nil
}

func newVerifier(issuer, jwksURL, clientID string) *Verifier {
	return &Verifier{
		issuer:   issuer,
		jwksURL:  jwksURL,
		clientID: clientID,
		http:     &http.Client{Timeout: 5 * time.Second},
		now:      time.Now,
		keys:     map[string]*rsa.PublicKey{},
	}
}

// Verify checks the signature, issuer, audience, token use, and expiration date.
func (v *Verifier) Verify(ctx context.Context, token string) (*Claims, error) {
	if token == "" || len(token) > maxTokenBytes {
		return nil, ErrInvalidToken
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}

	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &header); err != nil {
		return nil, ErrInvalidToken
	}
	// Accept ONLY RS256: never "none", never HS256 (classic attack).
	if header.Alg != "RS256" || header.Kid == "" {
		return nil, ErrInvalidToken
	}

	key, err := v.keyFor(ctx, header.Kid)
	if err != nil {
		return nil, ErrInvalidToken
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, ErrInvalidToken
	}

	var c struct {
		Sub      string          `json:"sub"`
		Iss      string          `json:"iss"`
		Aud      json.RawMessage `json:"aud"`
		TokenUse string          `json:"token_use"`
		Exp      int64           `json:"exp"`
		Nbf      int64           `json:"nbf"`
		Phone    string          `json:"phone_number"`
		AuthTime int64           `json:"auth_time"`
	}
	if err := decodeSegment(parts[1], &c); err != nil {
		return nil, ErrInvalidToken
	}

	if c.Iss != v.issuer || c.TokenUse != "id" || c.Sub == "" || !audienceMatches(c.Aud, v.clientID) {
		return nil, ErrInvalidToken
	}
	now := v.now()
	if c.Exp == 0 || now.After(time.Unix(c.Exp, 0).Add(clockLeeway)) {
		return nil, ErrExpiredToken
	}
	if c.Nbf != 0 && now.Add(clockLeeway).Before(time.Unix(c.Nbf, 0)) {
		return nil, ErrInvalidToken
	}
	return &Claims{Sub: c.Sub, Phone: c.Phone, AuthTime: c.AuthTime}, nil
}

func audienceMatches(raw json.RawMessage, want string) bool {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == want
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, a := range many {
			if a == want {
				return true
			}
		}
	}
	return false
}

func decodeSegment(seg string, out any) error {
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// keyFor returns the public key for the requested "kid", downloading it if needed.
func (v *Verifier) keyFor(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	k, ok := v.keys[kid]
	fresh := v.now().Sub(v.fetchedAt) < jwksCacheTTL
	canRefetch := v.now().Sub(v.fetchedAt) >= jwksMinRefetchEvery
	v.mu.RUnlock()
	if ok && fresh {
		return k, nil
	}
	// Unknown key or stale cache: re-download, but no more than once per minute
	// (otherwise someone could make us call Cognito in a loop with fake "kid"s).
	if !canRefetch {
		if ok {
			return k, nil
		}
		return nil, errors.New("auth: unknown key id")
	}
	if err := v.refresh(ctx); err != nil {
		if ok { // Cognito unreachable: keep the old key rather than blocking everyone
			return k, nil
		}
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	return nil, errors.New("auth: unknown key id")
}

func (v *Verifier) refresh(ctx context.Context) error {
	v.mu.Lock()
	// Another call may have just done it while we waited for the lock.
	if v.now().Sub(v.fetchedAt) < jwksMinRefetchEvery {
		v.mu.Unlock()
		return nil
	}
	v.fetchedAt = v.now() // record the attempt right away (even on failure) to rate-limit
	v.mu.Unlock()

	keys, err := v.fetchKeys(ctx)
	v.mu.Lock()
	defer v.mu.Unlock()
	if err != nil {
		if len(v.keys) == 0 {
			// Cold start and Cognito unreachable: retry in 5 seconds, not in 1 minute.
			v.fetchedAt = v.now().Add(-jwksMinRefetchEvery + 5*time.Second)
		}
		return err
	}
	v.keys = keys
	return nil
}

func (v *Verifier) fetchKeys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth: jwks status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, jk := range doc.Keys {
		if jk.Kty != "RSA" || jk.Kid == "" {
			continue
		}
		nb, err1 := base64.RawURLEncoding.DecodeString(jk.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(jk.E)
		if err1 != nil || err2 != nil || len(nb) == 0 || len(eb) == 0 {
			continue
		}
		e := new(big.Int).SetBytes(eb)
		if !e.IsInt64() || e.Int64() < 3 || e.Int64() > 1<<31-1 {
			continue
		}
		keys[jk.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(e.Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("auth: no usable key in jwks")
	}
	return keys, nil
}
