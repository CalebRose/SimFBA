package managers

import (
	"testing"

	"github.com/CalebRose/SimFBA/structs"
	"gorm.io/gorm/schema"
)

func boolPtr(v bool) *bool {
	return &v
}

func TestPlanSeasonFlipGuards(t *testing.T) {
	ts := structs.Timestamp{
		Season:                        2027,
		CollegeSeasonID:               7,
		NFLSeasonID:                   7,
		ProgressedCollegePlayers:      false,
		ProgressedProfessionalPlayers: false,
	}

	// Missing ExpectedCurrentSeason fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{}, nil, nil); err == nil {
		t.Fatalf("expected error when ExpectedCurrentSeason is omitted")
	}

	// Mismatched ExpectedCurrentSeason (double-flip protection) fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{ExpectedCurrentSeason: 2026}, nil, nil); err == nil {
		t.Fatalf("expected error when ExpectedCurrentSeason does not match ts.Season")
	}

	// Advancing without college progression fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
		RunCollegeProgression: boolPtr(false),
		RunNFLProgression:     boolPtr(true),
		AdvanceSeason:         boolPtr(true),
	}, nil, nil); err == nil {
		t.Fatalf("expected error when advancing season without college progression")
	}

	// Advancing without NFL progression fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
		RunCollegeProgression: boolPtr(true),
		RunNFLProgression:     boolPtr(false),
		AdvanceSeason:         boolPtr(true),
	}, nil, nil); err == nil {
		t.Fatalf("expected error when advancing season without NFL progression")
	}

	// All steps disabled fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason:  2027,
		RunSchemaMigrations:    boolPtr(false),
		RunCollegeProgression:  boolPtr(false),
		RunNFLProgression:      boolPtr(false),
		Apply5YearModelCleanup: false,
		AdvanceSeason:          boolPtr(false),
	}, nil, nil); err == nil {
		t.Fatalf("expected error when no season flip steps are enabled")
	}
}

func TestPlanSeasonFlipFullAndRetry(t *testing.T) {
	ts := structs.Timestamp{
		Season:                        2027,
		CollegeSeasonID:               7,
		NFLSeasonID:                   7,
		ProgressedCollegePlayers:      false,
		ProgressedProfessionalPlayers: false,
	}

	pending := []string{"2028_01_base_gameplan_columns", "2028_02_admin_page_updates_columns"}
	plan, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason:  2027,
		Apply5YearModelCleanup: true,
	}, pending, nil)
	if err != nil {
		t.Fatalf("unexpected error for full flip plan: %v", err)
	}
	if !plan.runMigrations || !plan.runCollege || !plan.apply5YearCleanup || !plan.runNFL || !plan.advanceSeason {
		t.Fatalf("expected all 5 steps planned, got %+v", plan)
	}
	if len(plan.plannedStepResults) != 5 {
		t.Fatalf("expected 5 planned steps, got %d", len(plan.plannedStepResults))
	}
	expectedOrder := []string{
		"schema_migrations",
		"college_progression",
		"five_year_model_cleanup",
		"nfl_progression",
		"advance_season",
	}
	for i, want := range expectedOrder {
		if plan.plannedStepResults[i].Step != want || plan.plannedStepResults[i].Status != "planned" {
			t.Fatalf("step %d: got (%s, %s), want (%s, planned)", i, plan.plannedStepResults[i].Step, plan.plannedStepResults[i].Status, want)
		}
	}

	// Retry after migrations + CFB progression already finished skips both safely
	ts.ProgressedCollegePlayers = true
	retryPlan, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
	}, nil, pending)
	if err != nil {
		t.Fatalf("unexpected error on retry plan: %v", err)
	}
	if retryPlan.runMigrations || !retryPlan.skipMigrations || retryPlan.runCollege || !retryPlan.skipCollege || !retryPlan.runNFL || !retryPlan.advanceSeason {
		t.Fatalf("expected migrations+college skipped and NFL+advance planned, got %+v", retryPlan)
	}
	if retryPlan.plannedStepResults[0].Step != "schema_migrations" || retryPlan.plannedStepResults[0].Status != "skipped" {
		t.Fatalf("expected schema_migrations skipped, got %+v", retryPlan.plannedStepResults[0])
	}
	if retryPlan.plannedStepResults[1].Step != "college_progression" || retryPlan.plannedStepResults[1].Status != "skipped" {
		t.Fatalf("expected college_progression skipped, got %+v", retryPlan.plannedStepResults[1])
	}
}

func TestFilterPendingMigrationsAndRegistry(t *testing.T) {
	ids := RegisteredSchemaMigrationIDs()
	if len(ids) == 0 {
		t.Fatalf("expected registered schema migrations to be non-empty")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" {
			t.Fatalf("found empty migration ID")
		}
		if seen[id] {
			t.Fatalf("duplicate migration ID registered: %s", id)
		}
		seen[id] = true
	}

	applied := map[string]bool{
		ids[0]: true,
		ids[1]: true,
	}
	pending, skipped := filterPendingMigrations(registeredSchemaMigrations, applied)
	if len(skipped) != 2 {
		t.Fatalf("expected 2 skipped migrations, got %d (%v)", len(skipped), skipped)
	}
	if len(pending) != len(ids)-2 {
		t.Fatalf("expected %d pending migrations, got %d", len(ids)-2, len(pending))
	}
	if pending[0].ID != ids[2] {
		t.Fatalf("expected first pending migration to be %s, got %s", ids[2], pending[0].ID)
	}
}

func Test2028MigrationGORMColumnNamesMatch(t *testing.T) {
	ns := schema.NamingStrategy{}
	cases := map[string]string{
		"Pace":                   "pace",
		"AggressiveFourthDown":   "aggressive_fourth_down",
		"AggressiveTwoPoint":     "aggressive_two_point",
		"PlayCalling3rdShort":    "play_calling3rd_short",
		"PlayCalling3rdLong":     "play_calling3rd_long",
		"PlayCalling4thShort":    "play_calling4th_short",
		"PlayCalling4thLong":     "play_calling4th_long",
		"AllowProDayNominations": "allow_pro_day_nominations",
		"IsNominatedForProDay":   "is_nominated_for_pro_day",
		"PrivateWorkout":         "private_workout",
	}
	for field, wantCol := range cases {
		if got := ns.ColumnName("", field); got != wantCol {
			t.Fatalf("GORM column name for %s = %q, want %q", field, got, wantCol)
		}
	}
}
