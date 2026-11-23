-- #205 item 15: repair corrupt legacy feeding-window dates in place.
--
-- Animals fed through the pre-care-plan UI stored their feeding window with
-- a Go zero-time date ('0001-01-01 HH:MM:SS' — year 1 is outside the MySQL
-- DATETIME range, which starts at 1000-01-01). Any later UPDATE of such a
-- row fails with "Error 1292 (22007): Incorrect datetime value" — the
-- outtake crash reported in the ticket.
--
-- The time-of-day is live animal-specific care data. Rebase each invalid
-- date independently onto the valid year-2000 sentinel without changing its
-- time, a valid companion boundary, or a genuinely NULL boundary.
--
-- Range comparison (< '1000-01-01') instead of a zero-date literal: strict
-- mode rejects '0000-00-00' as a value on NO_ZERO_DATE servers.
UPDATE animals
SET feeding_start = CONCAT('2000-01-01 ', TIME(feeding_start))
WHERE feeding_start IS NOT NULL
  AND feeding_start < '1000-01-01';

UPDATE animals
SET feeding_end = CONCAT('2000-01-01 ', TIME(feeding_end))
WHERE feeding_end IS NOT NULL
  AND feeding_end < '1000-01-01';
