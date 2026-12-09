-- Recorded meetings. Their audio is in files, see internal/paths.
CREATE TABLE meetings (
    id           TEXT PRIMARY KEY,
    topic_id     TEXT NOT NULL REFERENCES topics (id),
    mode         TEXT NOT NULL CHECK (mode IN ('call', 'room')),
    status       TEXT NOT NULL CHECK (status IN ('recording', 'recorded')),
    started_at   INTEGER NOT NULL,
    duration_ms  INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX meetings_topic ON meetings (topic_id, started_at);
