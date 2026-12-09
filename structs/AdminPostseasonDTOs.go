package structs

type CompensatoryDraftPickDTO struct {
	TeamID      uint `json:"TeamID"`
	Season      uint `json:"Season"`
	SeasonID    uint `json:"SeasonID"`
	DraftRound  uint `json:"DraftRound"`
	DraftNumber uint `json:"DraftNumber"`
}

type ForfeitDraftPickDTO struct {
	DraftPickID uint   `json:"DraftPickID"`
	Reason      string `json:"Reason"`
}

type RunCombineDTO struct {
	PlayerIDs []uint `json:"PlayerIDs"`
}

type ProDayNominationDTO struct {
	TeamID    uint   `json:"TeamID"`
	PlayerIDs []uint `json:"PlayerIDs"`
}

type FlipSeasonDTO struct {
	ExpectedCurrentSeason  int   `json:"ExpectedCurrentSeason"`
	RunSchemaMigrations    *bool `json:"RunSchemaMigrations,omitempty"`
	RunCollegeProgression  *bool `json:"RunCollegeProgression,omitempty"`
	RunNFLProgression      *bool `json:"RunNFLProgression,omitempty"`
	Apply5YearModelCleanup bool  `json:"Apply5YearModelCleanup"`
	AdvanceSeason          *bool `json:"AdvanceSeason,omitempty"`
	DryRun                 bool  `json:"DryRun"`
}

type RunMigrationsDTO struct {
	DryRun bool `json:"DryRun"`
}

type FlipSeasonStepResult struct {
	Step    string `json:"Step"`
	Status  string `json:"Status"`
	Details string `json:"Details"`
}

type FlipSeasonResponse struct {
	DryRun         bool                   `json:"DryRun"`
	PreviousSeason int                    `json:"PreviousSeason"`
	CurrentSeason  int                    `json:"CurrentSeason"`
	CurrentWeek    int                    `json:"CurrentWeek"`
	Phase          uint                   `json:"Phase"`
	Steps          []FlipSeasonStepResult `json:"Steps"`
	Timestamp      Timestamp              `json:"Timestamp"`
}
