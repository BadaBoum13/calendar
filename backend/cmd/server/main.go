package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/httpapi"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/memory"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/oidc"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/postgres"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/app"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// authFromEnv reads the identity provider settings. Generic OpenID Connect:
//
//	OIDC_ISSUER        must equal the tokens' "iss" claim exactly
//	OIDC_AUDIENCE      identifier of this API (checked against the token's "aud")
//	OIDC_CLIENT_ID     the single-page app's client (only handed to the app)
//	OIDC_JWKS_URL      defaults to ISSUER/.well-known/jwks.json (right for Auth0)
//	OIDC_USERINFO_URL  defaults to ISSUER/userinfo (right for Auth0)
//	OIDC_PROVIDER      "auth0" or "oidc"; guessed from the issuer when empty
//
// For Auth0, AUTH0_DOMAIN, AUTH0_AUDIENCE and AUTH0_CLIENT_ID are enough.
func authFromEnv() (oidc.Config, httpapi.PublicConfig) {
	issuer := os.Getenv("OIDC_ISSUER")
	if issuer == "" {
		d := os.Getenv("AUTH0_DOMAIN")
		if d == "" {
			log.Fatal("identity provider not configured: set AUTH0_DOMAIN (Auth0) or OIDC_ISSUER (any OpenID Connect provider)")
		}
		issuer = oidc.Auth0(d, "x").Issuer
	}
	audience := firstEnv("OIDC_AUDIENCE", "AUTH0_AUDIENCE")
	clientID := firstEnv("OIDC_CLIENT_ID", "AUTH0_CLIENT_ID")
	if audience == "" || clientID == "" {
		log.Fatal("identity provider not configured: OIDC_AUDIENCE and OIDC_CLIENT_ID (or AUTH0_AUDIENCE and AUTH0_CLIENT_ID) are required")
	}
	base := strings.TrimSuffix(issuer, "/")
	provider := os.Getenv("OIDC_PROVIDER")
	if provider == "" {
		provider = "oidc"
		if strings.Contains(issuer, ".auth0.com") {
			provider = "auth0"
		}
	}
	return oidc.Config{
			Issuer:      issuer,
			JWKSURL:     env("OIDC_JWKS_URL", base+"/.well-known/jwks.json"),
			UserinfoURL: env("OIDC_USERINFO_URL", base+"/userinfo"),
			Audience:    audience,
		},
		httpapi.PublicConfig{Authority: issuer, ClientID: clientID, Audience: audience, Provider: provider}
}

func main() {
	addr := flag.String("addr", env("ADDR", ":8080"), "listen address")
	static := flag.String("static", env("STATIC_DIR", ""), "directory of the built web app to serve (optional: nginx does it in docker)")
	healthcheck := flag.Bool("healthcheck", false, "probe the local server and exit 0 if healthy (for Docker: the image has no curl)")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe(*addr))
	}

	oidcCfg, public := authFromEnv()
	idp, err := oidc.New(oidcCfg)
	if err != nil {
		log.Fatal(err)
	}

	var (
		users     out.UserRepository
		calendars out.CalendarRepository
		events    out.EventRepository
		series    out.SeriesRepository
	)
	if url := os.Getenv("DATABASE_URL"); url != "" {
		maxConns, _ := strconv.Atoi(env("DB_MAX_CONNS", "4"))
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		store, err := postgres.Open(ctx, url, int32(maxConns))
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		defer store.Close()
		users, calendars, events, series = store.Users, store.Calendars, store.Events, store.Series
		log.Print("storage: PostgreSQL")
	} else {
		users, calendars, events, series = memory.NewUsers(), memory.NewCalendars(), memory.NewEvents(), memory.NewSeries()
		log.Print("storage: in-memory (set DATABASE_URL for PostgreSQL; data is lost on restart)")
	}

	svc := app.NewService(users, calendars, events, series, idp, idp)

	mux := http.NewServeMux()
	mux.Handle("/api/", httpapi.New(svc, public))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if *static != "" {
		mux.Handle("/", spa(*static))
	}

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}

	stop, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	go func() {
		log.Printf("listening on %s", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-stop.Done()
	log.Print("shutting down")
	ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	_ = srv.Shutdown(ctx)
}

func probe(addr string) int {
	if strings.HasPrefix(addr, ":") {
		addr = "localhost" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return 1
	}
	return 0
}

// spa serves static files and falls back to index.html for client-side routes.
func spa(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(dir, filepath.Clean("/"+r.URL.Path))); err != nil {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}
