package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
)

const audience = "https://api.calendar.test"

// stub plays the identity provider: a JWKS endpoint and /userinfo.
func stub(t *testing.T, key *rsa.PrivateKey) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		enc := base64.RawURLEncoding
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": enc.EncodeToString(key.N.Bytes()), "e": enc.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"email":"ann@example.com","email_verified":true,"nickname":"ann"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := New(Config{Issuer: srv.URL + "/", JWKSURL: srv.URL + "/.well-known/jwks.json", UserinfoURL: srv.URL + "/userinfo", Audience: audience})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sign(t *testing.T, c *Client, key *rsa.PrivateKey, method jwt.SigningMethod, mutate func(*jwt.RegisteredClaims)) string {
	t.Helper()
	claims := jwt.RegisteredClaims{Issuer: c.cfg.Issuer, Subject: "auth0|42", Audience: jwt.ClaimStrings{audience},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	if mutate != nil {
		mutate(&claims)
	}
	tok := jwt.NewWithClaims(method, claims)
	tok.Header["kid"] = "k1"
	var secret any = key
	if method == jwt.SigningMethodHS256 {
		secret = []byte("whatever")
	}
	s, err := tok.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerify(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	c := stub(t, key)
	ctx := context.Background()

	if sub, err := c.Verify(ctx, sign(t, c, key, jwt.SigningMethodRS256, nil)); err != nil || sub != "auth0|42" {
		t.Fatalf("valid token rejected: %q %v", sub, err)
	}
	bad := map[string]string{
		"wrong audience": sign(t, c, key, jwt.SigningMethodRS256, func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other"} }),
		"wrong issuer":   sign(t, c, key, jwt.SigningMethodRS256, func(c *jwt.RegisteredClaims) { c.Issuer = "https://evil.example/" }),
		"expired":        sign(t, c, key, jwt.SigningMethodRS256, func(c *jwt.RegisteredClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour)) }),
		"no expiry":      sign(t, c, key, jwt.SigningMethodRS256, func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil }),
		"no subject":     sign(t, c, key, jwt.SigningMethodRS256, func(c *jwt.RegisteredClaims) { c.Subject = "" }),
		"foreign key":    sign(t, c, other, jwt.SigningMethodRS256, nil),
		"hmac downgrade": sign(t, c, key, jwt.SigningMethodHS256, nil),
		"garbage":        "not-a-jwt",
	}
	for name, tok := range bad {
		if _, err := c.Verify(ctx, tok); !errors.Is(err, domain.ErrUnauthenticated) {
			t.Errorf("%s: expected ErrUnauthenticated, got %v", name, err)
		}
	}
}

func TestProfile(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	c := stub(t, key)
	p, err := c.Profile(context.Background(), "good")
	if err != nil || p.Email != "ann@example.com" || !p.EmailVerified || p.Name != "ann" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := c.Profile(context.Background(), "bad"); err == nil {
		t.Fatal("expected an error for a rejected token")
	}
}

func TestAuth0Config(t *testing.T) {
	c := Auth0("https://my-tenant.eu.auth0.com/", "https://api")
	if c.Issuer != "https://my-tenant.eu.auth0.com/" || c.JWKSURL != "https://my-tenant.eu.auth0.com/.well-known/jwks.json" || c.UserinfoURL != "https://my-tenant.eu.auth0.com/userinfo" {
		t.Fatalf("%+v", c)
	}
	if _, err := New(Config{Issuer: "x"}); err == nil {
		t.Fatal("an incomplete configuration must be refused")
	}
}
