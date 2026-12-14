// Package httpapi exposes the application use cases as a JSON REST API.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
)

const maxBodyBytes = 1 << 20

// PublicConfig is what the single-page app needs to start the OpenID Connect login.
// None of it is secret.
type PublicConfig struct {
	Authority string `json:"authority"` // the issuer URL
	ClientID  string `json:"clientId"`
	Audience  string `json:"audience"`
	Provider  string `json:"provider"` // "auth0" or "oidc": Auth0 needs its own audience and logout parameters
}

type Handler struct {
	svc in.CalendarService
	cfg PublicConfig
	mux *http.ServeMux
}

// New builds the API router. Every route but /api/config needs an access token.
func New(svc in.CalendarService, cfg PublicConfig) http.Handler {
	h := &Handler{svc: svc, cfg: cfg, mux: http.NewServeMux()}
	m := h.mux
	m.HandleFunc("GET /api/config", h.config)
	m.HandleFunc("GET /api/me", h.auth(h.me))

	m.HandleFunc("GET /api/calendars", h.auth(h.listCalendars))
	m.HandleFunc("POST /api/calendars", h.auth(h.createCalendar))
	m.HandleFunc("POST /api/calendars/{id}/members", h.auth(h.share))
	m.HandleFunc("DELETE /api/calendars/{id}/members/{userId}", h.auth(h.unshare))
	m.HandleFunc("PUT /api/calendars/{id}/color", h.auth(h.setColor))

	m.HandleFunc("GET /api/calendars/{id}/events", h.auth(h.listEvents))
	m.HandleFunc("POST /api/calendars/{id}/events", h.auth(h.createEvent))
	m.HandleFunc("PATCH /api/events/{id}", h.auth(h.updateEvent))
	m.HandleFunc("DELETE /api/events/{id}", h.auth(h.deleteEvent))
	m.HandleFunc("POST /api/events/{id}/confirm", h.auth(h.confirm))

	m.HandleFunc("GET /api/calendars/{id}/series", h.auth(h.listSeries))
	m.HandleFunc("POST /api/calendars/{id}/series", h.auth(h.createSeries))
	m.HandleFunc("PATCH /api/series/{id}", h.auth(h.updateSeries))
	m.HandleFunc("DELETE /api/series/{id}", h.auth(h.deleteSeries))
	m.HandleFunc("GET /api/series/{id}/stats", h.auth(h.stats))
	return h.mux
}

// ---- plumbing ----

type authed func(w http.ResponseWriter, r *http.Request, u *domain.User)

func (h *Handler) auth(next authed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			h.fail(w, domain.ErrUnauthenticated)
			return
		}
		u, err := h.svc.Authenticate(r.Context(), token)
		if err != nil {
			h.fail(w, err)
			return
		}
		next(w, r, u)
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrUnauthenticated):
		status = http.StatusUnauthorized
		w.Header().Set("WWW-Authenticate", "Bearer")
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrPendingEvent), errors.Is(err, domain.ErrNotPending), errors.Is(err, domain.ErrAllDayLocked):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrInvalidName), errors.Is(err, domain.ErrInvalidEmail),
		errors.Is(err, domain.ErrInvalidDate), errors.Is(err, domain.ErrInvalidDuration), errors.Is(err, domain.ErrInvalidRecurrence),
		errors.Is(err, domain.ErrInvalidStrategy), errors.Is(err, domain.ErrInvalidRole), errors.Is(err, domain.ErrInvalidColor):
		status = http.StatusBadRequest
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("internal error: %v", err)
		msg = "internal error"
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) config(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, h.cfg)
}

func (h *Handler) me(w http.ResponseWriter, _ *http.Request, u *domain.User) {
	writeJSON(w, http.StatusOK, toUser(u))
}

// ---- calendars ----

func (h *Handler) listCalendars(w http.ResponseWriter, _ *http.Request, u *domain.User) {
	cals, err := h.svc.ListCalendars(u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]calendarDTO, 0, len(cals))
	for _, c := range cals {
		out = append(out, toCalendar(c))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createCalendar(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct{ Name string }
	if !decode(w, r, &b) {
		return
	}
	c, err := h.svc.CreateCalendar(u.ID, b.Name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCalendar(*c))
}

func (h *Handler) share(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct {
		Email string
		Role  domain.Role
	}
	if !decode(w, r, &b) {
		return
	}
	c, err := h.svc.ShareCalendar(u.ID, r.PathValue("id"), b.Email, b.Role)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCalendar(*c))
}

func (h *Handler) setColor(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct{ Color string }
	if !decode(w, r, &b) {
		return
	}
	c, err := h.svc.SetCalendarColor(u.ID, r.PathValue("id"), b.Color)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCalendar(*c))
}

func (h *Handler) unshare(w http.ResponseWriter, r *http.Request, u *domain.User) {
	if err := h.svc.UnshareCalendar(u.ID, r.PathValue("id"), r.PathValue("userId")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- events ----

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request, u *domain.User) {
	from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if err1 != nil || err2 != nil {
		h.fail(w, domain.ErrInvalidDate)
		return
	}
	evs, err := h.svc.ListEvents(u.ID, r.PathValue("id"), from, to)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]eventDTO, 0, len(evs))
	for _, e := range evs {
		out = append(out, toEvent(e.Event, e.Projected))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createEvent(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct {
		Title           string
		Start           time.Time
		DurationSeconds int64
		AllDay          bool
	}
	if !decode(w, r, &b) {
		return
	}
	e, err := h.svc.CreateEvent(u.ID, r.PathValue("id"), b.Title, b.Start, seconds(b.DurationSeconds), b.AllDay)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEvent(*e, false))
}

func (h *Handler) updateEvent(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct {
		Title           *string
		Start           *time.Time
		DurationSeconds *int64
		AllDay          *bool
	}
	if !decode(w, r, &b) {
		return
	}
	p := in.EventPatch{Title: b.Title, Start: b.Start, AllDay: b.AllDay}
	if b.DurationSeconds != nil {
		d := seconds(*b.DurationSeconds)
		p.Duration = &d
	}
	e, err := h.svc.UpdateEvent(u.ID, r.PathValue("id"), p)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toEvent(*e, false))
}

func (h *Handler) deleteEvent(w http.ResponseWriter, r *http.Request, u *domain.User) {
	if err := h.svc.DeleteEvent(u.ID, r.PathValue("id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// confirm body is optional: an empty body (or {}) confirms the event as planned.
func (h *Handler) confirm(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct {
		Start           time.Time
		DurationSeconds int64
	}
	if r.ContentLength != 0 && !decode(w, r, &b) {
		return
	}
	confirmed, next, err := h.svc.ConfirmEvent(u.ID, r.PathValue("id"), b.Start, seconds(b.DurationSeconds))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]eventDTO{"confirmed": toEvent(*confirmed, false), "next": toEvent(*next, false)})
}

// ---- periodic events ----

type seriesBody struct {
	Title           string
	Start           time.Time
	DurationSeconds int64
	AllDay          bool
	Recurrence      recurrenceDTO
	Strategy        domain.Strategy
	Alpha           float64
}

func (h *Handler) listSeries(w http.ResponseWriter, r *http.Request, u *domain.User) {
	list, err := h.svc.ListSeries(u.ID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]seriesDTO, 0, len(list))
	for _, s := range list {
		out = append(out, toSeries(s))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createSeries(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b seriesBody
	if !decode(w, r, &b) {
		return
	}
	s, err := h.svc.CreateSeries(u.ID, r.PathValue("id"), in.SeriesInput{Title: b.Title, Start: b.Start,
		Duration: seconds(b.DurationSeconds), AllDay: b.AllDay,
		Recurrence: domain.Recurrence{Frequency: b.Recurrence.Frequency, Interval: b.Recurrence.Interval},
		Strategy:   b.Strategy, Alpha: b.Alpha})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSeries(s))
}

func (h *Handler) updateSeries(w http.ResponseWriter, r *http.Request, u *domain.User) {
	var b struct {
		Title           *string
		DurationSeconds *int64
		AllDay          *bool
		Recurrence      *recurrenceDTO
		Strategy        *domain.Strategy
		Alpha           *float64
	}
	if !decode(w, r, &b) {
		return
	}
	p := in.SeriesPatch{Title: b.Title, Strategy: b.Strategy, Alpha: b.Alpha, AllDay: b.AllDay}
	if b.DurationSeconds != nil {
		d := seconds(*b.DurationSeconds)
		p.Duration = &d
	}
	if b.Recurrence != nil {
		p.Recurrence = &domain.Recurrence{Frequency: b.Recurrence.Frequency, Interval: b.Recurrence.Interval}
	}
	s, err := h.svc.UpdateSeries(u.ID, r.PathValue("id"), p)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSeries(s))
}

func (h *Handler) deleteSeries(w http.ResponseWriter, r *http.Request, u *domain.User) {
	if err := h.svc.DeleteSeries(u.ID, r.PathValue("id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request, u *domain.User) {
	st, err := h.svc.SeriesStats(u.ID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toStats(st))
}
