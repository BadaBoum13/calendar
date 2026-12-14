// Package oidc validates access tokens issued by an OpenID Connect provider (Auth0, Keycloak...):
// RS256 JWTs checked against the provider's JWKS, plus the user's profile from the userinfo endpoint.
package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

// Config describes the provider. Issuer must equal the tokens' "iss" claim exactly (mind the
// trailing slash: Auth0 has one, Keycloak does not). The two URLs are what the API itself calls, so
// they may differ from the public ones (for instance a container-internal hostname).
type Config struct {
	Issuer      string
	JWKSURL     string
	UserinfoURL string
	Audience    string
}

// Auth0 builds the configuration of an Auth0 tenant domain such as "my-tenant.eu.auth0.com".
func Auth0(domainName, audience string) Config {
	base := "https://" + strings.TrimSuffix(strings.TrimPrefix(domainName, "https://"), "/")
	return Config{Issuer: base + "/", JWKSURL: base + "/.well-known/jwks.json", UserinfoURL: base + "/userinfo", Audience: audience}
}

type Client struct {
	cfg  Config
	http *http.Client

	mu   sync.Mutex
	jwks keyfunc.Keyfunc
}

var (
	_ out.TokenVerifier    = (*Client)(nil)
	_ out.IdentityProvider = (*Client)(nil)
)

func New(cfg Config) (*Client, error) {
	if cfg.Issuer == "" || cfg.JWKSURL == "" || cfg.UserinfoURL == "" || cfg.Audience == "" {
		return nil, errors.New("oidc: issuer, JWKS URL, userinfo URL and audience are all required")
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: 5 * time.Second}}, nil
}

// keys loads the signing keys lazily, so the server starts even when Auth0 is unreachable.
func (c *Client) keys() (keyfunc.Keyfunc, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwks == nil {
		k, err := keyfunc.NewDefault([]string{c.cfg.JWKSURL})
		if err != nil {
			return nil, err
		}
		c.jwks = k
	}
	return c.jwks, nil
}

func (c *Client) Verify(_ context.Context, token string) (string, error) {
	kf, err := c.keys()
	if err != nil {
		log.Printf("oidc: cannot load signing keys: %v", err)
		return "", domain.ErrUnauthenticated
	}
	var claims jwt.RegisteredClaims
	_, err = jwt.ParseWithClaims(token, &claims, kf.Keyfunc,
		jwt.WithValidMethods([]string{"RS256"}), // refuses "none" and HMAC downgrade attacks
		jwt.WithIssuer(c.cfg.Issuer),
		jwt.WithAudience(c.cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second))
	if err == nil && claims.Subject == "" {
		err = errors.New("token has no subject")
	}
	if err != nil {
		// the reason stays in the server log (never the token itself); the client only learns "401"
		log.Printf("oidc: token rejected: %v", err)
		return "", domain.ErrUnauthenticated
	}
	return claims.Subject, nil
}

func (c *Client) Profile(ctx context.Context, token string) (out.Profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.UserinfoURL, nil)
	if err != nil {
		return out.Profile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.http.Do(req)
	if err != nil {
		return out.Profile{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return out.Profile{}, fmt.Errorf("oidc userinfo: %s", res.Status)
	}
	var body struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Nickname      string `json:"nickname"`
		Username      string `json:"preferred_username"` // Keycloak
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return out.Profile{}, err
	}
	name := body.Name
	if name == "" {
		name = body.Nickname
	}
	if name == "" {
		name = body.Username
	}
	return out.Profile{Email: body.Email, EmailVerified: body.EmailVerified, Name: name}, nil
}
