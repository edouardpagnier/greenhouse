-- The language to transcribe the meeting in, or 'default', while it waits for
-- its transcription. NULL otherwise.
ALTER TABLE meetings ADD COLUMN pending TEXT;
