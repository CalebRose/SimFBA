package managers

import (
	"fmt"
	"strings"
	"time"

	"github.com/CalebRose/SimFBA/dbprovider"
	"gorm.io/gorm"
)

// SchemaMigrationRecord tracks applied schema migrations in the schema_migrations table.
type SchemaMigrationRecord struct {
	ID          string    `gorm:"primaryKey;size:128"`
	Description string    `gorm:"size:255"`
	AppliedAt   time.Time `gorm:"not null"`
}

func (SchemaMigrationRecord) TableName() string {
	return "schema_migrations"
}

// SchemaMigration defines a single versioned, idempotent DB schema migration.
type SchemaMigration struct {
	ID          string
	Description string
	Up          func(db *gorm.DB) error
}

// registeredSchemaMigrations holds all ordered, versioned schema migrations.
// Add new migrations to the end with a unique chronological ID; previously applied
// IDs are recorded in schema_migrations and automatically skipped on future runs.
var registeredSchemaMigrations = []SchemaMigration{
	{
		ID:          "2028_01_base_gameplan_columns",
		Description: "Add 7 new 2028 BaseGameplan columns to college_gameplans, nfl_gameplans, and gameplan record tables",
		Up:          migrate2028BaseGameplanColumns,
	},
	{
		ID:          "2028_02_admin_page_updates_columns",
		Description: "Add allow_pro_day_nominations, is_nominated_for_pro_day, and private_workout columns",
		Up:          migrate2028AdminPageColumns,
	},
	{
		ID:          "2028_03_event_results_table",
		Description: "Ensure event_results table exists for Combine and Pro Day results",
		Up:          migrate2028EventResultsTable,
	},
	{
		ID:          "2028_04_training_camp_tables",
		Description: "Ensure nfl_training_camp_plans, nfl_training_camp_player_drills, and nfl_training_camp_results tables exist",
		Up:          migrate2028TrainingCampTables,
	},
}

// RegisteredSchemaMigrationIDs returns the ordered list of all registered migration IDs.
func RegisteredSchemaMigrationIDs() []string {
	ids := make([]string, len(registeredSchemaMigrations))
	for i, m := range registeredSchemaMigrations {
		ids[i] = m.ID
	}
	return ids
}

func schemaTableExists(db *gorm.DB, tableName string) (bool, error) {
	var count int64
	err := db.Raw(
		`SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`,
		tableName,
	).Scan(&count).Error
	return count > 0, err
}

func schemaColumnExists(db *gorm.DB, tableName, columnName string) (bool, error) {
	var count int64
	err := db.Raw(
		`SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		tableName, columnName,
	).Scan(&count).Error
	return count > 0, err
}

func addColumnIfMissing(db *gorm.DB, tableName, columnName, columnDef string) error {
	existsTable, err := schemaTableExists(db, tableName)
	if err != nil {
		return fmt.Errorf("failed checking table %s: %w", tableName, err)
	}
	if !existsTable {
		return nil
	}

	existsCol, err := schemaColumnExists(db, tableName, columnName)
	if err != nil {
		return fmt.Errorf("failed checking column %s.%s: %w", tableName, columnName, err)
	}
	if existsCol {
		return nil
	}

	ddl := fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", tableName, columnName, columnDef)
	if err := db.Exec(ddl).Error; err != nil {
		return fmt.Errorf("failed adding column %s.%s: %w", tableName, columnName, err)
	}
	return nil
}

func ensureSchemaMigrationsTable(db *gorm.DB) error {
	return db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id VARCHAR(128) NOT NULL,
			description VARCHAR(255) NOT NULL DEFAULT '',
			applied_at DATETIME(3) NOT NULL,
			PRIMARY KEY (id)
		)
	`).Error
}

func loadAppliedMigrationIDs(db *gorm.DB) (map[string]bool, error) {
	exists, err := schemaTableExists(db, "schema_migrations")
	if err != nil {
		return nil, err
	}
	applied := make(map[string]bool)
	if !exists {
		return applied, nil
	}

	var records []SchemaMigrationRecord
	if err := db.Find(&records).Error; err != nil {
		return nil, err
	}
	for _, r := range records {
		applied[r.ID] = true
	}
	return applied, nil
}

// filterPendingMigrations returns (pendingIDs, skippedIDs) for a given set of already-applied IDs.
func filterPendingMigrations(migrations []SchemaMigration, applied map[string]bool) (pending []SchemaMigration, skipped []string) {
	for _, m := range migrations {
		if applied[m.ID] {
			skipped = append(skipped, m.ID)
		} else {
			pending = append(pending, m)
		}
	}
	return pending, skipped
}

// InspectPendingSchemaMigrations checks schema_migrations in read-only mode (no DDL)
// and returns which migrations are pending vs already applied.
func InspectPendingSchemaMigrations(db *gorm.DB) (pendingIDs []string, appliedIDs []string, err error) {
	appliedMap, err := loadAppliedMigrationIDs(db)
	if err != nil {
		return nil, nil, err
	}
	pending, skipped := filterPendingMigrations(registeredSchemaMigrations, appliedMap)
	pendingIDs = make([]string, len(pending))
	for i, m := range pending {
		pendingIDs[i] = m.ID
	}
	return pendingIDs, skipped, nil
}

// RunPendingSchemaMigrations ensures the schema_migrations table exists, detects any
// registered migrations not yet recorded, executes only the new ones (each idempotently),
// and records each applied migration ID.
func RunPendingSchemaMigrations(db *gorm.DB) (appliedIDs []string, skippedIDs []string, err error) {
	if err := ensureSchemaMigrationsTable(db); err != nil {
		return nil, nil, fmt.Errorf("failed ensuring schema_migrations table: %w", err)
	}

	appliedMap, err := loadAppliedMigrationIDs(db)
	if err != nil {
		return nil, nil, fmt.Errorf("failed loading applied schema migrations: %w", err)
	}

	pending, skipped := filterPendingMigrations(registeredSchemaMigrations, appliedMap)
	applied := make([]string, 0, len(pending))

	for _, m := range pending {
		if err := m.Up(db); err != nil {
			return applied, skipped, fmt.Errorf("migration %s failed: %w", m.ID, err)
		}
		record := SchemaMigrationRecord{
			ID:          m.ID,
			Description: m.Description,
			AppliedAt:   time.Now().UTC(),
		}
		if err := db.Create(&record).Error; err != nil {
			return applied, skipped, fmt.Errorf("failed recording migration %s: %w", m.ID, err)
		}
		applied = append(applied, m.ID)
	}

	return applied, skipped, nil
}

// RunPendingSchemaMigrationsAdmin runs or previews pending schema migrations using the active DB instance.
func RunPendingSchemaMigrationsAdmin(dryRun bool) (map[string]interface{}, error) {
	db := dbprovider.GetInstance().GetDB()
	if dryRun {
		pending, skipped, err := InspectPendingSchemaMigrations(db)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{
			"DryRun":         true,
			"Pending":        pending,
			"AlreadyApplied": skipped,
			"Message":        fmt.Sprintf("%d pending migration(s), %d already applied", len(pending), len(skipped)),
		}, nil
	}

	applied, skipped, err := RunPendingSchemaMigrations(db)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"DryRun":  false,
		"Applied": applied,
		"Skipped": skipped,
		"Message": fmt.Sprintf("Applied %d new migration(s), skipped %d already-applied migration(s)", len(applied), len(skipped)),
	}, nil
}

func formatMigrationSummary(verb string, ids []string) string {
	if len(ids) == 0 {
		return fmt.Sprintf("No new migrations to %s", verb)
	}
	return fmt.Sprintf("%s %d migration(s): %s", verb, len(ids), strings.Join(ids, ", "))
}

// -----------------------------------------------------------------------------
// Registered 2028 Schema Migrations
// -----------------------------------------------------------------------------

func migrate2028BaseGameplanColumns(db *gorm.DB) error {
	tables := []string{
		"college_gameplans",
		"nfl_gameplans",
		"college_gameplan_records",
		"nfl_gameplan_records",
	}
	columns := []string{
		"pace",
		"aggressive_fourth_down",
		"aggressive_two_point",
		"play_calling3rd_short",
		"play_calling3rd_long",
		"play_calling4th_short",
		"play_calling4th_long",
	}
	for _, table := range tables {
		for _, col := range columns {
			if err := addColumnIfMissing(db, table, col, "VARCHAR(64) NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrate2028AdminPageColumns(db *gorm.DB) error {
	if err := addColumnIfMissing(db, "timestamps", "allow_pro_day_nominations", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "nfl_draftees", "is_nominated_for_pro_day", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "scouting_profiles", "private_workout", "TINYINT(1) NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	return nil
}

func migrate2028EventResultsTable(db *gorm.DB) error {
	return db.Exec(`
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
		)
	`).Error
}

func migrate2028TrainingCampTables(db *gorm.DB) error {
	if err := db.Exec(`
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
		)
	`).Error; err != nil {
		return err
	}

	if err := db.Exec(`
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
		)
	`).Error; err != nil {
		return err
	}

	return db.Exec(`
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
		)
	`).Error
}
