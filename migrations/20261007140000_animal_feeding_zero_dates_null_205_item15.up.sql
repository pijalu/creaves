-- #205 item 15: repair corrupt legacy feeding-window dates in place.
--
-- Animals fed through the pre-care-plan UI stored their feeding window with
-- a Go zero-time date ('0001-01-01 HH:MM:SS' — year 1 is outside the MySQL
-- DATETIME range, which starts at 1000-01-01). Any later UPDATE of such a
-- row fails with "Error 1292 (22007): Incorrect datetime value" — the
-- outtake crash reported in the ticket.
--
-- The TIME component is live animal-specific care data. The Care Expert
-- converter's legacyFeedingSchedule function derives exact feeding slots from
-- these values, and the legacy day plan reads only Hour()/Minute(). An earlier
-- version of this migration set the columns to NULL; that destroyed the window
-- before conversion and degraded feeding plans to fallback slots.
--
-- Rebase each invalid date independently onto 1970-01-01, preserving its time,
-- a valid companion boundary, and every genuinely NULL boundary. 1970-01-01 is
-- a valid MySQL DATETIME, so outtake/animal UPDATE statements remain writable.
-- Consumers use only the time component, making the date repair behavior-
-- preserving for both Care Expert conversion and legacy feeding views.
--
-- TIMESTAMP(date, time-expr) builds the rebased datetime; MAKETIME extracts
-- the time from the stored '0001-01-01 HH:MM:SS'. Strict mode rejects
-- '0000-00-00' literals, but the stored value reads back fine and
-- HOUR()/MINUTE()/SECOND() extract from it.
UPDATE animals
SET feeding_start = CASE
        WHEN feeding_start IS NOT NULL AND feeding_start < '1000-01-01'
        THEN TIMESTAMP('1970-01-01', MAKETIME(HOUR(feeding_start), MINUTE(feeding_start), SECOND(feeding_start)))
        ELSE feeding_start END,
    feeding_end   = CASE
        WHEN feeding_end IS NOT NULL AND feeding_end < '1000-01-01'
        THEN TIMESTAMP('1970-01-01', MAKETIME(HOUR(feeding_end), MINUTE(feeding_end), SECOND(feeding_end)))
        ELSE feeding_end END
WHERE (feeding_start IS NOT NULL AND feeding_start < '1000-01-01')
   OR (feeding_end   IS NOT NULL AND feeding_end   < '1000-01-01');
