-- =============================================================================
-- Migration Script: Admin Page Updates (Pro Day Nominations & Private Workouts)
-- Run this script once against the SimFBA database before deploying the
-- Admin-Page-Updates changes.
-- =============================================================================

-- 1. Add Pro Day nomination toggle column to timestamps
ALTER TABLE timestamps
    ADD COLUMN allow_pro_day_nominations TINYINT(1) NOT NULL DEFAULT 0;

-- 2. Add Pro Day nomination flag to nfl_draftees
ALTER TABLE nfl_draftees
    ADD COLUMN is_nominated_for_pro_day TINYINT(1) NOT NULL DEFAULT 0;

-- 3. Add Private Workout flag to scouting_profiles
ALTER TABLE scouting_profiles
    ADD COLUMN private_workout TINYINT(1) NOT NULL DEFAULT 0;

-- 4. Verify columns exist
SELECT COLUMN_NAME, TABLE_NAME, DATA_TYPE, COLUMN_DEFAULT
FROM INFORMATION_SCHEMA.COLUMNS
WHERE TABLE_SCHEMA = DATABASE()
  AND (
    (TABLE_NAME = 'timestamps' AND COLUMN_NAME = 'allow_pro_day_nominations')
    OR (TABLE_NAME = 'nfl_draftees' AND COLUMN_NAME = 'is_nominated_for_pro_day')
    OR (TABLE_NAME = 'scouting_profiles' AND COLUMN_NAME = 'private_workout')
  );
