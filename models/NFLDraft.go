package models

import (
	"github.com/CalebRose/SimFBA/structs"
	"github.com/jinzhu/gorm"
)

type NFLDraftPageResponse struct {
	WarRoom          NFLWarRoom
	DraftablePlayers []NFLDraftee
	NFLTeams         []structs.NFLTeam
	AllDraftPicks    [7][]structs.NFLDraftPick
	CollegeTeams     []structs.CollegeTeam
}

type NFLWarRoom struct {
	gorm.Model
	TeamID         uint
	Team           string
	ScoutingPoints uint
	SpentPoints    uint
	DraftPicks     []structs.NFLDraftPick `gorm:"foreignKey:TeamID"`
	ScoutProfiles  []ScoutingProfile      `gorm:"foreignKey:TeamID"`
}

func (w *NFLWarRoom) ResetSpentPoints() {
	w.SpentPoints = 0
}

func (w *NFLWarRoom) AddToSpentPoints(points uint) {
	w.SpentPoints += points
}

type ScoutingProfile struct {
	gorm.Model
	PlayerID         uint
	TeamID           uint
	ShowAttribute1   bool
	ShowAttribute2   bool
	ShowAttribute3   bool
	ShowAttribute4   bool
	ShowAttribute5   bool
	ShowAttribute6   bool
	ShowAttribute7   bool
	ShowAttribute8   bool
	ShowPotential    bool
	RemovedFromBoard bool
	ShowCount        uint
	PrivateWorkout   bool
	Draftee          NFLDraftee `gorm:"foreignKey:PlayerID;references:PlayerID"`
}

func (sp *ScoutingProfile) RevealAttribute(attr string) {
	switch attr {
	case "ShowAttribute1":
		sp.ShowAttribute1 = true
	case "ShowAttribute2":
		sp.ShowAttribute2 = true
	case "ShowAttribute3":
		sp.ShowAttribute3 = true
	case "ShowAttribute4":
		sp.ShowAttribute4 = true
	case "ShowAttribute5":
		sp.ShowAttribute5 = true
	case "ShowAttribute6":
		sp.ShowAttribute6 = true
	case "ShowAttribute7":
		sp.ShowAttribute7 = true
	case "ShowAttribute8":
		sp.ShowAttribute8 = true
	case "ShowPotential":
		sp.ShowPotential = true
	}
	sp.ShowCount++
}

func (sp *ScoutingProfile) RemoveFromBoard() {
	sp.RemovedFromBoard = true
}

func (sp *ScoutingProfile) ReplaceOnBoard() {
	sp.RemovedFromBoard = false
}

func (sp *ScoutingProfile) IsPrivateWorkoutCompleted() bool {
	return sp.PrivateWorkout || (sp.ShowAttribute1 &&
		sp.ShowAttribute2 &&
		sp.ShowAttribute3 &&
		sp.ShowAttribute4 &&
		sp.ShowAttribute5 &&
		sp.ShowAttribute6 &&
		sp.ShowAttribute7 &&
		sp.ShowAttribute8 &&
		sp.ShowPotential)
}

func (sp *ScoutingProfile) CompletePrivateWorkout() {
	sp.ShowAttribute1 = true
	sp.ShowAttribute2 = true
	sp.ShowAttribute3 = true
	sp.ShowAttribute4 = true
	sp.ShowAttribute5 = true
	sp.ShowAttribute6 = true
	sp.ShowAttribute7 = true
	sp.ShowAttribute8 = true
	sp.ShowPotential = true
	sp.ShowCount = 9
	sp.PrivateWorkout = true
}

type ScoutingProfileDTO struct {
	PlayerID uint
	TeamID   uint
}

type RevealAttributeDTO struct {
	ScoutProfileID uint
	Attribute      string
	Points         uint
	TeamID         uint
}

type PrivateWorkoutDTO struct {
	TeamID          uint   `json:"TeamID"`
	ScoutProfileIDs []uint `json:"ScoutProfileIDs"`
	PlayerIDs       []uint `json:"PlayerIDs"`
	Points          uint   `json:"Points"`
}

type ScoutingDataResponse struct {
	DrafteeSeasonStats structs.CollegePlayerSeasonStats
	TeamStandings      structs.CollegeStandings
}

type ExportDraftPicksDTO struct {
	DraftPicks []structs.NFLDraftPick
}
