-- The next time the user works on a topic: a day (YYYY-MM-DD), or its horizon
-- when there is none. planned_at is when they decided.
ALTER TABLE topics ADD COLUMN next_date TEXT;
ALTER TABLE topics ADD COLUMN planned_at INTEGER;
-- Snoozed topics come back on the day they were to wake up.
UPDATE topics SET
    next_date = date(dormant_until / 1000, 'unixepoch', 'localtime'),
    planned_at = updated_at,
    horizon = 'today'
WHERE status = 'active' AND dormant_until > CAST(strftime('%s', 'now') AS INTEGER) * 1000;
