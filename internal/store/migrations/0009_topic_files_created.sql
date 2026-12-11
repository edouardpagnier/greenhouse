-- created when Claude made the file itself: removing it from the topic
-- deletes it.
ALTER TABLE topic_files ADD COLUMN created INTEGER NOT NULL DEFAULT 0;
