package managers

import (
	"encoding/json"
	"testing"

	"github.com/CalebRose/SimFBA/models"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/jinzhu/gorm"
)

func TestDeduplicateUintIDs(t *testing.T) {
	got := deduplicateUintIDs([]uint{0, 10, 20, 10, 0, 30, 20})
	want := []uint{10, 20, 30}
	if len(got) != len(want) {
		t.Fatalf("got len %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("at index %d: got %d, want %d", i, got[i], want[i])
		}
	}
}

func TestUpdateTimestampDTOAllowProDayNominationsOptional(t *testing.T) {
	var omitted structs.UpdateTimestampDTO
	if err := json.Unmarshal([]byte(`{"WeekID":5,"ThursdayGames":true}`), &omitted); err != nil {
		t.Fatalf("unmarshal omitted: %v", err)
	}
	if omitted.AllowProDayNominations != nil {
		t.Fatalf("expected AllowProDayNominations to be nil when omitted, got %v", *omitted.AllowProDayNominations)
	}

	var explicitTrue structs.UpdateTimestampDTO
	if err := json.Unmarshal([]byte(`{"AllowProDayNominations":true}`), &explicitTrue); err != nil {
		t.Fatalf("unmarshal true: %v", err)
	}
	if explicitTrue.AllowProDayNominations == nil || !*explicitTrue.AllowProDayNominations {
		t.Fatalf("expected AllowProDayNominations to be true")
	}

	var explicitFalse structs.UpdateTimestampDTO
	if err := json.Unmarshal([]byte(`{"AllowProDayNominations":false}`), &explicitFalse); err != nil {
		t.Fatalf("unmarshal false: %v", err)
	}
	if explicitFalse.AllowProDayNominations == nil || *explicitFalse.AllowProDayNominations {
		t.Fatalf("expected AllowProDayNominations to be false")
	}
}

func TestLookupDrafteeForEventPrefersPlayerID(t *testing.T) {
	draftees := []models.NFLDraftee{
		{
			Model:    gorm.Model{ID: 101},
			PlayerID: 5001,
			BasePlayer: structs.BasePlayer{
				FirstName: "Jane",
				LastName:  "Doe",
				Position:  "QB",
			},
			College: "MICH",
		},
		{
			Model:    gorm.Model{ID: 5001},
			PlayerID: 9999,
			BasePlayer: structs.BasePlayer{
				FirstName: "Other",
				LastName:  "Player",
				Position:  "WR",
			},
			College: "OHST",
		},
	}

	byID, byPlayerID := buildDrafteeLookupMaps(draftees)

	// EventResults.PlayerID comes from draftee.PlayerID (5001)
	matched := lookupDrafteeForEvent(5001, byID, byPlayerID)
	if matched.FirstName != "Jane" || matched.College != "MICH" {
		t.Fatalf("expected lookup by PlayerID to return Jane (MICH), got %s (%s)", matched.FirstName, matched.College)
	}

	// Fallback to ID when no PlayerID matches
	fallback := lookupDrafteeForEvent(101, byID, byPlayerID)
	if fallback.FirstName != "Jane" {
		t.Fatalf("expected fallback lookup by ID to return Jane, got %s", fallback.FirstName)
	}
}

func TestValidatePrivateWorkoutsAndCompletion(t *testing.T) {
	warRoom := models.NFLWarRoom{
		Model:          gorm.Model{ID: 1},
		TeamID:         12,
		ScoutingPoints: 100,
		SpentPoints:    40,
	}

	p1 := models.ScoutingProfile{Model: gorm.Model{ID: 10}, TeamID: 12, PlayerID: 100}
	p2 := models.ScoutingProfile{Model: gorm.Model{ID: 11}, TeamID: 12, PlayerID: 101}

	cost, err := validatePrivateWorkouts(12, warRoom, []models.ScoutingProfile{p1, p2}, []uint{10, 11})
	if err != nil {
		t.Fatalf("expected valid private workout batch, got error: %v", err)
	}
	if cost != 40 {
		t.Fatalf("expected cost 40, got %d", cost)
	}

	// Completing private workout reveals all attributes & potential
	p1.CompletePrivateWorkout()
	if !p1.IsPrivateWorkoutCompleted() || !p1.PrivateWorkout || p1.ShowCount != 9 || !p1.ShowPotential || !p1.ShowAttribute8 {
		t.Fatalf("CompletePrivateWorkout did not set expected fields: %+v", p1)
	}

	// Re-running on an already completed profile fails
	if _, err := validatePrivateWorkouts(12, warRoom, []models.ScoutingProfile{p1}, []uint{10}); err == nil {
		t.Fatalf("expected error for already-completed profile")
	}

	// Insufficient points fails (60 remaining, 4 * 20 = 80 needed)
	p3 := models.ScoutingProfile{Model: gorm.Model{ID: 12}, TeamID: 12, PlayerID: 102}
	p4 := models.ScoutingProfile{Model: gorm.Model{ID: 13}, TeamID: 12, PlayerID: 103}
	p5 := models.ScoutingProfile{Model: gorm.Model{ID: 14}, TeamID: 12, PlayerID: 104}
	if _, err := validatePrivateWorkouts(12, warRoom, []models.ScoutingProfile{p2, p3, p4, p5}, []uint{11, 12, 13, 14}); err == nil {
		t.Fatalf("expected insufficient points error")
	}

	// More than 5 players fails
	if _, err := validatePrivateWorkouts(12, warRoom, []models.ScoutingProfile{p2}, []uint{1, 2, 3, 4, 5, 6}); err == nil {
		t.Fatalf("expected max players error")
	}

	// Profile belonging to another team fails
	wrongTeam := models.ScoutingProfile{Model: gorm.Model{ID: 15}, TeamID: 99, PlayerID: 105}
	if _, err := validatePrivateWorkouts(12, warRoom, []models.ScoutingProfile{wrongTeam}, []uint{15}); err == nil {
		t.Fatalf("expected wrong team error")
	}
}
