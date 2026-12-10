-- A transcript is a JSON list of domain.Segment. NULL until there is one.
ALTER TABLE meetings ADD COLUMN transcript TEXT;
ALTER TABLE meetings ADD COLUMN engine TEXT NOT NULL DEFAULT '';
ALTER TABLE meetings ADD COLUMN language TEXT NOT NULL DEFAULT '';
-- 0 once the audio was deleted.
ALTER TABLE meetings ADD COLUMN has_audio INTEGER NOT NULL DEFAULT 1;
