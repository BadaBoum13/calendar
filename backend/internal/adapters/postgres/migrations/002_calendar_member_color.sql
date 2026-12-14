-- each member's personal color for a calendar ('' = default)
ALTER TABLE calendar_members ADD COLUMN color text NOT NULL DEFAULT '';
