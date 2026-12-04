package managers

import (
	"bufio"
	"encoding/csv"
	"errors"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/CalebRose/SimFBA/dbprovider"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/CalebRose/SimFBA/util"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var trainingCampMigrateOnce sync.Once

func ensureTrainingCampTables(db *gorm.DB) {
	trainingCampMigrateOnce.Do(func() {
		_ = db.AutoMigrate(
			&structs.NFLTrainingCampPlan{},
			&structs.NFLTrainingCampPlayerDrill{},
			&structs.NFLTrainingCampResult{},
		)
	})
}

func defaultPositionDrill(position string, archetype string) string {
	switch position {
	case "QB":
		if archetype == "Pocket" || archetype == "Balanced" {
			return "screen"
		}
		return "dropback"
	case "RB":
		if archetype == "Receiving" {
			return "jugs"
		}
		return "gauntlet"
	case "FB":
		if archetype == "Blocking" {
			return "lead"
		}
		return "gauntlet"
	case "TE":
		if archetype == "Blocking" {
			return "arc"
		}
		return "jugs"
	case "WR":
		return "square"
	case "OT", "OG", "C":
		if archetype == "Pass Blocking" {
			return "mirror"
		}
		return "sled"
	case "DT", "DE":
		if archetype == "Pass Rush" {
			return "rip"
		}
		return "shed"
	case "OLB":
		if archetype == "Pass Rush" || archetype == "Run Stopper" {
			return "rip"
		}
		return "runfit"
	case "ILB":
		return "runfit"
	case "CB":
		return "hipturn"
	case "FS", "SS":
		return "centerfield"
	case "K", "P":
		return "accuracy"
	default:
		return "film"
	}
}

// GetNFLTrainingCampData loads a team's training camp plan, per-player drills, and any results for the current NFL season.
func GetNFLTrainingCampData(teamID uint) (structs.NFLTrainingCampPageResponse, error) {
	db := dbprovider.GetInstance().GetDB()
	ensureTrainingCampTables(db)

	ts := GetTimestamp()
	seasonID := uint(ts.NFLSeasonID)
	if seasonID == 0 {
		seasonID = uint(ts.Season)
	}

	var plan structs.NFLTrainingCampPlan
	err := db.Where("team_id = ? AND season_id = ?", teamID, seasonID).First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		plan = structs.NFLTrainingCampPlan{
			TeamID:    teamID,
			SeasonID:  seasonID,
			TeamDrill: "team_pass",
		}
	} else if err != nil {
		return structs.NFLTrainingCampPageResponse{}, err
	}

	var playerDrills []structs.NFLTrainingCampPlayerDrill
	if err := db.Where("team_id = ? AND season_id = ?", teamID, seasonID).Find(&playerDrills).Error; err != nil {
		return structs.NFLTrainingCampPageResponse{}, err
	}

	var results []structs.NFLTrainingCampResult
	if err := db.Where("team_id = ? AND season_id = ?", teamID, seasonID).Find(&results).Error; err != nil {
		return structs.NFLTrainingCampPageResponse{}, err
	}

	var totalSeasonResults int64
	db.Model(&structs.NFLTrainingCampResult{}).Where("season_id = ?", seasonID).Count(&totalSeasonResults)

	return structs.NFLTrainingCampPageResponse{
		TeamID:       teamID,
		SeasonID:     seasonID,
		Phase:        int(ts.Phase),
		IsCampOpen:   ts.RunTrainingCamps(),
		HasRun:       totalSeasonResults > 0,
		Plan:         plan,
		PlayerDrills: playerDrills,
		Results:      results,
	}, nil
}

// SaveNFLTrainingCampPlan saves a team's team drill and per-player position drills for the current season.
func SaveNFLTrainingCampPlan(dto structs.SaveNFLTrainingCampPlanDTO) error {
	db := dbprovider.GetInstance().GetDB()
	ensureTrainingCampTables(db)

	ts := GetTimestamp()
	if !ts.RunTrainingCamps() && !dto.IsAdmin {
		return errors.New("Training Camp submissions are currently closed")
	}

	seasonID := uint(ts.NFLSeasonID)
	if seasonID == 0 {
		seasonID = uint(ts.Season)
	}

	var existingResults int64
	db.Model(&structs.NFLTrainingCampResult{}).Where("season_id = ?", seasonID).Count(&existingResults)
	if existingResults > 0 {
		return errors.New("Training Camp has already run for this season")
	}

	teamDrill := dto.TeamDrill
	if teamDrill != "team_pass" && teamDrill != "team_run" {
		teamDrill = "team_pass"
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var plan structs.NFLTrainingCampPlan
		err := tx.Where("team_id = ? AND season_id = ?", dto.TeamID, seasonID).First(&plan).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			plan = structs.NFLTrainingCampPlan{
				TeamID:      dto.TeamID,
				SeasonID:    seasonID,
				TeamDrill:   teamDrill,
				IsSubmitted: true,
			}
			if err := tx.Create(&plan).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			plan.TeamDrill = teamDrill
			plan.IsSubmitted = true
			if err := tx.Save(&plan).Error; err != nil {
				return err
			}
		}

		for _, pd := range dto.PlayerDrills {
			if pd.NFLPlayerID == 0 {
				continue
			}
			drillRecord := structs.NFLTrainingCampPlayerDrill{
				TeamID:               dto.TeamID,
				SeasonID:             seasonID,
				NFLPlayerID:          pd.NFLPlayerID,
				PositionDrill:        pd.PositionDrill,
				UseSecondaryPosition: pd.UseSecondaryPosition,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "season_id"}, {Name: "nfl_player_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"team_id", "position_drill", "use_secondary_position", "updated_at"}),
			}).Create(&drillRecord).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func RunTrainingCamps(year string) error {
	db := dbprovider.GetInstance().GetDB()
	ensureTrainingCampTables(db)
	ts := GetTimestamp()
	seasonID := uint(ts.NFLSeasonID)
	if seasonID == 0 {
		seasonID = uint(ts.Season)
	}
	season := strconv.Itoa(ts.Season)

	var existingResults int64
	db.Model(&structs.NFLTrainingCampResult{}).Where("season_id = ?", seasonID).Count(&existingResults)
	if existingResults > 0 {
		return errors.New("Training camp has already run for season " + strconv.Itoa(int(seasonID)))
	}

	var plans []structs.NFLTrainingCampPlan
	db.Where("season_id = ?", seasonID).Find(&plans)

	// If no DB plans exist and legacy CSV exists, fall back to CSV mode; otherwise run from DB plans + defaults.
	readPath := "C:\\Users\\ctros\\go\\src\\github.com\\CalebRose\\SimFBA\\data\\" + season + "\\trainingcamp.csv"
	if len(plans) == 0 {
		if _, err := os.Stat(readPath); err == nil {
			return runTrainingCampsFromCSV(db, ts, season, readPath)
		}
	}

	planByTeam := make(map[uint]structs.NFLTrainingCampPlan, len(plans))
	for _, p := range plans {
		planByTeam[p.TeamID] = p
	}

	var playerDrills []structs.NFLTrainingCampPlayerDrill
	db.Where("season_id = ?", seasonID).Find(&playerDrills)
	drillByPlayer := make(map[uint]structs.NFLTrainingCampPlayerDrill, len(playerDrills))
	for _, pd := range playerDrills {
		drillByPlayer[pd.NFLPlayerID] = pd
	}

	teams := GetAllNFLTeams()
	for _, team := range teams {
		teamDrill := "team_pass"
		if plan, ok := planByTeam[team.ID]; ok && (plan.TeamDrill == "team_pass" || plan.TeamDrill == "team_run") {
			teamDrill = plan.TeamDrill
		}

		players := GetNFLPlayersWithContractsByTeamID(strconv.Itoa(int(team.ID)))
		for _, player := range players {
			drillPosition := player.Position
			drillArchetype := player.Archetype
			var positionDrill string

			if pd, ok := drillByPlayer[player.ID]; ok {
				if (pd.UseSecondaryPosition || player.Position == "ATH") && player.PositionTwo != "" {
					drillPosition = player.PositionTwo
					drillArchetype = player.ArchetypeTwo
				}
				positionDrill = pd.PositionDrill
			} else if player.Position == "ATH" && player.PositionTwo != "" {
				drillPosition = player.PositionTwo
				drillArchetype = player.ArchetypeTwo
			}

			if positionDrill == "" {
				positionDrill = defaultPositionDrill(drillPosition, drillArchetype)
			}

			runDrills(player, team.ID, seasonID, drillPosition, drillArchetype, positionDrill, teamDrill, nil, db)
		}
	}

	return nil
}

func runTrainingCampsFromCSV(db *gorm.DB, ts structs.Timestamp, season string, readPath string) error {
	seasonID := uint(ts.NFLSeasonID)
	if seasonID == 0 {
		seasonID = uint(ts.Season)
	}
	writePath := "C:\\Users\\ctros\\go\\src\\github.com\\CalebRose\\SimFBA\\data\\" + season + "\\trainingcamp_results.csv"

	_, err := os.Stat(writePath)
	if err == nil {
		return errors.New("Training camp output CSV already exists for " + season + ". Training camp may have already applied.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("Something weird happened. Training camp output may already exist for " + season + ", but an unrelated error occurred while checking for it: " + err.Error())
	}

	drillSelectionsCSV := util.ReadCSV(readPath)

	drillResultsCSV, err := os.Create(writePath)
	if err != nil {
		return err
	}

	csvWriter := csv.NewWriter(bufio.NewWriter(drillResultsCSV))

	csvWriter.Write([]string{"PlayerID", "Team", "DrillPosition", "Archetype", "FirstName", "LastName", "Age", "PositionDrill", "PositionDrillAttribute", "PositionDrillResult", "TeamDrill", "TeamDrillAttribute",
		"TeamDrillResult", "EventText", "InjuryText", "WeeksOut"})

	defer drillResultsCSV.Close()
	defer csvWriter.Flush()

	for idx, row := range drillSelectionsCSV {
		if idx == 0 {
			continue
		}

		teamId := row[0]
		teamIDUint, _ := strconv.ParseUint(teamId, 10, 64)

		players := GetNFLPlayersWithContractsByTeamID(teamId)

		positionOverrides := getPositionOverrides(strings.ToLower(row[13]))

		for _, player := range players {
			drillPosition := player.Position
			drillArchetype := player.Archetype
			if slices.Contains(positionOverrides, strconv.Itoa(player.PlayerID)) || player.Position == "ATH" {
				drillPosition = player.PositionTwo
				drillArchetype = player.ArchetypeTwo
			}

			positionDrill := getPositionDrill(drillPosition, row, player)
			teamDrill := row[12]

			runDrills(player, uint(teamIDUint), seasonID, drillPosition, drillArchetype, positionDrill, teamDrill, csvWriter, db)
		}
	}
	return nil
}

func runDrills(player structs.NFLPlayer, teamID uint, seasonID uint, drillPosition string, drillArchetype string, positionDrill string, teamDrill string, csvWriter *csv.Writer, db *gorm.DB) {
	positionDrillAttribute := getAttribute(drillPosition, drillArchetype, positionDrill)
	teamDrillAttribute := getAttribute(drillPosition, drillArchetype, teamDrill)

	eventModifier := getEventModifier(player)
	eventText := ""
	if eventModifier != 0 {
		eventText = events[0][eventModifier][rand.IntN(len(events[0][eventModifier]))]
	}

	injuryText, injuryWeeks := checkInjury(player)

	changedAttrs := &structs.CollegePlayerProgressions{
		FootballIQ:      player.FootballIQ,
		Speed:           player.Speed,
		Carrying:        player.Carrying,
		Agility:         player.Agility,
		Catching:        player.Catching,
		RouteRunning:    player.RouteRunning,
		ZoneCoverage:    player.ZoneCoverage,
		ManCoverage:     player.ManCoverage,
		Strength:        player.Strength,
		Tackle:          player.Tackle,
		PassBlock:       player.PassBlock,
		RunBlock:        player.RunBlock,
		PassRush:        player.PassRush,
		RunDefense:      player.RunDefense,
		ThrowPower:      player.ThrowPower,
		ThrowAccuracy:   player.ThrowAccuracy,
		KickAccuracy:    player.KickAccuracy,
		KickPower:       player.KickPower,
		PuntAccuracy:    player.PuntAccuracy,
		PuntPower:       player.PuntPower,
		InjuryText:      injuryText,
		WeeksOfRecovery: injuryWeeks,
	}

	positionDrillResult := getDrillResult(player, eventModifier)
	teamDrillResult := getDrillResult(player, eventModifier)

	applyDrillResult(changedAttrs, positionDrillAttribute, positionDrillResult)
	applyDrillResult(changedAttrs, teamDrillAttribute, teamDrillResult)

	if csvWriter != nil {
		csvWriter.Write([]string{strconv.Itoa(player.PlayerID), player.TeamAbbr, drillPosition, drillArchetype, player.FirstName, player.LastName, strconv.Itoa(int(player.Age)), positionDrill, positionDrillAttribute,
			strconv.Itoa(positionDrillResult), teamDrill, teamDrillAttribute, strconv.Itoa(teamDrillResult), eventText, injuryText,
			strconv.Itoa(injuryWeeks)},
		)
	}

	resultRecord := structs.NFLTrainingCampResult{
		TeamID:                 teamID,
		SeasonID:               seasonID,
		NFLPlayerID:            player.ID,
		PlayerName:             player.FirstName + " " + player.LastName,
		DrillPosition:          drillPosition,
		Archetype:              drillArchetype,
		PositionDrill:          positionDrill,
		PositionDrillAttribute: positionDrillAttribute,
		PositionDrillResult:    positionDrillResult,
		TeamDrill:              teamDrill,
		TeamDrillAttribute:     teamDrillAttribute,
		TeamDrillResult:        teamDrillResult,
		EventText:              eventText,
		InjuryText:             injuryText,
		WeeksOut:               injuryWeeks,
	}
	db.Create(&resultRecord)

	player.ApplyTrainingCampInfo(*changedAttrs)
	player.GetOverall()

	repository.SaveNFLPlayerRecord(player, db)
}

func getPositionOverrides(overrides string) []string {
	if overrides == "" {
		return []string{}
	}
	// Player names should ideally be formatted as FirstnameLastname and spaces in between, so they can be treated as part of the same column of the CSV.
	return strings.Split(overrides, " ")
}

func getPositionDrill(drillPosition string, row []string, player structs.NFLPlayer) string {
	switch drillPosition {
	case "QB":
		return row[1]
	case "RB":
		return row[2]
	case "FB":
		return row[3]
	case "WR":
		return row[4]
	case "TE":
		return row[5]
	case "OT", "OG", "C":
		return row[6]
	case "DT", "DE":
		return row[7]
	case "ILB":
		return row[8]
	case "OLB":
		if player.Archetype == "Pass Rush" {
			return row[7]
		} else {
			return row[8]
		}
	case "CB":
		return row[9]
	case "FS", "SS":
		return row[10]
	case "K", "P":
		return row[11]
	default:
		return "tackle"
	}
}

func getEventModifier(player structs.NFLPlayer) int {
	discipline := float32(player.Discipline)

	negative := (-.6 * discipline) + 60
	positive := (.6 * discipline) + negative

	// Older veterans are more acclimated to the NFL and are less likely to have camp events, positive or negative.
	if player.Age > 27 {
		negative = negative / 4
		positive = positive / 4
	} else if player.Age > 24 {
		negative = negative / 2
		positive = positive / 2
	}

	eventRoll := float32(rand.IntN(100))
	if eventRoll < negative {
		eventSeverity := rand.IntN(100)
		if eventSeverity < 60 {
			return -1
		} else if eventSeverity < 90 {
			return -2
		} else {
			return -3
		}
	} else if eventRoll < positive {
		eventSeverity := rand.IntN(100)
		if eventSeverity < 60 {
			return 1
		} else if eventSeverity < 90 {
			return 2
		} else {
			return 3
		}
	}
	// no event
	return 0
}

// Build global dictionary of events
var events = []map[int][]string{
	{
		3: {"Dominates in drills, consistently outperforming expectations.",
			"Takes the lead in drills, setting the pace for others to follow.",
			"Emerges as an early standout in minicamp reports.",
			"Impresses coaching staff with natural leadership skills during team huddles.",
			"Consistently executes plays at a high level, earning trust from the coaching staff."},
		2: {"Receives praise in team meetings for attention to detail.",
			"Quickly picks up the playbook and shows understanding in practice.",
			"Earns a shout-out in a press conference from the head coach.",
			"Demonstrates unexpected versatility by excelling in an unfamiliar role.",
			"Sets a strong example for fellow rookies with a positive attitude and work ethic."},
		1: {"Impresses position coach with consistent effort.",
			"Completes all conditioning drills without issue.",
			"Makes a solid play during a scrimmage.",
			"Responds well to coaching, quickly implementing feedback.",
			"Consistently shows good sportsmanship and camaraderie with teammates."},
		-1: {"Shows up late to a team meeting.",
			"Struggles with conditioning drills.",
			"Misses a minor assignment in a scrimmage and gets yelled at by a coach over it.",
			"Gets unusually frustrated after losing a rep in individual drills.",
			"Position coaches completly forget his name."},
		-2: {"Blows a key play during a scrimmage in front of the coaching staff.",
			"Gets called out in team meetings for lack of focus.",
			"Struggles with communication and timing on the field.",
			"Repeatedly forgets assignments, slowing down drills for others.",
			"Performs poorly in conditioning, noticeably lagging behind teammates."},
		-3: {"Misses multiple meetings or practices without an excuse, causing a formal warning from the team.",
			"Has an on-field meltdown during a scrimmage, leading to being pulled from practice.",
			"Publicly criticizes coaching decisions during interviews, damaging relationships with the staff.",
			"Consistently fails to execute assignments, prompting questions about future roster status.",
			"Demonstrates reckless behavior off the field, sparking disciplinary actions."},
	},
}

func checkInjury(player structs.NFLPlayer) (string, int) {
	injuryCheck := rand.IntN(1000)
	if injuryCheck < 25 {
		return getInjuryDetails(player)
	}
	return "None", 0
}

func getInjuryDetails(player structs.NFLPlayer) (string, int) {
	injuryRoll := getInjuryRoll()
	weeksOut := 0

	if injuryRoll == 10 {
		weeksOut = rand.IntN(20) + 1
	} else {
		// results in a range from 0-15, spread roughly evenly across injury ratings from 0-100
		injuryModifier := int((100.0 - float32(player.Injury)) / 6.67)
		weeksOut = injuryTimes[injuryRoll][15-injuryModifier]
	}

	severity := getInjurySeverity(weeksOut)

	return getInjuryText(severity), weeksOut
}

func getInjuryRoll() int {
	roll := rand.IntN(1000)

	if roll < 21 {
		return 0
	} else if roll < 83 {
		return 1
	} else if roll < 166 {
		return 2
	} else if roll < 270 {
		return 3
	} else if roll < 416 {
		return 4
	} else if roll < 583 {
		return 5
	} else if roll < 729 {
		return 6
	} else if roll < 833 {
		return 7
	} else if roll < 916 {
		return 8
	} else if roll < 978 {
		return 9
	} else {
		return 10
	}
}

var injuryTimes = [][16]int{
	{15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
	{13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 0, 0},
	{11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 1, 0, 0, 0, 0},
	{9, 8, 7, 6, 5, 4, 3, 2, 1, 1, 0, 0, 0, 0, 0, 0},
	{7, 7, 6, 5, 5, 4, 3, 2, 1, 1, 0, 0, 0, 0, 0, 0},
	{5, 5, 4, 4, 3, 3, 2, 2, 1, 0, 0, 0, 0, 0, 0, 0},
	{6, 6, 5, 4, 4, 3, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0},
	{8, 7, 6, 5, 4, 3, 2, 1, 1, 0, 0, 0, 0, 0, 0, 0},
	{10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 1, 0, 0, 0, 0, 0},
	{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 1, 0, 0, 0},
}

func getInjurySeverity(weeksOut int) string {
	if weeksOut < 3 {
		return "Minor"
	} else if weeksOut < 7 {
		return "Moderate"
	} else if weeksOut < 13 {
		return "Severe"
	} else {
		return "Season Ending"
	}
}

func getInjuryText(severity string) string {
	switch severity {
	case "Minor":
		return minorInjuries[rand.IntN(len(minorInjuries))]
	case "Moderate":
		return moderateInjuries[rand.IntN(len(moderateInjuries))]
	case "Severe":
		return severeInjuries[rand.IntN(len(severeInjuries))]
	case "Season Ending":
		return seasonEndingInjuries[rand.IntN(len(seasonEndingInjuries))]
	}
	return "Unknown Injury"
}

func getDrillResult(player structs.NFLPlayer, eventModifier int) int {
	badDrillThreshold := 5
	neutralDrillThreshold := 15
	okayDrillThreshold := 50
	goodDrillThreshold := 80

	// Older veterans are less likely to have major breakthroughs at camp
	if player.Age > 27 {
		badDrillThreshold = 5
		neutralDrillThreshold = 40
		okayDrillThreshold = 80
		goodDrillThreshold = 95
	}

	result := 0
	drillRoll := rand.IntN(100)
	if drillRoll < badDrillThreshold {
		result = -1
	} else if drillRoll < neutralDrillThreshold {
		result = 0
	} else if drillRoll < okayDrillThreshold {
		result = 1
	} else if drillRoll < goodDrillThreshold {
		result = 2
	} else {
		// great drill result
		result = 3
	}

	return result + eventModifier
}

func applyDrillResult(progression *structs.CollegePlayerProgressions, attribute string, modifier int) {
	m := int8(modifier)
	if attribute == "football_iq" {
		if progression.FootballIQ+m > 99 {
			progression.FootballIQ = 99
		} else {
			progression.FootballIQ += m
		}
	}
	if attribute == "speed" {
		if progression.Speed+m > 99 {
			progression.Speed = 99
		} else {
			progression.Speed += m
		}
	}
	if attribute == "carrying" {
		if progression.Carrying+m > 99 {
			progression.Carrying = 99
		} else {
			progression.Carrying += m
		}
	}
	if attribute == "agility" {
		if progression.Agility+m > 99 {
			progression.Agility = 99
		} else {
			progression.Agility += m
		}
	}
	if attribute == "catching" {
		if progression.Catching+m > 99 {
			progression.Catching = 99
		} else {
			progression.Catching += m
		}
	}
	if attribute == "route_running" {
		if progression.RouteRunning+m > 99 {
			progression.RouteRunning = 99
		} else {
			progression.RouteRunning += m
		}
	}
	if attribute == "zone_coverage" {
		if progression.ZoneCoverage+m > 99 {
			progression.ZoneCoverage = 99
		} else {
			progression.ZoneCoverage += m
		}
	}
	if attribute == "man_coverage" {
		if progression.ManCoverage+m > 99 {
			progression.ManCoverage = 99
		} else {
			progression.ManCoverage += m
		}
	}
	if attribute == "strength" {
		if progression.Strength+m > 99 {
			progression.Strength = 99
		} else {
			progression.Strength += m
		}
	}
	if attribute == "tackle" {
		if progression.Tackle+m > 99 {
			progression.Tackle = 99
		} else {
			progression.Tackle += m
		}
	}
	if attribute == "pass_block" {
		if progression.PassBlock+m > 99 {
			progression.PassBlock = 99
		} else {
			progression.PassBlock += m
		}
	}
	if attribute == "run_block" {
		if progression.RunBlock+m > 99 {
			progression.RunBlock = 99
		} else {
			progression.RunBlock += m
		}
	}
	if attribute == "pass_rush" {
		if progression.PassRush+m > 99 {
			progression.PassRush = 99
		} else {
			progression.PassRush += m
		}
	}
	if attribute == "run_defense" {
		if progression.RunDefense+m > 99 {
			progression.RunDefense = 99
		} else {
			progression.RunDefense += m
		}
	}
	if attribute == "throw_power" {
		if progression.ThrowPower+m > 99 {
			progression.ThrowPower = 99
		} else {
			progression.ThrowPower += m
		}
	}
	if attribute == "throw_accuracy" {
		if progression.ThrowAccuracy+m > 99 {
			progression.ThrowAccuracy = 99
		} else {
			progression.ThrowAccuracy += m
		}
	}
	if attribute == "kick_accuracy" {
		if progression.KickAccuracy+m > 99 {
			progression.KickAccuracy = 99
		} else {
			progression.KickAccuracy += m
		}
	}
	if attribute == "kick_power" {
		if progression.KickPower+m > 99 {
			progression.KickPower = 99
		} else {
			progression.KickPower += m
		}
	}
	if attribute == "punt_accuracy" {
		if progression.PuntAccuracy+m > 99 {
			progression.PuntAccuracy = 99
		} else {
			progression.PuntAccuracy += m
		}
	}
	if attribute == "punt_power" {
		if progression.PuntPower+m > 99 {
			progression.PuntPower = 99
		} else {
			progression.PuntPower += m
		}
	}
}

// Returns which attribute to change
func getAttribute(position string, archetype string, drill string) string {
	if position == "K" {
		switch drill {
		case "accuracy":
			return "kick_accuracy"
		case "power":
			return "kick_power"
		default:
			// for team drills, pick a kicking attribute at random. K/P progressions could use the extra bonus.
			if rand.IntN(2) == 0 {
				return "kick_accuracy"
			} else {
				return "kick_power"
			}
		}
	} else if position == "P" {
		switch drill {
		case "accuracy":
			return "punt_accuracy"
		case "power":
			return "punt_power"
		default:
			// for team drills, pick a punting attribute at random. K/P progressions could use the extra bonus.
			if rand.IntN(2) == 0 {
				return "punt_accuracy"
			} else {
				return "punt_power"
			}
		}
	} else if drill == "speed" {
		return "speed"
	} else if drill == "lift" {
		return "strength"
	} else if drill == "film" {
		return "football_iq"
	} else if drill == "plyometrics" {
		return "agility"
	} else if position == "QB" {
		switch drill {
		case "dropback":
			return "throw_power"
		case "screen":
			return "throw_accuracy"
		case "team_pass":
			if archetype == "Pocket" || archetype == "Balanced" {
				return "throw_power"
			} else {
				return "throw_accuracy"
			}
		default:
			if archetype == "Pocket" || archetype == "Balanced" {
				return "throw_accuracy"
			} else {
				return "throw_power"
			}
		}
	} else if position == "RB" {
		switch drill {
		case "gauntlet":
			return "carrying"
		case "square":
			return "route_running"
		case "blitzpickup":
			return "pass_block"
		case "jugs":
			return "catching"
		case "team_pass":
			switch archetype {
			case "Speed", "Balanced":
				return "catching"
			case "Power":
				return "pass_block"
			default:
				return "route_running"
			}
		default:
			switch archetype {
			case "Power":
				return "strength"
			case "Receiving":
				return "agility"
			default:
				chance := rand.IntN(2)
				if chance == 0 {
					return "strength"
				}
				return "agility"
			}
		}
	} else if position == "FB" {
		switch drill {
		case "gauntlet":
			return "carrying"
		case "square":
			return "route_running"
		case "blitzpickup":
			return "pass_block"
		case "jugs":
			return "catching"
		case "lead":
			return "run_block"
		case "team_pass":
			if archetype == "Blocking" {
				return "pass_block"
			} else {
				return "catching"
			}
		default:
			switch archetype {
			case "Blocking":
				return "run_block"
			case "Rushing":
				return "strength"
			case "Receiving":
				return "agility"
			default:
				chance := rand.IntN(3)
				if chance == 0 {
					return "strength"
				}
				if chance == 1 {
					return "run_block"
				}
				return "agility"
			}
		}
	} else if position == "TE" {
		switch drill {
		case "gauntlet":
			return "carrying"
		case "square":
			return "route_running"
		case "blitzpickup":
			return "pass_block"
		case "jugs":
			return "catching"
		case "arc":
			return "run_block"
		case "team_pass":
			switch archetype {
			case "Blocking":
				return "pass_block"
			case "Vertical Threat":
				return "speed"
			default:
				return "catching"
			}
		default:
			return "run_block"
		}
	} else if position == "WR" {
		switch drill {
		case "gauntlet":
			return "carrying"
		case "square":
			return "route_running"
		case "jugs":
			return "catching"
		case "screenblock":
			return "run_block"
		case "team_pass":
			switch archetype {
			case "Possession", "Red Zone Threat":
				return "catching"
			case "Speed":
				return "speed"
			default:
				return "route_running"
			}
		default:
			return "run_block"
		}
	} else if position == "OT" {
		switch drill {
		case "mirror":
			return "pass_block"
		case "sled":
			return "run_block"
		case "team_pass":
			return "pass_block"
		default:
			return "run_block"
		}
	} else if position == "OG" {
		switch drill {
		case "mirror":
			return "pass_block"
		case "sled":
			return "run_block"
		case "team_pass":
			return "pass_block"
		default:
			return "run_block"
		}
	} else if position == "C" {
		switch drill {
		case "mirror":
			return "pass_block"
		case "sled":
			return "run_block"
		case "team_pass":
			return "pass_block"
		default:
			return "run_block"
		}
	} else if position == "DT" {
		switch drill {
		case "rip":
			return "pass_rush"
		case "shed":
			return "run_defense"
		case "team_pass":
			return "pass_rush"
		default:
			return "run_defense"
		}
	} else if position == "DE" {
		switch drill {
		case "rip":
			return "pass_rush"
		case "shed":
			return "run_defense"
		case "team_pass":
			return "pass_rush"
		default:
			return "run_defense"
		}
	} else if position == "OLB" {
		// EDGE
		if archetype == "Pass Rush" || archetype == "Run Stopper" {
			switch drill {
			case "rip":
				return "pass_rush"
			case "shed":
				return "run_defense"
			case "team_pass":
				return "pass_rush"
			default:
				return "run_defense"
			}
			// Off Ball
		} else {
			switch drill {
			case "runfit":
				return "run_defense"
			case "rushlane":
				return "pass_rush"
			case "zonedrop":
				return "zone_coverage"
			case "hipturn":
				return "man_coverage"
			case "team_pass":
				chance := rand.IntN(2)
				if chance == 0 {
					return "zone_coverage"
				}
				return "man_coverage"
			default:
				return "run_defense"
			}
		}
	} else if position == "ILB" {
		switch drill {
		case "runfit":
			return "run_defense"
		case "rushlane":
			return "pass_rush"
		case "zonedrop":
			return "zone_coverage"
		case "hipturn":
			return "man_coverage"
		case "team_pass":
			chance := rand.IntN(2)
			if chance == 0 {
				return "zone_coverage"
			}
			return "man_coverage"
		default:
			return "run_defense"
		}
	} else if position == "CB" {
		switch drill {
		case "zonedrop":
			return "zone_coverage"
		case "hipturn":
			return "man_coverage"
		case "jugs":
			return "catching"
		case "team_pass":
			switch archetype {
			case "Man Coverage":
				return "man_coverage"
			case "Zone Coverage":
				return "zone_coverage"
			default:
				chance := rand.IntN(2)
				if chance == 0 {
					return "zone_coverage"
				}
				return "man_coverage"
			}
		default:
			return "tackle"
		}
	} else if position == "FS" {
		switch drill {
		case "centerfield":
			return "zone_coverage"
		case "match":
			return "man_coverage"
		case "jugs":
			return "catching"
		case "alley":
			return "run_defense"
		case "handcombat":
			return "pass_rush"
		case "team_pass":
			switch archetype {
			case "Man Coverage":
				return "man_coverage"
			case "Zone Coverage":
				return "zone_coverage"
			default:
				chance := rand.IntN(2)
				if chance == 0 {
					return "zone_coverage"
				}
				return "man_coverage"
			}
		default:
			return "tackle"
		}
	} else if position == "SS" {
		switch drill {
		case "centerfield":
			return "zone_coverage"
		case "match":
			return "man_coverage"
		case "jugs":
			return "catching"
		case "alley":
			return "run_defense"
		case "handcombat":
			return "pass_rush"
		case "team_pass":
			switch archetype {
			case "Man Coverage":
				return "man_coverage"
			case "Zone Coverage":
				return "zone_coverage"
			default:
				chance := rand.IntN(2)
				if chance == 0 {
					return "zone_coverage"
				}
				return "man_coverage"
			}
		default:
			return "tackle"
		}
	}
	return "bad position"
}

var minorInjuries = []string{
	"Illness",
	"Stinger",
	"Strained Biceps",
	"Strained Triceps",
	"Bruised Foot",
	"Sprained Foot",
	"Bruised Hip",
	"Strained Hip",
	"Strained Groin",
	"Strained Calf",
	"Strained Quadriceps",
	"Sprained Wrist",
	"Elbow Tendonitis",
	"Bruised Elbow",
	"Sprained Elbow",
	"Strained Back",
	"Hyperextended Back",
	"Ankle Bruise",
	"Ankle Sprain",
	"Strained Shoulder",
	"Shoulder Tendonitis",
	"Separated Shoulder",
	"Sprained Thumb",
	"Sprained Knee",
	"Concussion",
}

var moderateInjuries = []string{
	"Lacerated Spleen",
	"Fractured Toe",
	"Dislocated Toe",
	"Bruised Toe",
	"Sprained Toe",
	"Turf Toe",
	"Wrist Bruise",
	"Sprained Wrist",
	"Hip Strain",
	"Fractured Ribs",
	"Achilles Tendonitis",
	"Bruised Achilles",
	"Dislocated Elbow",
	"Elbow Tendonitis",
	"Sprained Elbow",
	"Strained Groin",
	"Pulled Groin",
	"Strained Calf",
	"Pulled Calf",
	"Bruised Thumb",
	"Sprained Thumb",
	"Dislocated Thumb",
	"Fractured Thumb",
	"MCL Bruise",
	"PCL Bruise",
	"Patellar Tendon Bruise",
	"Strained Quadriceps",
	"Pulled Quadriceps",
	"Concussion",
	"Strained Biceps",
	"Pulled Biceps",
	"Strained Triceps",
	"Pulled Triceps",
	"Strained Pectoral",
	"Pulled Pectoral",
	"High Ankle Sprain",
	"Bruised Hamstring",
	"Pulled Hamstring",
	"Neck Bruise",
	"Sprained Neck",
	"ACL Bruise",
	"Dislocated Shoulder",
	"Shoulder Tendonitis",
	"Separated Shoulder",
	"Sprained Rotator Cuff",
	"Dislocated Ankle",
	"Dislocated Foot",
	"Sprained Foot",
	"Back Disk Tear",
}

var severeInjuries = []string{
	"Biceps Tear",
	"Triceps Tear",
	"Quadriceps Tear",
	"MCL Bruise",
	"MCL Tendonitis",
	"PCL Bruise",
	"PCL Tendonitis",
	"Patellar Tendon Bruise",
	"Patellar Tendonitis",
	"Knee Meniscus Bruise",
	"Knee Meniscus Tear",
	"Achilles Tendonitis",
	"Hamstring Tendonitis",
	"Fractured Wrist",
	"Fractured Jaw",
	"ACL Bruise",
	"ACL Tendonitis",
	"Calf Tear",
	"Groin Tear",
	"Pulled Pectoral",
	"Pectoral Tear",
	"Fractured Ribs",
	"Sprained Neck",
	"Back Disk Tear",
	"Fractured Ankle",
	"Fractured Foot",
	"Strained Rotator Cuff",
}

var seasonEndingInjuries = []string{
	"Ruptured Hamstring",
	"Patellar Tendon Tear",
	"Knee Meniscus Tear",
	"Fractured Foot",
	"Ruptured Achilles",
	"MCL Tear",
	"PCL Tear",
	"Fractured Hip",
	"Fractured Spine",
	"Fractured Ankle",
	"ACL Tear",
	"Rotator Cuff Tear",
}
