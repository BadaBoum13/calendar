package domain

import (
	"maps"
	"regexp"
	"strings"
)

type Role string

const (
	RoleViewer Role = "viewer"
	RoleEditor Role = "editor"
	RoleOwner  Role = "owner"
)

// Calendar can be shared with other users; each member has a role.
type Calendar struct {
	ID      string
	Name    string
	Members map[string]Role // user ID -> role
	// Colors holds each member's own display color for this calendar (user ID -> "#rrggbb").
	// It is a personal preference: sharing a calendar does not share how you color it.
	Colors map[string]string
}

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func NewCalendar(name, ownerID string) (*Calendar, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	return &Calendar{ID: NewID(), Name: name, Members: map[string]Role{ownerID: RoleOwner}, Colors: map[string]string{}}, nil
}

func (c *Calendar) Clone() *Calendar {
	cp := *c
	cp.Members = maps.Clone(c.Members)
	cp.Colors = maps.Clone(c.Colors)
	return &cp
}

func (c *Calendar) RoleOf(userID string) (Role, bool) {
	r, ok := c.Members[userID]
	return r, ok
}

// SetColor stores the color the given member wants for this calendar ("" resets to the default).
func (c *Calendar) SetColor(userID, color string) error {
	if !c.CanView(userID) {
		return ErrNotFound
	}
	if color == "" {
		delete(c.Colors, userID)
		return nil
	}
	if !colorRe.MatchString(color) {
		return ErrInvalidColor
	}
	if c.Colors == nil {
		c.Colors = map[string]string{}
	}
	c.Colors[userID] = strings.ToLower(color)
	return nil
}

func (c *Calendar) CanView(userID string) bool { _, ok := c.Members[userID]; return ok }

func (c *Calendar) CanEdit(userID string) bool {
	r := c.Members[userID]
	return r == RoleEditor || r == RoleOwner
}

func (c *Calendar) IsOwner(userID string) bool { return c.Members[userID] == RoleOwner }

// Share grants (or changes) a role. The owner role cannot be granted or changed.
func (c *Calendar) Share(userID string, role Role) error {
	if role != RoleViewer && role != RoleEditor {
		return ErrInvalidRole
	}
	if c.IsOwner(userID) {
		return ErrForbidden
	}
	c.Members[userID] = role
	return nil
}

func (c *Calendar) Unshare(userID string) error {
	if c.IsOwner(userID) {
		return ErrForbidden
	}
	if _, ok := c.Members[userID]; !ok {
		return ErrNotFound
	}
	delete(c.Members, userID)
	delete(c.Colors, userID)
	return nil
}
