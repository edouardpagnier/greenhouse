-- Cuttings are small tasks inside a topic: a title, maybe a day to do it and a
-- due date, and done or not. The topic takes the urgency of its most urgent one.
CREATE TABLE cuttings (
    id         TEXT PRIMARY KEY,
    topic_id   TEXT NOT NULL REFERENCES topics (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    next_date  TEXT,
    due_date   TEXT,
    done_at    INTEGER,
    created_at INTEGER NOT NULL
);
CREATE INDEX cuttings_topic ON cuttings (topic_id, created_at);
