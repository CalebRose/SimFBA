package structs

import "gorm.io/gorm"

// NFLTrainingCampPlan stores a team's selected team drill for a given season.
type NFLTrainingCampPlan struct {
	gorm.Model
	TeamID      uint   `gorm:"index:idx_tc_plan_team_season,unique"`
	SeasonID    uint   `gorm:"index:idx_tc_plan_team_season,unique"`
	TeamDrill   string `gorm:"size:64"`
	IsSubmitted bool
}

// NFLTrainingCampPlayerDrill stores an individual player's selected position drill for a given season.
type NFLTrainingCampPlayerDrill struct {
	gorm.Model
	TeamID               uint   `gorm:"index:idx_tc_player_team_season"`
	SeasonID             uint   `gorm:"index:idx_tc_player_team_season;index:idx_tc_player_season_unique,unique"`
	NFLPlayerID          uint   `gorm:"index:idx_tc_player_season_unique,unique"`
	PositionDrill        string `gorm:"size:64"`
	UseSecondaryPosition bool
}

// NFLTrainingCampResult stores the outcome of training camp drills for a player in a given season.
type NFLTrainingCampResult struct {
	gorm.Model
	TeamID                 uint   `gorm:"index:idx_tc_res_team_season"`
	SeasonID               uint   `gorm:"index:idx_tc_res_team_season"`
	NFLPlayerID            uint
	PlayerName             string
	DrillPosition          string
	Archetype              string
	PositionDrill          string
	PositionDrillAttribute string
	PositionDrillResult    int
	TeamDrill              string
	TeamDrillAttribute     string
	TeamDrillResult        int
	EventText              string
	InjuryText             string
	WeeksOut               int
}

// NFLTrainingCampPageResponse is returned to the UI for a team's training camp page.
type NFLTrainingCampPageResponse struct {
	TeamID       uint                         `json:"TeamID"`
	SeasonID     uint                         `json:"SeasonID"`
	Phase        int                          `json:"Phase"`
	IsCampOpen   bool                         `json:"IsCampOpen"`
	HasRun       bool                         `json:"HasRun"`
	Plan         NFLTrainingCampPlan          `json:"Plan"`
	PlayerDrills []NFLTrainingCampPlayerDrill `json:"PlayerDrills"`
	Results      []NFLTrainingCampResult      `json:"Results"`
}

// SaveNFLTrainingCampPlanDTO is the payload submitted by the UI to save a team's drills.
type SaveNFLTrainingCampPlanDTO struct {
	TeamID       uint                         `json:"TeamID"`
	TeamDrill    string                       `json:"TeamDrill"`
	IsAdmin      bool                         `json:"IsAdmin"`
	PlayerDrills []NFLTrainingCampPlayerDrill `json:"PlayerDrills"`
}
