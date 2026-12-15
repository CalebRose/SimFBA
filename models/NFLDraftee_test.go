package models

import (
	"testing"

	"github.com/CalebRose/SimFBA/structs"
)

func TestNFLDrafteeMapPreservesShotgunAndClutch(t *testing.T) {
	for _, shotgunVal := range []int{-1, 0, 1} {
		cp := structs.CollegePlayer{
			PlayerID: 5678,
			TeamID:   7,
			TeamAbbr: "ALAB",
			BasePlayer: structs.BasePlayer{
				FirstName: "Draft",
				LastName:  "QB",
				Position:  "QB",
				Shotgun:   shotgunVal,
				Clutch:    1,
				PrimeAge:  29,
			},
		}
		cp.ID = 88

		var draftee NFLDraftee
		draftee.Map(cp)

		if draftee.Shotgun != shotgunVal {
			t.Errorf("NFLDraftee.Map: Shotgun = %d, want %d", draftee.Shotgun, shotgunVal)
		}
		if draftee.Clutch != cp.Clutch {
			t.Errorf("NFLDraftee.Map: Clutch = %d, want %d", draftee.Clutch, cp.Clutch)
		}
	}
}

