-- Minutes written by Claude from the transcript, as JSON.
ALTER TABLE meetings ADD COLUMN minutes TEXT;
ALTER TABLE meetings ADD COLUMN minutes_pending INTEGER NOT NULL DEFAULT 0;
ALTER TABLE meetings ADD COLUMN minutes_unread INTEGER NOT NULL DEFAULT 0;
