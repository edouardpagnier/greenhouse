-- Topics are sorted into greenhouses. Existing ones go to a first greenhouse.

CREATE TABLE greenhouses (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    color       TEXT NOT NULL,
    position    INTEGER NOT NULL,
    schedule    TEXT, -- JSON, NULL = the app's reminder settings
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

INSERT INTO greenhouses (id, name, color, position, created_at, updated_at)
VALUES ('00000000-0000-4000-8000-000000000001', 'My greenhouse', 'leaf', 0,
        CAST(strftime('%s', 'now') AS INTEGER) * 1000, CAST(strftime('%s', 'now') AS INTEGER) * 1000);

-- The reference also prevents deleting a greenhouse that still has topics.
ALTER TABLE topics ADD COLUMN greenhouse_id TEXT REFERENCES greenhouses (id);
UPDATE topics SET greenhouse_id = '00000000-0000-4000-8000-000000000001';
CREATE INDEX topics_greenhouse ON topics (greenhouse_id);
