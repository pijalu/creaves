-- Restore main-branch feeding-list behavior after legacy feeding windows were
-- normalized to NULL. Animals with a configured feeding period use the same
-- 07:00 / 22:00 defaults already displayed by FeedingStartFmt/FeedingEndFmt.
-- The year-2000 date is the valid sentinel used for time-only feeding values.
UPDATE animals
SET feeding_start = COALESCE(feeding_start, '2000-01-01 07:00:00'),
    feeding_end   = COALESCE(feeding_end, '2000-01-01 22:00:00')
WHERE feeding_period > 0
  AND (feeding_start IS NULL OR feeding_end IS NULL);
