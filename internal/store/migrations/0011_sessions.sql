-- A topic may have several Claude Code sessions at once, one per tab. The first
-- one keeps the topic's id, so that the session of each topic carries on.
CREATE TABLE sessions (
    id                TEXT PRIMARY KEY,
    topic_id          TEXT NOT NULL REFERENCES topics (id) ON DELETE CASCADE,
    claude_session_id TEXT NOT NULL,
    claude_state      TEXT NOT NULL DEFAULT 'none'
                      CHECK (claude_state IN ('none', 'running', 'done_unread', 'waiting_input', 'idle')),
    created_at        INTEGER NOT NULL
);
CREATE INDEX sessions_topic ON sessions (topic_id, created_at);

INSERT INTO sessions (id, topic_id, claude_session_id, claude_state, created_at)
    SELECT id, id, claude_session_id, claude_state, created_at FROM topics WHERE claude_session_id IS NOT NULL;

ALTER TABLE topics DROP COLUMN claude_session_id;
ALTER TABLE topics DROP COLUMN claude_session_started;
