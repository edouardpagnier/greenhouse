-- Timestamps are Unix milliseconds (UTC). Due dates are YYYY-MM-DD calendar days.

CREATE TABLE topics (
    id                      TEXT PRIMARY KEY,
    title                   TEXT NOT NULL,
    notes                   TEXT NOT NULL DEFAULT '',
    horizon                 TEXT NOT NULL CHECK (horizon IN ('today', 'week', 'month', 'someday')),
    due_date                TEXT,
    folder                  TEXT,
    claude_session_id       TEXT,
    claude_session_started  INTEGER NOT NULL DEFAULT 0,
    claude_state            TEXT NOT NULL DEFAULT 'none'
                            CHECK (claude_state IN ('none', 'running', 'done_unread', 'waiting_input', 'idle')),
    last_user_activity_at   INTEGER NOT NULL,
    last_claude_event_at    INTEGER,
    stale_after_minutes     INTEGER CHECK (stale_after_minutes IS NULL OR stale_after_minutes > 0),
    dormant_until           INTEGER,
    status                  TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'harvested', 'purged')),
    harvested_at            INTEGER,
    last_notified_key       TEXT,
    last_notified_at        INTEGER,
    created_at              INTEGER NOT NULL,
    updated_at              INTEGER NOT NULL
);

CREATE INDEX topics_status ON topics (status);

-- Timestamped journal of state changes, for debugging and future stats.
-- Never store prompt or message contents here.
CREATE TABLE events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id    TEXT,
    at          INTEGER NOT NULL,
    kind        TEXT NOT NULL,
    from_state  TEXT,
    to_state    TEXT,
    meta        TEXT
);

CREATE INDEX events_topic_at ON events (topic_id, at);

-- Application settings as JSON values.
CREATE TABLE settings (
    key    TEXT PRIMARY KEY,
    value  TEXT NOT NULL
);
