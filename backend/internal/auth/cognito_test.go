package auth

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const testClient = "client123"

type fixture struct {
	t      *testing.T
	srv    *httptest.Server
	v      *Verifier
	keys   map[string]*rsa.PrivateKey // kid -> private key published in JWKS
	hits   atomic.Int32
	down   atomic.Bool
	now    time.Time
	issuer string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, keys: map[string]*rsa.PrivateKey{}, now: time.Unix(1_800_000_000, 0)}
	f.addKey("kid1")
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if f.down.Load() {
			http.Error(w, "down", 500)
			return
		}
		type jk struct{ Kid, Kty, N, E string }
		var out struct{ Keys []map[string]string }
		for kid, k := range f.keys {
			out.Keys = append(out.Keys, map[string]string{
				"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig",
				"n": b64(k.N.Bytes()), "e": b64(big.NewInt(int64(k.E)).Bytes()),
			})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(f.srv.Close)
	f.issuer = "https://cognito-idp.eu-west-3.amazonaws.com/eu-west-3_TEST"
	f.v = newVerifier(f.issuer, f.srv.URL, testClient)
	f.v.now = func() time.Time { return f.now }
	return f
}

func (f *fixture) addKey(kid string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		f.t.Fatal(err)
	}
	f.keys[kid] = k
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (f *fixture) claims(mod func(m map[string]any)) map[string]any {
	m := map[string]any{
		"sub": "user-abc", "iss": f.issuer, "aud": testClient, "token_use": "id",
		"exp": f.now.Add(time.Hour).Unix(), "iat": f.now.Unix(), "phone_number": "+491631721300",
	}
	if mod != nil {
		mod(m)
	}
	return m
}

func (f *fixture) sign(kid string, claims map[string]any) string {
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	pl, _ := json.Marshal(claims)
	signing := b64(hdr) + "." + b64(pl)
	d := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.keys[kid], crypto.SHA256, d[:])
	if err != nil {
		f.t.Fatal(err)
	}
	return signing + "." + b64(sig)
}

func (f *fixture) verify(tok string) (*Claims, error) {
	return f.v.Verify(context.Background(), tok)
}

func TestValidToken(t *testing.T) {
	f := newFixture(t)
	c, err := f.verify(f.sign("kid1", f.claims(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if c.Sub != "user-abc" || c.Phone != "+491631721300" {
		t.Fatalf("bad claims %+v", c)
	}
}

func TestAudienceAsArray(t *testing.T) {
	f := newFixture(t)
	tok := f.sign("kid1", f.claims(func(m map[string]any) { m["aud"] = []string{"other", testClient} }))
	if _, err := f.verify(tok); err != nil {
		t.Fatal(err)
	}
}

func TestRejects(t *testing.T) {
	f := newFixture(t)
	good := f.sign("kid1", f.claims(nil))
	parts := strings.Split(good, ".")

	// forged token: modified payload with the old signature
	forgedPayload, _ := json.Marshal(f.claims(func(m map[string]any) { m["sub"] = "someone-else" }))
	tampered := parts[0] + "." + b64(forgedPayload) + "." + parts[2]

	// "none" alg
	noneHdr, _ := json.Marshal(map[string]string{"alg": "none", "kid": "kid1"})
	pl, _ := json.Marshal(f.claims(nil))
	none := b64(noneHdr) + "." + b64(pl) + "."

	// RS256 -> HS256 confusion: signed with HMAC using the public key as secret
	hsHdr, _ := json.Marshal(map[string]string{"alg": "HS256", "kid": "kid1"})
	signing := b64(hsHdr) + "." + b64(pl)
	mac := hmac.New(sha256.New, f.keys["kid1"].N.Bytes())
	mac.Write([]byte(signing))
	hs := signing + "." + b64(mac.Sum(nil))

	// signed with another key, but with a known "kid"
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "kid1"})
	s2 := b64(hdr) + "." + b64(pl)
	d := sha256.Sum256([]byte(s2))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, other, crypto.SHA256, d[:])
	wrongKey := s2 + "." + b64(sig)

	cases := map[string]string{
		"expired":           f.sign("kid1", f.claims(func(m map[string]any) { m["exp"] = f.now.Add(-time.Hour).Unix() })),
		"no exp":            f.sign("kid1", f.claims(func(m map[string]any) { delete(m, "exp") })),
		"wrong audience":    f.sign("kid1", f.claims(func(m map[string]any) { m["aud"] = "another-app" })),
		"no audience":       f.sign("kid1", f.claims(func(m map[string]any) { delete(m, "aud") })),
		"wrong issuer":      f.sign("kid1", f.claims(func(m map[string]any) { m["iss"] = "https://evil.example.com/pool" })),
		"access token":      f.sign("kid1", f.claims(func(m map[string]any) { m["token_use"] = "access" })),
		"no sub":            f.sign("kid1", f.claims(func(m map[string]any) { m["sub"] = "" })),
		"not yet valid":     f.sign("kid1", f.claims(func(m map[string]any) { m["nbf"] = f.now.Add(time.Hour).Unix() })),
		"tampered":          tampered,
		"alg none":          none,
		"HS256 confusion":   hs,
		"wrong signing key": wrongKey,
		"unknown kid":       f.sign("kid1", f.claims(nil))[:0] + strings.Replace(good, parts[0], b64([]byte(`{"alg":"RS256","kid":"nope"}`)), 1),
		"empty":             "",
		"garbage":           "abc",
		"two parts":         parts[0] + "." + parts[1],
		"bad base64":        "!!!." + parts[1] + "." + parts[2],
		"huge":              strings.Repeat("a", 9000),
	}
	for name, tok := range cases {
		if _, err := f.verify(tok); err == nil {
			t.Errorf("%s: token accepted but must be rejected", name)
		}
	}
	if _, err := f.verify(good); err != nil {
		t.Errorf("good token rejected after the bad ones: %v", err)
	}
}

func TestExpiredReturnsExpiredError(t *testing.T) {
	f := newFixture(t)
	tok := f.sign("kid1", f.claims(func(m map[string]any) { m["exp"] = f.now.Add(-time.Hour).Unix() }))
	if _, err := f.verify(tok); err != ErrExpiredToken {
		t.Fatalf("want ErrExpiredToken, got %v", err)
	}
}

func TestClockLeeway(t *testing.T) {
	f := newFixture(t)
	tok := f.sign("kid1", f.claims(func(m map[string]any) { m["exp"] = f.now.Add(-10 * time.Second).Unix() }))
	if _, err := f.verify(tok); err != nil {
		t.Fatalf("10s past expiry must pass thanks to the leeway: %v", err)
	}
}

func TestCachesKeys(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 20; i++ {
		if _, err := f.verify(f.sign("kid1", f.claims(nil))); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.hits.Load(); n != 1 {
		t.Fatalf("JWKS fetched %d times, want 1", n)
	}
}

func TestUnknownKidDoesNotHammerCognito(t *testing.T) {
	f := newFixture(t)
	_, _ = f.verify(f.sign("kid1", f.claims(nil))) // load cache (1 call)
	bogus := b64([]byte(`{"alg":"RS256","kid":"fake"}`))
	for i := 0; i < 50; i++ {
		_, _ = f.verify(bogus + "." + b64([]byte(`{}`)) + "." + b64([]byte("x")))
	}
	if n := f.hits.Load(); n > 1 {
		t.Fatalf("attacker caused %d JWKS fetches, want at most 1 within a minute", n)
	}
}

func TestKeyRotation(t *testing.T) {
	f := newFixture(t)
	if _, err := f.verify(f.sign("kid1", f.claims(nil))); err != nil {
		t.Fatal(err)
	}
	f.addKey("kid2") // Cognito publishes a new key
	f.now = f.now.Add(2 * time.Minute)
	if _, err := f.verify(f.sign("kid2", f.claims(func(m map[string]any) { m["exp"] = f.now.Add(time.Hour).Unix() }))); err != nil {
		t.Fatalf("new key must be picked up: %v", err)
	}
}

func TestCognitoDownKeepsCachedKey(t *testing.T) {
	f := newFixture(t)
	if _, err := f.verify(f.sign("kid1", f.claims(nil))); err != nil {
		t.Fatal(err)
	}
	f.down.Store(true)
	f.now = f.now.Add(2 * time.Hour) // stale cache, Cognito down
	tok := f.sign("kid1", f.claims(func(m map[string]any) { m["exp"] = f.now.Add(time.Hour).Unix() }))
	if _, err := f.verify(tok); err != nil {
		t.Fatalf("cached key must still work when Cognito is down: %v", err)
	}
}

func TestNewVerifierValidation(t *testing.T) {
	if _, err := NewVerifier("", "eu-west-3_x", "c"); err == nil {
		t.Error("empty region accepted")
	}
	if _, err := NewVerifier("eu-west-3", "us-east-1_x", "c"); err == nil {
		t.Error("pool from another region accepted")
	}
	v, err := NewVerifier("eu-west-3", "eu-west-3_ABC", "c")
	if err != nil || v.issuer != "https://cognito-idp.eu-west-3.amazonaws.com/eu-west-3_ABC" ||
		v.jwksURL != v.issuer+"/.well-known/jwks.json" {
		t.Errorf("bad issuer/jwks url: %+v %v", v, err)
	}
}

func TestMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newFixture(t)
	mw := f.v.Middleware()
	run := func(authz string) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/me/campaigns", nil)
		if authz != "" {
			c.Request.Header.Set("Authorization", authz)
		}
		// A dev header must NEVER be enough to authenticate.
		c.Request.Header.Set("X-Dev-Organizer-ID", "whatever")
		mw(c)
		return c, w
	}
	good := f.sign("kid1", f.claims(nil))

	c, w := run("Bearer " + good)
	if c.IsAborted() || w.Code == http.StatusUnauthorized {
		t.Fatalf("valid token blocked: %d %s", w.Code, w.Body.String())
	}
	if id, ok := UserID(c); !ok || id != "user-abc" {
		t.Fatalf("UserID = %q %v", id, ok)
	}
	if Phone(c) != "+491631721300" {
		t.Fatalf("Phone = %q", Phone(c))
	}
	for name, h := range map[string]string{
		"no header":    "",
		"wrong scheme": "Basic " + good,
		"empty bearer": "Bearer ",
		"garbage":      "Bearer abc",
	} {
		c, w := run(h)
		if !c.IsAborted() || w.Code != http.StatusUnauthorized {
			t.Errorf("%s: want 401, got aborted=%v status=%d", name, c.IsAborted(), w.Code)
		}
		if _, ok := UserID(c); ok {
			t.Errorf("%s: user id must not be set", name)
		}
	}
}

func TestColdStartOutageRecoversQuickly(t *testing.T) {
	f := newFixture(t)
	f.down.Store(true)
	tok := f.sign("kid1", f.claims(nil))
	if _, err := f.verify(tok); err == nil {
		t.Fatal("must fail while Cognito is down and no key is cached")
	}
	f.down.Store(false)
	f.now = f.now.Add(6 * time.Second) // no need to wait 1 minute
	if _, err := f.verify(tok); err != nil {
		t.Fatalf("must recover 6s after the outage: %v", err)
	}
}

func TestRequireRecentLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newFixture(t)
	login := f.v.Middleware()
	recent := f.v.RequireRecentLogin(5*time.Minute, false)

	run := func(claims map[string]any, mw gin.HandlerFunc, withToken bool) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/me/payout-accounts", nil)
		if withToken {
			c.Request.Header.Set("Authorization", "Bearer "+f.sign("kid1", claims))
			login(c)
			if c.IsAborted() {
				t.Fatalf("login middleware refused: %s", w.Body.String())
			}
		}
		mw(c)
		return c, w
	}
	at := func(d time.Duration) map[string]any {
		return f.claims(func(m map[string]any) { m["auth_time"] = f.now.Add(d).Unix() })
	}

	// PIN entered 1 minute ago: accepted.
	if c, w := run(at(-time.Minute), recent, true); c.IsAborted() {
		t.Fatalf("fresh login blocked: %d %s", w.Code, w.Body.String())
	}
	// PIN entered 10 minutes ago, 3 days ago, never, or in the future: rejected with the right code.
	cases := map[string]map[string]any{
		"10 minutes ago": at(-10 * time.Minute),
		"3 days ago":     at(-72 * time.Hour),
		"no auth_time":   f.claims(nil),
		"auth_time zero": f.claims(func(m map[string]any) { m["auth_time"] = 0 }),
		"in the future":  at(2 * time.Hour),
	}
	for name, cl := range cases {
		c, w := run(cl, recent, true)
		if !c.IsAborted() || w.Code != http.StatusForbidden {
			t.Errorf("%s: want 403, got aborted=%v status=%d", name, c.IsAborted(), w.Code)
			continue
		}
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if body["code"] != "recent_login_required" {
			t.Errorf("%s: wrong code %q", name, body["code"])
		}
	}
	// No token: rejected in production, allowed only in dev mode.
	if c, _ := run(nil, recent, false); !c.IsAborted() {
		t.Error("no token must be refused when allowDev=false")
	}
	dev := f.v.RequireRecentLogin(5*time.Minute, true)
	if c, _ := run(nil, dev, false); c.IsAborted() {
		t.Error("no token must pass when allowDev=true")
	}
	// Even in dev mode, a stale token is rejected.
	if c, _ := run(at(-time.Hour), dev, true); !c.IsAborted() {
		t.Error("stale token must be refused even in dev mode")
	}
}
