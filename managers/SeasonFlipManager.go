package managers

import (
	"errors"
	"fmt"
	"sync"

	"github.com/CalebRose/SimFBA/dbprovider"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"gorm.io/gorm"
)

var (
	seasonFlipMu            sync.Mutex
	ErrSeasonFlipInProgress = errors.New("season flip is already in progress")
)

type seasonFlipPlan struct {
	runMigrations      bool
	skipMigrations     bool
	runCollege         bool
	skipCollege        bool
	apply5YearCleanup  bool
	runNFL             bool
	skipNFL            bool
	advanceSeason      bool
	plannedStepResults []structs.FlipSeasonStepResult
}

func boolOrDefault(val *bool, fallback bool) bool {
	if val == nil {
		return fallback
	}
	return *val
}

// planSeasonFlip validates all season-flip guardrails and determines the exact ordered steps.
func planSeasonFlip(ts structs.Timestamp, dto structs.FlipSeasonDTO, pendingMigrations, appliedMigrations []string) (seasonFlipPlan, error) {
	if dto.ExpectedCurrentSeason <= 0 {
		return seasonFlipPlan{}, fmt.Errorf("ExpectedCurrentSeason is required (e.g., %d) as a double-flip safety check", ts.Season)
	}
	if ts.Season != dto.ExpectedCurrentSeason {
		return seasonFlipPlan{}, fmt.Errorf("expected current season %d, but database timestamp is at season %d", dto.ExpectedCurrentSeason, ts.Season)
	}

	wantMigrations := boolOrDefault(dto.RunSchemaMigrations, true)
	wantCollege := boolOrDefault(dto.RunCollegeProgression, true)
	wantNFL := boolOrDefault(dto.RunNFLProgression, true)
	wantAdvance := boolOrDefault(dto.AdvanceSeason, true)

	if !wantMigrations && !wantCollege && !wantNFL && !dto.Apply5YearModelCleanup && !wantAdvance {
		return seasonFlipPlan{}, fmt.Errorf("at least one season flip step must be enabled")
	}

	if wantAdvance {
		if !ts.ProgressedCollegePlayers && !wantCollege {
			return seasonFlipPlan{}, fmt.Errorf("cannot advance season before college progressions have run")
		}
		if !ts.ProgressedProfessionalPlayers && !wantNFL {
			return seasonFlipPlan{}, fmt.Errorf("cannot advance season before NFL progressions have run")
		}
	}

	plan := seasonFlipPlan{
		apply5YearCleanup: dto.Apply5YearModelCleanup,
		advanceSeason:     wantAdvance,
	}

	if wantMigrations {
		if len(pendingMigrations) == 0 {
			plan.skipMigrations = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "schema_migrations",
				Status:  "skipped",
				Details: fmt.Sprintf("All %d registered schema migration(s) are already applied", len(appliedMigrations)),
			})
		} else {
			plan.runMigrations = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "schema_migrations",
				Status:  "planned",
				Details: formatMigrationSummary("Apply", pendingMigrations),
			})
		}
	}

	if wantCollege {
		if ts.ProgressedCollegePlayers {
			plan.skipCollege = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "college_progression",
				Status:  "skipped",
				Details: "ProgressedCollegePlayers is already true on Timestamp",
			})
		} else {
			plan.runCollege = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "college_progression",
				Status:  "planned",
				Details: fmt.Sprintf("Reset CFB progression flags, run CFBProgressionMain (progressions, early declarations, NFLDraftee generation, recruit enrollment) for Season %d, and run recruiting/portal cleanup", ts.Season),
			})
		}
	}

	if dto.Apply5YearModelCleanup {
		plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
			Step:    "five_year_model_cleanup",
			Status:  "planned",
			Details: "Clear is_redshirt/is_redshirting on active college_players and delete 'No Redshirt' college_promises",
		})
	}

	if wantNFL {
		if ts.ProgressedProfessionalPlayers {
			plan.skipNFL = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "nfl_progression",
				Status:  "skipped",
				Details: "ProgressedProfessionalPlayers is already true on Timestamp",
			})
		} else {
			plan.runNFL = true
			plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
				Step:    "nfl_progression",
				Status:  "planned",
				Details: fmt.Sprintf("Reset NFL progression flags, run NFLProgressionMain (progressions, retirements, retired contracts) for Season %d, and run free agency cleanup", ts.Season),
			})
		}
	}

	if wantAdvance {
		plan.plannedStepResults = append(plan.plannedStepResults, structs.FlipSeasonStepResult{
			Step:    "advance_season",
			Status:  "planned",
			Details: fmt.Sprintf("Call MoveUpSeason() to enter Season %d Week 0 (Phase 1, Offseason/PreDraft) and run GenerateOffseasonData()", ts.Season+1),
		})
	}

	return plan, nil
}

// FlipSeason safely orchestrates end-of-season progressions, optional 5-year eligibility cleanup,
// and advancing the league timestamp + offseason data into Week 0 of the next season.
func FlipSeason(dto structs.FlipSeasonDTO) (structs.FlipSeasonResponse, error) {
	if !seasonFlipMu.TryLock() {
		return structs.FlipSeasonResponse{}, ErrSeasonFlipInProgress
	}
	defer seasonFlipMu.Unlock()

	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	previousSeason := ts.Season

	var pendingMigrations, appliedMigrations []string
	if boolOrDefault(dto.RunSchemaMigrations, true) {
		var inspectErr error
		pendingMigrations, appliedMigrations, inspectErr = InspectPendingSchemaMigrations(db)
		if inspectErr != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed inspecting schema migrations: %w", inspectErr)
		}
	}

	plan, err := planSeasonFlip(ts, dto, pendingMigrations, appliedMigrations)
	if err != nil {
		return structs.FlipSeasonResponse{}, err
	}

	if dto.DryRun {
		return structs.FlipSeasonResponse{
			DryRun:         true,
			PreviousSeason: previousSeason,
			CurrentSeason:  ts.Season,
			CurrentWeek:    ts.CollegeWeek,
			Phase:          ts.Phase,
			Steps:          plan.plannedStepResults,
			Timestamp:      ts,
		}, nil
	}

	steps := make([]structs.FlipSeasonStepResult, 0, len(plan.plannedStepResults))

	// 0. Pending Schema Migrations (detect and apply only new migrations)
	if plan.skipMigrations {
		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "schema_migrations",
			Status:  "skipped",
			Details: fmt.Sprintf("All %d registered schema migration(s) were already applied", len(appliedMigrations)),
		})
	} else if plan.runMigrations {
		appliedNow, skippedNow, migErr := RunPendingSchemaMigrations(db)
		if migErr != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed running schema migrations: %w", migErr)
		}
		// Refresh timestamp in case a migration added new columns to timestamps
		ts = GetTimestamp()
		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "schema_migrations",
			Status:  "completed",
			Details: fmt.Sprintf("%s (%d already applied)", formatMigrationSummary("Applied", appliedNow), len(skippedNow)),
		})
	}

	// 1. College Progressions, Early Declarations, and NFL Draftee Creation
	if plan.skipCollege {
		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "college_progression",
			Status:  "skipped",
			Details: "ProgressedCollegePlayers was already true",
		})
	} else if plan.runCollege {
		if err := db.Model(&structs.CollegeTeam{}).Where("id > ?", 0).
			Updates(map[string]interface{}{"players_progressed": false, "recruits_added": false}).Error; err != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed to reset college team progression flags: %w", err)
		}
		if err := db.Model(&structs.CollegePlayer{}).Where("id > ?", 0).
			Update("has_progressed", false).Error; err != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed to reset college player progression flags: %w", err)
		}

		CFBProgressionMain()
		ts.ToggleCollegeProgression()
		RecruitingAndTransferPortalCleanUp()
		repository.SaveTimestamp(ts, db)

		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "college_progression",
			Status:  "completed",
			Details: fmt.Sprintf("Completed CFB progressions, early declarations, NFLDraftee creation, and recruiting/portal cleanup for Season %d", previousSeason),
		})
	}

	// 2. Optional 5-Year Eligibility Model Data Cleanup
	if plan.apply5YearCleanup {
		var playersUpdated, promisesDeleted int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&structs.CollegePlayer{}).Where("id > ?", 0).
				Updates(map[string]interface{}{"is_redshirt": false, "is_redshirting": false})
			if res.Error != nil {
				return res.Error
			}
			playersUpdated = res.RowsAffected

			delRes := tx.Unscoped().Where("promise_type = ?", "No Redshirt").Delete(&structs.CollegePromise{})
			if delRes.Error != nil {
				return delRes.Error
			}
			promisesDeleted = delRes.RowsAffected
			return nil
		}); err != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed to apply 5-year model cleanup: %w", err)
		}

		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "five_year_model_cleanup",
			Status:  "completed",
			Details: fmt.Sprintf("Cleared redshirt flags on %d college_players and removed %d 'No Redshirt' promises", playersUpdated, promisesDeleted),
		})
	}

	// 3. NFL Progressions & Retirements
	if plan.skipNFL {
		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "nfl_progression",
			Status:  "skipped",
			Details: "ProgressedProfessionalPlayers was already true",
		})
	} else if plan.runNFL {
		if err := db.Model(&structs.NFLPlayer{}).Where("id > ?", 0).
			Update("has_progressed", false).Error; err != nil {
			return structs.FlipSeasonResponse{}, fmt.Errorf("failed to reset NFL player progression flags: %w", err)
		}

		NFLProgressionMain()
		ts.ToggleProfessionalProgression()
		FreeAgencyCleanUp()
		repository.SaveTimestamp(ts, db)

		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "nfl_progression",
			Status:  "completed",
			Details: fmt.Sprintf("Completed NFL progressions, retirements, and free agency cleanup for Season %d", previousSeason),
		})
	}

	// 4. Advance Timestamp to Week 0 of Next Season & Generate Offseason Data
	if plan.advanceSeason {
		ts.MoveUpSeason()
		repository.SaveTimestamp(ts, db)
		GenerateOffseasonData()
		ts = GetTimestamp()

		steps = append(steps, structs.FlipSeasonStepResult{
			Step:    "advance_season",
			Status:  "completed",
			Details: fmt.Sprintf("Advanced to Season %d Week %d (Phase %d) and generated offseason data", ts.Season, ts.CollegeWeek, ts.Phase),
		})
	}

	return structs.FlipSeasonResponse{
		DryRun:         false,
		PreviousSeason: previousSeason,
		CurrentSeason:  ts.Season,
		CurrentWeek:    ts.CollegeWeek,
		Phase:          ts.Phase,
		Steps:          steps,
		Timestamp:      ts,
	}, nil
}
