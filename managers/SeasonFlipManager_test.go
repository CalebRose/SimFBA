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
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{}); err == nil {
		t.Fatalf("expected error when ExpectedCurrentSeason is omitted")
	}

	// Mismatched ExpectedCurrentSeason (double-flip protection) fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{ExpectedCurrentSeason: 2026}); err == nil {
		t.Fatalf("expected error when ExpectedCurrentSeason does not match ts.Season")
	}

	// Advancing without college progression fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
		RunCollegeProgression: boolPtr(false),
		RunNFLProgression:     boolPtr(true),
		AdvanceSeason:         boolPtr(true),
	}); err == nil {
		t.Fatalf("expected error when advancing season without college progression")
	}

	// Advancing without NFL progression fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
		RunCollegeProgression: boolPtr(true),
		RunNFLProgression:     boolPtr(false),
		AdvanceSeason:         boolPtr(true),
	}); err == nil {
		t.Fatalf("expected error when advancing season without NFL progression")
	}

	// All steps disabled fails
	if _, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason:  2027,
		RunCollegeProgression:  boolPtr(false),
		RunNFLProgression:      boolPtr(false),
		Apply5YearModelCleanup: false,
		AdvanceSeason:          boolPtr(false),
	}); err == nil {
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

	plan, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason:  2027,
		Apply5YearModelCleanup: true,
	})
	if err != nil {
		t.Fatalf("unexpected error for full flip plan: %v", err)
	}
	if !plan.runCollege || !plan.apply5YearCleanup || !plan.runNFL || !plan.advanceSeason {
		t.Fatalf("expected all 4 steps planned, got %+v", plan)
	}
	if len(plan.plannedStepResults) != 4 {
		t.Fatalf("expected 4 planned steps, got %d", len(plan.plannedStepResults))
	}
	expectedOrder := []string{"college_progression", "five_year_model_cleanup", "nfl_progression", "advance_season"}
	for i, want := range expectedOrder {
		if plan.plannedStepResults[i].Step != want || plan.plannedStepResults[i].Status != "planned" {
			t.Fatalf("step %d: got (%s, %s), want (%s, planned)", i, plan.plannedStepResults[i].Step, plan.plannedStepResults[i].Status, want)
		}
	}

	// Retry after CFB progression already finished skips college progression safely
	ts.ProgressedCollegePlayers = true
	retryPlan, err := planSeasonFlip(ts, structs.FlipSeasonDTO{
		ExpectedCurrentSeason: 2027,
	})
	if err != nil {
		t.Fatalf("unexpected error on retry plan: %v", err)
	}
	if retryPlan.runCollege || !retryPlan.skipCollege || !retryPlan.runNFL || !retryPlan.advanceSeason {
		t.Fatalf("expected college skipped and NFL+advance planned, got %+v", retryPlan)
	}
	if retryPlan.plannedStepResults[0].Step != "college_progression" || retryPlan.plannedStepResults[0].Status != "skipped" {
		t.Fatalf("expected college_progression skipped, got %+v", retryPlan.plannedStepResults[0])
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
