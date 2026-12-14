package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/httpapi"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/memory"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/app"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

type fakeAuth struct{}

func (fakeAuth) Verify(_ context.Context, tok string) (string, error) {
	if tok != "good" {
		return "", domain.ErrUnauthenticated
	}
	return "auth0|1", nil
}
func (fakeAuth) Profile(context.Context, string) (out.Profile, error) {
	return out.Profile{Email: "ann@example.com", EmailVerified: true, Name: "Ann"}, nil
}

func server() http.Handler {
	svc := app.NewService(memory.NewUsers(), memory.NewCalendars(), memory.NewEvents(), memory.NewSeries(), fakeAuth{}, fakeAuth{})
	return httpapi.New(svc, httpapi.PublicConfig{Authority: "https://t.auth0.com/", ClientID: "cid", Audience: "https://api", Provider: "auth0"})
}

func do(h http.Handler, method, path, auth, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestConfigIsPublic(t *testing.T) {
	rec := do(server(), "GET", "/api/config", "", "")
	var cfg httpapi.PublicConfig
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil || cfg.ClientID != "cid" || cfg.Audience != "https://api" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestRoutesRequireAValidBearerToken(t *testing.T) {
	h := server()
	for name, auth := range map[string]string{"none": "", "wrong scheme": "Basic good", "bad token": "Bearer forged", "empty": "Bearer "} {
		rec := do(h, "GET", "/api/calendars", auth, "")
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
	if rec := do(h, "GET", "/api/me", "Bearer good", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ann@example.com") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// the old cookie/password endpoints are gone
	if rec := do(h, "POST", "/api/login", "", `{}`); rec.Code == 200 {
		t.Fatal("login endpoint must not exist any more")
	}
}

func TestCreateEventEndToEnd(t *testing.T) {
	h := server()
	var cals []struct{ ID string }
	_ = json.Unmarshal(do(h, "GET", "/api/calendars", "Bearer good", "").Body.Bytes(), &cals)
	if len(cals) != 1 {
		t.Fatal("first request must provision the account and its calendar")
	}
	body := `{"title":"Dentist","start":"2026-03-02T10:00:00Z","durationSeconds":3600,"allDay":false}`
	if rec := do(h, "POST", "/api/calendars/"+cals[0].ID+"/events", "Bearer good", body); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/calendars/"+cals[0].ID+"/events", "Bearer good", `{"title":"x","bogus":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown fields must be rejected, got %d", rec.Code)
	}
}

func TestSetCalendarColorEndpoint(t *testing.T) {
	h := server()
	var cals []struct {
		ID    string
		Color string
	}
	_ = json.Unmarshal(do(h, "GET", "/api/calendars", "Bearer good", "").Body.Bytes(), &cals)
	if cals[0].Color != "" {
		t.Fatal("no color until the user picks one")
	}
	rec := do(h, "PUT", "/api/calendars/"+cals[0].ID+"/color", "Bearer good", `{"color":"#3b6cf0"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"color":"#3b6cf0"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", "/api/calendars/"+cals[0].ID+"/color", "Bearer good", `{"color":"javascript:alert(1)"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid colors must be refused, got %d", rec.Code)
	}
	if rec := do(h, "PUT", "/api/calendars/"+cals[0].ID+"/color", "", `{"color":"#3b6cf0"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", rec.Code)
	}
}
