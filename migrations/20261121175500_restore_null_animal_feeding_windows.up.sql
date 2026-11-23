-- Intentionally no-op. Earlier migrations preserve and rebase the original
-- feeding times. A NULL boundary carries no schedule information; inventing
-- 07:00 / 22:00 would overwrite care intent and must never be used as repair.
SELECT 1;
