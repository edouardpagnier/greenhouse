-- Documents that Claude made or presented in a topic's sessions. copy is the
-- file name, under files/<topic-id>/, of a copy kept by Greenhouse ('' for
-- none). A removed file comes back only if it changes.
CREATE TABLE topic_files (
    topic_id    TEXT NOT NULL REFERENCES topics (id),
    path        TEXT NOT NULL,
    kind        TEXT NOT NULL,
    copy        TEXT NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0,
    modified    INTEGER NOT NULL DEFAULT 0,
    added_at    INTEGER NOT NULL,
    removed     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (topic_id, path)
);
