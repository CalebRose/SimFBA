package structs

import "testing"

func TestMapFromRecruitPreservesShotgunAndBaseAttributes(t *testing.T) {
	var team CollegeTeam
	team.ID = 7
	team.TeamAbbr = "ALAB"

	for _, shotgunVal := range []int{-1, 0, 1} {
		recruit := Recruit{
			PlayerID: 1234,
			BasePlayer: BasePlayer{
				FirstName:    "Test",
				LastName:     "QB",
				Position:     "QB",
				Archetype:    "Field General",
				Age:          18,
				PrimeAge:     28,
				Shotgun:      shotgunVal,
				Clutch:       2,
				PositionTwo:  "WR",
				ArchetypeTwo: "Speed",
				RelativeID:   99,
				RelativeType: 1,
				Notes:        "Legacy",
				PlayerPreferences: PlayerPreferences{
					ProgramPref: 8,
					CoachPref:   7,
				},
			},
		}
		recruit.ID = 55

		var cp CollegePlayer
		cp.MapFromRecruit(recruit, team)

		if cp.Shotgun != shotgunVal {
			t.Errorf("CollegePlayer.MapFromRecruit: Shotgun = %d, want %d", cp.Shotgun, shotgunVal)
		}
		if cp.Clutch != recruit.Clutch {
			t.Errorf("CollegePlayer.MapFromRecruit: Clutch = %d, want %d", cp.Clutch, recruit.Clutch)
		}
		if cp.PrimeAge != recruit.PrimeAge || cp.PositionTwo != recruit.PositionTwo || cp.ArchetypeTwo != recruit.ArchetypeTwo {
			t.Errorf("CollegePlayer.MapFromRecruit: BasePlayer metadata not preserved")
		}
		if cp.PlayerPreferences.ProgramPref != 8 || cp.PlayerPreferences.CoachPref != 7 {
			t.Errorf("CollegePlayer.MapFromRecruit: PlayerPreferences not preserved")
		}

		var up UnsignedPlayer
		up.MapFromRecruit(recruit)

		if up.Shotgun != shotgunVal {
			t.Errorf("UnsignedPlayer.MapFromRecruit: Shotgun = %d, want %d", up.Shotgun, shotgunVal)
		}
		if up.Clutch != recruit.Clutch {
			t.Errorf("UnsignedPlayer.MapFromRecruit: Clutch = %d, want %d", up.Clutch, recruit.Clutch)
		}
	}
}

