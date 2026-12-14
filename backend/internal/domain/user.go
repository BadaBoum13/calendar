package domain

import (
	"net/mail"
	"strings"
)

// User is a local account linked to an identity of the authentication provider (Auth0).
type User struct {
	ID            string
	Subject       string // identity provider subject, e.g. "auth0|123" or "google-oauth2|456"
	Email         string
	EmailVerified bool
	Name          string
}

func NewUser(subject, email string, emailVerified bool, name string) (*User, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return nil, ErrUnauthenticated
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Address != strings.TrimSpace(email) {
		return nil, ErrInvalidEmail
	}
	email = strings.ToLower(addr.Address)
	if name = strings.TrimSpace(name); name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	return &User{ID: NewID(), Subject: subject, Email: email, EmailVerified: emailVerified, Name: name}, nil
}
