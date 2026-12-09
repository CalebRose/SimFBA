-- =============================================================================
-- Consolidated 2028 Season Schema Migration (SimFBA)
-- =============================================================================
-- Safe to run BEFORE deploying the 2028-Season-Fixes branch to master:
--   - All column additions use safe defaults and are backwards-compatible with
--     current master.
--   - All DDL operations are idempotent (safe to re-run).
--
-- Note: The post-2027 data cleanup for the 5-Year Eligibility Model
-- (scripts/migrate_5_year_model.sql) is intentionally separate because it clears
-- is_redshirt / is_redshirting and deletes 'No Redshirt' promises once the 2027
-- season concludes (or pass Apply5YearModelCleanup: true to POST /api/admin/season/flip).
-- =============================================================================

DROP PROCEDURE IF EXISTS simfba_add_column_if_missing;

DELIMITER //
CREATE PROCEDURE simfba_add_column_if_missing(
    IN p_table VARCHAR(64),
    IN p_column VARCHAR(64),
    IN p_definition VARCHAR(255)
)
BEGIN
    IF EXISTS (
        SELECT 1
        FROM INFORMATION_SCHEMA.TABLES
        WHERE TABLE_SCHEMA = DATABASE()
          AND TABLE_NAME = p_table
    ) AND NOT EXISTS (
        SELECT 1
        FROM INFORMATION_SCHEMA.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE()
          AND TABLE_NAME = p_table
          AND COLUMN_NAME = p_column
    ) THEN
        SET @ddl = CONCAT('ALTER TABLE `', p_table, '` ADD COLUMN `', p_column, '` ', p_definition);
        PREPARE stmt FROM @ddl;
        EXECUTE stmt;
        DEALLOCATE PREPARE stmt;
    END IF;
END //
DELIMITER ;

-- -----------------------------------------------------------------------------
-- 1. BaseGameplan columns (Engine/Interface 2028 gameplan settings)
--    Exact GORM v2 snake_case names verified via gorm.io/gorm/schema.NamingStrategy
-- -----------------------------------------------------------------------------
-- college_gameplans
CALL simfba_add_column_if_missing('college_gameplans', 'pace', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'aggressive_fourth_down', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'aggressive_two_point', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'play_calling3rd_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'play_calling3rd_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'play_calling4th_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplans', 'play_calling4th_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');

-- nfl_gameplans
CALL simfba_add_column_if_missing('nfl_gameplans', 'pace', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'aggressive_fourth_down', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'aggressive_two_point', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'play_calling3rd_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'play_calling3rd_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'play_calling4th_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplans', 'play_calling4th_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');

-- college_gameplan_records & nfl_gameplan_records (historical snapshots, if present)
CALL simfba_add_column_if_missing('college_gameplan_records', 'pace', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'aggressive_fourth_down', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'aggressive_two_point', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'play_calling3rd_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'play_calling3rd_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'play_calling4th_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('college_gameplan_records', 'play_calling4th_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');

CALL simfba_add_column_if_missing('nfl_gameplan_records', 'pace', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'aggressive_fourth_down', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'aggressive_two_point', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'play_calling3rd_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'play_calling3rd_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'play_calling4th_short', 'VARCHAR(64) NOT NULL DEFAULT ''''');
CALL simfba_add_column_if_missing('nfl_gameplan_records', 'play_calling4th_long', 'VARCHAR(64) NOT NULL DEFAULT ''''');

-- -----------------------------------------------------------------------------
-- 2. Admin Page Updates (Pro Day Nominations & Private Workouts)
-- -----------------------------------------------------------------------------
CALL simfba_add_column_if_missing('timestamps', 'allow_pro_day_nominations', 'TINYINT(1) NOT NULL DEFAULT 0');
CALL simfba_add_column_if_missing('nfl_draftees', 'is_nominated_for_pro_day', 'TINYINT(1) NOT NULL DEFAULT 0');
CALL simfba_add_column_if_missing('scouting_profiles', 'private_workout', 'TINYINT(1) NOT NULL DEFAULT 0');

DROP PROCEDURE IF EXISTS simfba_add_column_if_missing;

-- -----------------------------------------------------------------------------
-- 3. Pre-Draft Event Results table (Combine & Pro Days)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS event_results (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    created_at DATETIME(3) NULL,
    updated_at DATETIME(3) NULL,
    deleted_at DATETIME(3) NULL,
    season_id BIGINT UNSIGNED NULL,
    name LONGTEXT NULL,
    is_combine TINYINT(1) NULL,
    player_id BIGINT UNSIGNED NULL,
    fourty_yard_dash FLOAT NULL,
    shuttle FLOAT NULL,
    three_cone FLOAT NULL,
    vertical_jump TINYINT UNSIGNED NULL,
    broad_jump TINYINT UNSIGNED NULL,
    bench_press TINYINT UNSIGNED NULL,
    wonderlic TINYINT UNSIGNED NULL,
    throwing_accuracy FLOAT NULL,
    throwing_distance FLOAT NULL,
    catching FLOAT NULL,
    route_running FLOAT NULL,
    inside_run FLOAT NULL,
    outside_run FLOAT NULL,
    run_blocking FLOAT NULL,
    pass_blocking FLOAT NULL,
    pass_rush FLOAT NULL,
    run_stop FLOAT NULL,
    lb_coverage FLOAT NULL,
    man_coverage FLOAT NULL,
    zone_coverage FLOAT NULL,
    kickoff FLOAT NULL,
    fieldgoal FLOAT NULL,
    punt_distance FLOAT NULL,
    coffin_punt FLOAT NULL,
    PRIMARY KEY (id),
    INDEX idx_event_results_deleted_at (deleted_at)
);

-- -----------------------------------------------------------------------------
-- 4. NFL Training Camp tables
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS nfl_training_camp_plans (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    created_at DATETIME(3) NULL,
    updated_at DATETIME(3) NULL,
    deleted_at DATETIME(3) NULL,
    team_id BIGINT UNSIGNED NULL,
    season_id BIGINT UNSIGNED NULL,
    team_drill VARCHAR(64) NULL,
    is_submitted TINYINT(1) NULL,
    PRIMARY KEY (id),
    UNIQUE INDEX idx_tc_plan_team_season (team_id, season_id),
    INDEX idx_nfl_training_camp_plans_deleted_at (deleted_at)
);

CREATE TABLE IF NOT EXISTS nfl_training_camp_player_drills (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    created_at DATETIME(3) NULL,
    updated_at DATETIME(3) NULL,
    deleted_at DATETIME(3) NULL,
    team_id BIGINT UNSIGNED NULL,
    season_id BIGINT UNSIGNED NULL,
    nfl_player_id BIGINT UNSIGNED NULL,
    position_drill VARCHAR(64) NULL,
    use_secondary_position TINYINT(1) NULL,
    PRIMARY KEY (id),
    INDEX idx_tc_player_team_season (team_id, season_id),
    UNIQUE INDEX idx_tc_player_season_unique (season_id, nfl_player_id),
    INDEX idx_nfl_training_camp_player_drills_deleted_at (deleted_at)
);

CREATE TABLE IF NOT EXISTS nfl_training_camp_results (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    created_at DATETIME(3) NULL,
    updated_at DATETIME(3) NULL,
    deleted_at DATETIME(3) NULL,
    team_id BIGINT UNSIGNED NULL,
    season_id BIGINT UNSIGNED NULL,
    nfl_player_id BIGINT UNSIGNED NULL,
    player_name LONGTEXT NULL,
    drill_position LONGTEXT NULL,
    archetype LONGTEXT NULL,
    position_drill LONGTEXT NULL,
    position_drill_attribute LONGTEXT NULL,
    position_drill_result BIGINT NULL,
    team_drill LONGTEXT NULL,
    team_drill_attribute LONGTEXT NULL,
    team_drill_result BIGINT NULL,
    event_text LONGTEXT NULL,
    injury_text LONGTEXT NULL,
    weeks_out BIGINT NULL,
    PRIMARY KEY (id),
    INDEX idx_tc_res_team_season (team_id, season_id),
    INDEX idx_nfl_training_camp_results_deleted_at (deleted_at)
);

-- -----------------------------------------------------------------------------
-- 5. Verification queries
-- -----------------------------------------------------------------------------
SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, COLUMN_DEFAULT
FROM INFORMATION_SCHEMA.COLUMNS
WHERE TABLE_SCHEMA = DATABASE()
  AND (
    (TABLE_NAME IN ('college_gameplans', 'nfl_gameplans')
      AND COLUMN_NAME IN (
        'pace', 'aggressive_fourth_down', 'aggressive_two_point',
        'play_calling3rd_short', 'play_calling3rd_long',
        'play_calling4th_short', 'play_calling4th_long'
      ))
    OR (TABLE_NAME = 'timestamps' AND COLUMN_NAME = 'allow_pro_day_nominations')
    OR (TABLE_NAME = 'nfl_draftees' AND COLUMN_NAME = 'is_nominated_for_pro_day')
    OR (TABLE_NAME = 'scouting_profiles' AND COLUMN_NAME = 'private_workout')
  )
ORDER BY TABLE_NAME, COLUMN_NAME;

SELECT TABLE_NAME
FROM INFORMATION_SCHEMA.TABLES
WHERE TABLE_SCHEMA = DATABASE()
  AND TABLE_NAME IN (
    'event_results',
    'nfl_training_camp_plans',
    'nfl_training_camp_player_drills',
    'nfl_training_camp_results'
  )
ORDER BY TABLE_NAME;
