CREATE TABLE users (
    id             text PRIMARY KEY,
    auth_subject   text    NOT NULL UNIQUE,
    email          text    NOT NULL,
    email_verified boolean NOT NULL DEFAULT false,
    name           text    NOT NULL
);
CREATE INDEX users_email_idx ON users (lower(email));

CREATE TABLE calendars (
    id   text PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE calendar_members (
    calendar_id text NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES users (id)     ON DELETE CASCADE,
    role        text NOT NULL CHECK (role IN ('viewer', 'editor', 'owner')),
    PRIMARY KEY (calendar_id, user_id)
);
CREATE INDEX calendar_members_user_idx ON calendar_members (user_id);

CREATE TABLE series (
    id               text PRIMARY KEY,
    calendar_id      text NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
    title            text NOT NULL,
    start_at         timestamptz NOT NULL,
    duration_ns      bigint  NOT NULL CHECK (duration_ns > 0),
    all_day          boolean NOT NULL DEFAULT false,
    rec_frequency    text    NOT NULL,
    rec_interval     integer NOT NULL CHECK (rec_interval > 0),
    strategy         text    NOT NULL,
    alpha            double precision NOT NULL,
    pending_event_id text    NOT NULL DEFAULT ''
);
CREATE INDEX series_calendar_idx ON series (calendar_id);

-- confirmed occurrences of a series: planned vs actual
CREATE TABLE series_occurrences (
    series_id           text   NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    event_id            text   NOT NULL,
    planned_start       timestamptz NOT NULL,
    planned_duration_ns bigint NOT NULL,
    actual_start        timestamptz NOT NULL,
    actual_duration_ns  bigint NOT NULL,
    PRIMARY KEY (series_id, event_id)
);

-- series_id has no foreign key on purpose: the pending event is stored before its series.
CREATE TABLE events (
    id          text PRIMARY KEY,
    calendar_id text NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
    title       text NOT NULL,
    start_at    timestamptz NOT NULL,
    duration_ns bigint NOT NULL CHECK (duration_ns > 0),
    status      text NOT NULL CHECK (status IN ('confirmed', 'to_be_confirmed')),
    series_id   text NOT NULL DEFAULT '',
    all_day     boolean NOT NULL DEFAULT false
);
CREATE INDEX events_calendar_start_idx ON events (calendar_id, start_at);
CREATE INDEX events_series_idx ON events (series_id) WHERE series_id <> '';
