package managers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CalebRose/SimFBA/dbprovider"
	fbsvc "github.com/CalebRose/SimFBA/firebase"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"gorm.io/gorm"
)

func GetAllCollegeGameplans() []structs.CollegeGameplan {
	db := dbprovider.GetInstance().GetDB()

	gameplans := []structs.CollegeGameplan{}

	db.Find(&gameplans)

	return gameplans
}

func GetCollegeGameplanMap() map[uint]structs.CollegeGameplan {
	gMap := make(map[uint]structs.CollegeGameplan)

	gameplans := GetAllCollegeGameplans()

	for _, g := range gameplans {
		gMap[g.ID] = g
	}

	return gMap
}

func GetAllNFLGameplans() []structs.NFLGameplan {
	db := dbprovider.GetInstance().GetDB()

	gameplans := []structs.NFLGameplan{}

	db.Find(&gameplans)

	return gameplans
}

func UpdateGameplanPenalties() {
	db := dbprovider.GetInstance().GetDB()

	collegeGPs := GetAllCollegeGameplans()

	for _, gp := range collegeGPs {
		gp.LowerPenalty()
		repository.SaveCFBGameplanRecord(gp, db)

	}

	nflGPs := GetAllNFLGameplans()

	for _, gp := range nflGPs {
		gp.LowerPenalty()
		repository.SaveNFLGameplanRecord(gp, db)
	}
}

func GetGameplanDataByTeamID(teamID string) structs.GamePlanResponse {
	gamePlan := GetGameplanByTeamID(teamID)

	depthChart := GetDepthchartByTeamID(teamID)

	ts := GetTimestamp()
	seasonID := strconv.Itoa(ts.CollegeSeasonID)
	opponentID := ""
	games := GetCollegeGamesByTeamIdAndSeasonId(teamID, seasonID, ts.CFBSpringGames)
	for _, g := range games {
		if g.GameComplete {
			continue
		}
		homeTeamID := strconv.Itoa(g.HomeTeamID)
		awayTeamID := strconv.Itoa(g.AwayTeamID)
		if homeTeamID == teamID {
			opponentID = awayTeamID
		} else {
			opponentID = homeTeamID
		}
		break
	}
	opponentRoster := structs.CollegeTeamDepthChart{}
	oppDepthChartPlayers := []structs.CollegePlayer{}
	oppScheme := "None"
	if opponentID != "" {
		opponentStats := GetHistoricalTeamStats(opponentID, seasonID)
		lastGameIdx := len(opponentStats) - 1
		if lastGameIdx > -1 {
			oppScheme = opponentStats[lastGameIdx].OffensiveScheme
		} else {
			oppGamePlan := GetGameplanByTeamID(opponentID)
			oppScheme = oppGamePlan.OffensiveScheme
		}
		opponentRoster = GetDepthchartByTeamID(opponentID)
		for _, p := range opponentRoster.DepthChartPlayers {
			if p.Position != "WR" && p.Position != "TE" && p.Position != "RB" && p.Position != "FB" {
				continue
			}
			oppDepthChartPlayers = append(oppDepthChartPlayers, p.CollegePlayer)
		}
	}

	return structs.GamePlanResponse{
		CollegeGP:         gamePlan,
		CollegeDC:         depthChart,
		OpponentScheme:    oppScheme,
		CollegeOppPlayers: oppDepthChartPlayers,
	}
}

func GetGameplanByTeamID(teamID string) structs.CollegeGameplan {
	db := dbprovider.GetInstance().GetDB()

	var gamePlan structs.CollegeGameplan

	err := db.Where("id = ?", teamID).Find(&gamePlan).Error
	if err != nil {
		fmt.Println(err)
		return structs.CollegeGameplan{}
	}

	return gamePlan
}

func GetNFLGameplanDataByTeamID(teamID string) structs.GamePlanResponse {
	ts := GetTimestamp()
	seasonID := strconv.Itoa(ts.NFLSeasonID)
	gamePlan := GetNFLGameplanByTeamID(teamID)
	depthChart := GetNFLDepthchartByTeamID(teamID)
	nflGames := GetNFLGamesByTeamIdAndSeasonId(teamID, seasonID)
	opponentID := ""
	for _, g := range nflGames {
		if g.GameComplete {
			continue
		}
		homeTeamID := strconv.Itoa(g.HomeTeamID)
		awayTeamID := strconv.Itoa(g.AwayTeamID)
		if homeTeamID == teamID {
			opponentID = awayTeamID
		} else {
			opponentID = homeTeamID
		}
		break
	}

	oppDepthChartPlayers := []structs.NFLPlayer{}
	opponentRoster := structs.NFLDepthChart{}
	oppScheme := "None"
	if opponentID != "" {
		opponentStats := GetNFLHistoricalTeamStats(opponentID, seasonID)
		lastGameIdx := len(opponentStats) - 1
		if lastGameIdx > -1 {
			oppScheme = opponentStats[lastGameIdx].OffensiveScheme
		} else {
			oppGamePlan := GetNFLGameplanByTeamID(opponentID)
			oppScheme = oppGamePlan.OffensiveScheme
		}

		opponentRoster = GetNFLDepthchartByTeamID(opponentID)
		for _, p := range opponentRoster.DepthChartPlayers {
			if p.Position != "WR" && p.Position != "TE" && p.Position != "RB" && p.Position != "FB" {
				continue
			}
			oppDepthChartPlayers = append(oppDepthChartPlayers, p.NFLPlayer)
		}
	}

	return structs.GamePlanResponse{
		NFLGP:          gamePlan,
		NFLDC:          depthChart,
		OpponentScheme: oppScheme,
		NFLOppPlayers:  oppDepthChartPlayers,
	}
}

func GetNFLGameplanByTeamID(teamID string) structs.NFLGameplan {
	db := dbprovider.GetInstance().GetDB()

	var gp structs.NFLGameplan

	err := db.Where("id = ?", teamID).Find(&gp).Error
	if err != nil {
		fmt.Println(err)
		return structs.NFLGameplan{}
	}

	return gp
}

func GetGameplanByGameplanID(gameplanID string) structs.CollegeGameplan {
	db := dbprovider.GetInstance().GetDB()

	var gamePlan structs.CollegeGameplan

	err := db.Where("id = ?", gameplanID).Find(&gamePlan).Error
	if err != nil {
		fmt.Println(err)
		log.Fatalln("Gameplan does not exist for team.")
	}
	return gamePlan
}

func GetAllCollegeDepthcharts() []structs.CollegeTeamDepthChart {
	db := dbprovider.GetInstance().GetDB()

	var depthChart []structs.CollegeTeamDepthChart

	// Preload Depth Chart Positions
	err := db.Preload("DepthChartPlayers.CollegePlayer").Find(&depthChart).Error
	if err != nil {
		fmt.Println(err)
		log.Fatalln("Depthchart does not exist for team.")
	}
	return depthChart
}

func GetDepthchartByTeamID(teamID string) structs.CollegeTeamDepthChart {
	db := dbprovider.GetInstance().GetDB()

	var depthChart structs.CollegeTeamDepthChart

	// Preload Depth Chart Positions
	err := db.Preload("DepthChartPlayers.CollegePlayer").Where("team_id = ?", teamID).Find(&depthChart).Error
	if err != nil {
		fmt.Println(err)
		log.Fatalln("Depthchart does not exist for team.")
	}
	return depthChart
}

func GetAllNFLDepthcharts() []structs.NFLDepthChart {
	db := dbprovider.GetInstance().GetDB()

	var depthChart []structs.NFLDepthChart

	// Preload Depth Chart Positions
	err := db.Preload("DepthChartPlayers.NFLPlayer").Find(&depthChart).Error
	if err != nil {
		fmt.Println(err)
		log.Fatalln("Depthchart does not exist for team.")
	}
	return depthChart
}

func GetNFLDepthchartByTeamID(teamID string) structs.NFLDepthChart {
	db := dbprovider.GetInstance().GetDB()

	var depthChart structs.NFLDepthChart

	// Preload Depth Chart Positions
	err := db.Preload("DepthChartPlayers.NFLPlayer").Where("team_id = ?", teamID).Find(&depthChart).Error
	if err != nil {
		fmt.Println(err)
		log.Fatalln("Depthchart does not exist for team.")
	}
	return depthChart
}

func GetDepthChartPositionPlayersByDepthchartID(depthChartID string) []structs.CollegeDepthChartPosition {
	db := dbprovider.GetInstance().GetDB()

	var positionPlayers []structs.CollegeDepthChartPosition

	err := db.Where("depth_chart_id = ?", depthChartID).Find(&positionPlayers).Error
	if err != nil {
		fmt.Println(err)
		panic("Depth Chart does not exist for this ID")
	}

	return positionPlayers
}

func GetNFLDepthChartPositionsByDepthchartID(depthChartID string) []structs.NFLDepthChartPosition {
	db := dbprovider.GetInstance().GetDB()

	var positionPlayers []structs.NFLDepthChartPosition

	err := db.Where("depth_chart_id = ?", depthChartID).Find(&positionPlayers).Error
	if err != nil {
		fmt.Println(err)
		panic("Depth Chart does not exist for this ID")
	}

	return positionPlayers
}

func UpdateGameplan(updateGameplanDto structs.UpdateGameplanDTO) {
	db := dbprovider.GetInstance().GetDB()

	gameplanID := updateGameplanDto.GameplanID
	defaultOffensiveSchemes := GetOffensiveDefaultSchemes()

	currentGameplan := GetGameplanByGameplanID(gameplanID)
	currentGameplan.UpdateCollegeGameplan(updateGameplanDto.UpdatedGameplan)
	defaultFormations := defaultOffensiveSchemes[currentGameplan.OffensiveScheme]
	currentGameplan.UpdateFormations(defaultFormations)
	repository.SaveCFBGameplanRecord(currentGameplan, db)

	team := GetTeamByTeamID(strconv.Itoa(currentGameplan.TeamID))
	if team.Coach != "" && team.Coach != "AI" {
		ctx := context.Background()
		if err := RewardAchievement(ctx, team.Coach, 277); err != nil {
			log.Printf("RequestsManager: failed to award saved gameplan achievement: %v", err)
		}
	}

}

func UpdateNFLGameplan(updateGameplanDto structs.UpdateGameplanDTO) {
	db := dbprovider.GetInstance().GetDB()

	gameplanID := updateGameplanDto.GameplanID
	defaultOffensiveSchemes := GetOffensiveDefaultSchemes()
	currentGameplan := GetNFLGameplanByTeamID(gameplanID)
	UpdatedGameplan := updateGameplanDto.UpdatedNFLGameplan
	currentGameplan.UpdateNFLGameplan(UpdatedGameplan)
	defaultFormations := defaultOffensiveSchemes[currentGameplan.OffensiveScheme]
	currentGameplan.UpdateFormations(defaultFormations)
	repository.SaveNFLGameplanRecord(currentGameplan, db)
}

func UpdateDepthChart(updateDepthchartDTO structs.UpdateDepthChartDTO) {

	depthChartID := strconv.Itoa(updateDepthchartDTO.DepthChartID)
	depthChartPlayers := GetDepthChartPositionPlayersByDepthchartID(depthChartID)

	updatedPlayers := updateDepthchartDTO.UpdatedPlayerPositions
	updateCounter := 0

	fmt.Println(len(depthChartPlayers))
	fmt.Println(len(updatedPlayers))
	db := dbprovider.GetInstance().GetDB()

	for i := 0; i < len(depthChartPlayers); i++ {
		player := depthChartPlayers[i]

		updatedPlayer := GetPlayerFromDClist(player.ID, updatedPlayers)

		if player.ID == updatedPlayer.ID &&
			player.PlayerID == updatedPlayer.PlayerID &&
			player.OriginalPosition == updatedPlayer.OriginalPosition {
			continue
		}

		player.UpdateDepthChartPosition(updatedPlayer)

		updateCounter++

		if updateCounter == len(updatedPlayers) {
			break
		}
		db.Save(&player)
	}
}

func UpdateNFLDepthChart(updateDepthchartDTO structs.UpdateNFLDepthChartDTO) {

	depthChartID := strconv.Itoa(updateDepthchartDTO.DepthChartID)
	depthChartPlayers := GetNFLDepthChartPositionsByDepthchartID(depthChartID)

	updatedPlayers := updateDepthchartDTO.UpdatedPlayerPositions
	updateCounter := 0

	db := dbprovider.GetInstance().GetDB()

	for i := 0; i < len(depthChartPlayers); i++ {
		player := depthChartPlayers[i]

		updatedPlayer := GetPlayerFromNFLDClist(player.ID, updatedPlayers)

		if player.ID == updatedPlayer.ID &&
			uint(player.PlayerID) == updatedPlayer.PlayerID &&
			player.OriginalPosition == updatedPlayer.OriginalPosition {
			continue
		}

		player.UpdateDepthChartPosition(updatedPlayer)

		updateCounter++

		if updateCounter == len(updatedPlayers) {
			break
		}
		db.Save(&player)
	}
}

func GetPlayerFromDClist(id uint, updatedPlayers []structs.CollegeDepthChartPosition) structs.CollegeDepthChartPosition {
	var player structs.CollegeDepthChartPosition

	for i := 0; i < len(updatedPlayers); i++ {
		if updatedPlayers[i].ID == id {
			player = updatedPlayers[i]
			break
		}
	}

	return player
}

func GetPlayerFromNFLDClist(id uint, updatedPlayers []structs.NFLDepthChartPosition) structs.NFLDepthChartPosition {
	var player structs.NFLDepthChartPosition

	for i := 0; i < len(updatedPlayers); i++ {
		if updatedPlayers[i].ID == id {
			player = updatedPlayers[i]
			break
		}
	}

	return player
}

func CheckAllUserDepthChartsForInjuredPlayers() {
	db := dbprovider.GetInstance().GetDB()
	var teams []structs.CollegeTeam
	if err := db.Find(&teams).Error; err != nil {
		log.Printf("GameplanManager: cannot check user depth charts: %v", err)
		return
	}
	ts := GetTimestamp()

	for _, team := range teams {
		if len(team.Coach) == 0 || team.Coach == "AI" {
			continue
		}
		teamID := strconv.Itoa(int(team.ID))

		var depthchartPositions []structs.CollegeDepthChartPosition
		if err := db.Where("depth_chart_id = ?", team.ID).Find(&depthchartPositions).Error; err != nil {
			log.Printf("GameplanManager: cannot check depth chart for team %d: %v", team.ID, err)
			continue
		}
		players, err := loadCollegeDepthChartPlayers(db, depthchartPositions)
		if err != nil {
			log.Printf("GameplanManager: cannot check depth chart players for team %d: %v", team.ID, err)
			continue
		}
		issues := collegeDepthChartIssues(team.ID, depthchartPositions, players)
		if len(issues) == 0 {
			continue
		}
		message := fmt.Sprintf("%s (team %d, coach %s) has an invalid depth chart:\n%s", team.TeamName, team.ID, team.Coach, strings.Join(issues, "\n"))
		log.Printf("GameplanManager: %s", message)
		reportBrokenDepthChart("cfb", team.ID, message, ts)
		ReAlignCollegeDepthChart(db, teamID, GetGameplanByTeamID(teamID))
	}
}

func loadCollegeDepthChartPlayers(db *gorm.DB, positions []structs.CollegeDepthChartPosition) ([]structs.CollegePlayer, error) {
	ids := make([]int, 0, len(positions))
	for _, position := range positions {
		if position.PlayerID > 0 {
			ids = append(ids, position.PlayerID)
		}
	}
	var players []structs.CollegePlayer
	if len(ids) != 0 {
		if err := db.Where("id IN ?", ids).Find(&players).Error; err != nil {
			return nil, err
		}
	}
	return players, nil
}

func collegeDepthChartIssues(teamID uint, positions []structs.CollegeDepthChartPosition, players []structs.CollegePlayer) []string {
	playersByID := make(map[int]structs.CollegePlayer, len(players))
	for _, player := range players {
		if player.DeletedAt == nil {
			playersByID[int(player.ID)] = player
		}
	}
	var issues []string
	for _, position := range positions {
		slot := position.Position + position.PositionLevel
		if position.PlayerID == 0 {
			if position.PositionLevel == "1" || position.PositionLevel == "2" {
				issues = append(issues, fmt.Sprintf("%s: empty depth chart slot", slot))
			}
			continue
		}
		player, found := playersByID[position.PlayerID]
		if !found {
			name := strings.TrimSpace(position.FirstName + " " + position.LastName)
			issues = append(issues, fmt.Sprintf("%s: %s (player %d) is missing from player records", slot, name, position.PlayerID))
			continue
		}
		name := fmt.Sprintf("%s %s (player %d)", player.FirstName, player.LastName, player.ID)
		if player.IsInjured {
			issues = append(issues, fmt.Sprintf("%s: %s is injured (%d weeks of recovery)", slot, name, player.WeeksOfRecovery))
		}
		if player.IsRedshirting {
			issues = append(issues, fmt.Sprintf("%s: %s is redshirting", slot, name))
		}
		if player.TeamID != int(teamID) || player.HasGraduated {
			issues = append(issues, fmt.Sprintf("%s: %s is not on the active team roster", slot, name))
		}
	}
	sort.Strings(issues)
	return issues
}

func loadNFLDepthChartPlayers(db *gorm.DB, positions []structs.NFLDepthChartPosition) ([]structs.NFLPlayer, error) {
	ids := make([]uint, 0, len(positions))
	for _, position := range positions {
		if position.PlayerID > 0 {
			ids = append(ids, position.PlayerID)
		}
	}
	var players []structs.NFLPlayer
	if len(ids) != 0 {
		if err := db.Where("id IN ?", ids).Find(&players).Error; err != nil {
			return nil, err
		}
	}
	return players, nil
}

func nflDepthChartIssues(teamID uint, positions []structs.NFLDepthChartPosition, players []structs.NFLPlayer) []string {
	playersByID := make(map[uint]structs.NFLPlayer, len(players))
	for _, player := range players {
		if player.DeletedAt == nil {
			playersByID[player.ID] = player
		}
	}
	var issues []string
	for _, position := range positions {
		slot := position.Position + position.PositionLevel
		if position.PlayerID == 0 {
			if position.PositionLevel == "1" || position.PositionLevel == "2" {
				issues = append(issues, fmt.Sprintf("%s: empty depth chart slot", slot))
			}
			continue
		}
		player, found := playersByID[position.PlayerID]
		if !found {
			name := strings.TrimSpace(position.FirstName + " " + position.LastName)
			issues = append(issues, fmt.Sprintf("%s: %s (player %d) is missing from player records", slot, name, position.PlayerID))
			continue
		}
		name := fmt.Sprintf("%s %s (player %d)", player.FirstName, player.LastName, player.ID)
		if player.IsInjured {
			issues = append(issues, fmt.Sprintf("%s: %s is injured (%d weeks of recovery)", slot, name, player.WeeksOfRecovery))
		}
		if player.IsPracticeSquad {
			issues = append(issues, fmt.Sprintf("%s: %s is on the practice squad", slot, name))
		}
		if player.TeamID != int(teamID) {
			issues = append(issues, fmt.Sprintf("%s: %s is not on the team roster", slot, name))
		}
	}
	sort.Strings(issues)
	return issues
}

func reportBrokenDepthChart(league string, teamID uint, message string, ts structs.Timestamp) {
	if ts.ID == 0 {
		log.Printf("GameplanManager: cannot report broken depth chart for team %d: timestamp unavailable", teamID)
		return
	}
	report, err := fbsvc.BrokenGameplanReport(league, teamID, message, ts)
	if err != nil {
		log.Printf("GameplanManager: cannot report broken depth chart for team %d: %v", teamID, err)
		return
	}
	hash := sha256.Sum256([]byte(message))
	id := fmt.Sprintf("broken-gameplan-%s-%d-%d-%d-%x", league, teamID, report.WeekID, report.Phase, hash)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := fbsvc.CreateAdminReport(ctx, id, report); err != nil {
		log.Printf("GameplanManager: failed to create broken depth chart report for team %d: %v", teamID, err)
	}
}

func MassUpdateGameplanSchemes(off, def string) {
	db := dbprovider.GetInstance().GetDB()
	teams := GetAllCollegeTeams()
	offensiveSchemes := GetOffensiveDefaultSchemes()
	defensiveSchemes := GetDefensiveDefaultSchemes()
	for _, team := range teams {
		teamID := strconv.Itoa(int(team.ID))
		gp := GetGameplanByTeamID(teamID)
		gp.UpdateSchemes(off, def)
		// offe := GetTestOffensiveSchemesByTeamID(id)
		// defe := GetTestDefensiveSchemesByTeamID(id)
		// Map Default Scheme for offense & defense
		offFormations := offensiveSchemes[off]
		defFormations := defensiveSchemes[def][off]

		dto := structs.CollegeGameplan{
			TeamID: int(team.ID),
			BaseGameplan: structs.BaseGameplan{
				OffensiveScheme:    off,
				DefensiveScheme:    def,
				OffensiveFormation: offFormations,
				DefensiveFormation: defFormations,
				BlitzSafeties:      gp.BlitzSafeties,
				BlitzCorners:       gp.BlitzCorners,
				LinebackerCoverage: gp.LinebackerCoverage,
				MaximumFGDistance:  gp.MaximumFGDistance,
				GoFor4AndShort:     gp.GoFor4AndShort,
				GoFor4AndLong:      gp.GoFor4AndLong,
				DefaultOffense:     gp.DefaultOffense,
				DefaultDefense:     gp.DefaultDefense,
				PrimaryHB:          75,
				PitchFocus:         50,
				DiveFocus:          50,
			},
		}

		gp.UpdateCollegeGameplan(dto)

		// Autosort Depth Chart
		ReAlignCollegeDepthChart(db, teamID, gp)

		repository.SaveCFBGameplanRecord(gp, db)
	}
}

// UpdateCollegeAIDepthCharts
func UpdateCollegeAIDepthCharts() {
	db := dbprovider.GetInstance().GetDB()
	teams := GetAllCollegeTeams()
	for _, team := range teams {
		if len(team.Coach) > 0 && team.Coach != "AI" {
			continue
		}

		teamID := strconv.Itoa(int(team.ID))
		gp := GetGameplanByTeamID(teamID)
		ReAlignCollegeDepthChart(db, teamID, gp)
	}

	ts := GetTimestamp()
	ts.ToggleAIDepthCharts()
	repository.SaveTimestamp(ts, db)
}

func ReAlignCollegeDepthChart(db *gorm.DB, teamID string, gp structs.CollegeGameplan) {
	roster := GetAllCollegePlayersByTeamIdWithoutRedshirts(teamID)
	dcPositions := GetDepthChartPositionPlayersByDepthchartID(teamID)
	sort.Sort(structs.ByOverall(roster))
	positionMap := make(map[string][]structs.DepthChartPositionDTO)
	starterMap := make(map[uint]bool)
	backupMap := make(map[uint]bool)
	stuMap := make(map[uint]bool)
	offScheme := gp.OffensiveScheme
	defScheme := gp.DefensiveScheme
	isLT := true
	isLG := true
	isLE := true
	isLOLB := true

	goodFits := GetFitsByScheme(offScheme, false)
	badFits := GetFitsByScheme(defScheme, false)
	bonus := 5
	// Allocate the Position Map
	for _, cp := range roster {
		if cp.IsInjured || cp.IsRedshirting || cp.DeletedAt != nil {
			continue
		}
		pos := cp.Position
		arch := cp.Archetype
		player := arch + " " + pos
		isGoodFit := CheckPlayerFits(player, goodFits)
		isBadFit := CheckPlayerFits(player, badFits)

		// Add to QB List
		if pos == "QB" || pos == "RB" || pos == "FB" || pos == "ATH" {
			score := 0
			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			if pos == "QB" {
				score += 75
			} else if pos == "ATH" && (arch == "Triple-Threat" || arch == "Field General") {
				score += 50
			}
			// score += ((cp.ThrowAccuracy + cp.ThrowPower) / 2)
			score += int(cp.Overall)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["QB"] = append(positionMap["QB"], dcpObj)
		}
		// Add to RB List
		if pos == "RB" || pos == "FB" || pos == "WR" || pos == "TE" || pos == "ATH" {
			score := 0
			if pos == "RB" {
				score += 100
			} else if pos == "FB" {
				score += 25
			} else if pos == "ATH" && (arch == "Wingback" || arch == "Soccer Player" || arch == "Triple-Threat") {
				score += 50
			}
			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += ((int(cp.Speed) + int(cp.Agility) + int(cp.Strength) + int(cp.Carrying)) / 4)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["RB"] = append(positionMap["RB"], dcpObj)
		}

		// Add to FB List
		if pos == "FB" || pos == "TE" || pos == "RB" || pos == "ATH" {
			score := 0
			if pos == "FB" {
				score += 100
			} else if pos == "ATH" && (arch == "Wingback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			score += ((int(cp.Strength) + int(cp.Carrying) + int(cp.PassBlock) + int(cp.RunBlock)) / 4)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["FB"] = append(positionMap["FB"], dcpObj)
		}

		// Add to TE List
		if pos == "FB" || pos == "TE" || pos == "ATH" {
			score := 0
			if pos == "TE" {
				score += 100
			} else if pos == "ATH" && (arch == "Slotback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) + int(float64(cp.RunBlock)*0.125) + int(float64(cp.PassBlock)*0.125) + int(float64(cp.Catching)*0.125) + int(float64(cp.Strength)*0.125)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["TE"] = append(positionMap["TE"], dcpObj)
		}
		// Add to WR List
		if pos == "WR" || pos == "TE" || pos == "RB" || pos == "ATH" {
			score := 0
			if pos == "WR" {
				score += 100
			} else if pos == "ATH" && (arch == "Wingback" || arch == "Slotback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.4) +
				int(float64(cp.Speed)*0.12) +
				int(float64(cp.Agility)*0.12) +
				int(float64(cp.Catching)*0.12) +
				int(float64(cp.Strength)*0.12) +
				int(float64(cp.RouteRunning)*0.12)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["WR"] = append(positionMap["WR"], dcpObj)
		}
		// Add to LT and RT List
		if pos == "OT" || pos == "OG" || pos == "C" || pos == "ATH" {
			score := 0
			if pos == "OT" {
				score += 100
			} else if pos == "OG" {
				score += 25
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			if isLT {
				positionMap["LT"] = append(positionMap["LT"], dcpObj)
			} else {
				positionMap["RT"] = append(positionMap["RT"], dcpObj)
			}
			isLT = !isLT
		}
		// Add to LG and RG List
		if pos == "OT" || pos == "OG" || pos == "C" || pos == "ATH" {
			score := 0
			if pos == "OG" {
				score += 100
			} else if pos == "C" {
				score += 25
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)
			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			if isLG {
				positionMap["LG"] = append(positionMap["LG"], dcpObj)
			} else {
				positionMap["RG"] = append(positionMap["RG"], dcpObj)
			}
			isLG = !isLG
		}
		// Add to C List
		if pos == "OT" || pos == "OG" || pos == "C" || pos == "ATH" {
			score := 0
			if pos == "C" {
				score += 100
			} else if pos == "OG" {
				score += 15
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)
			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["C"] = append(positionMap["C"], dcpObj)
		}

		// Add to LE List
		if pos == "DE" || pos == "DT" || pos == "OLB" || pos == "ATH" {
			score := 0
			if pos == "DE" {
				score += 100
			} else if pos == "OLB" {
				score += 25
			} else if pos == "DT" {
				score += 3
			} else if pos == "ATH" && (arch == "Lineman" || arch == "Strongside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.05) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.PassRush)*0.75) +
				int(float64(cp.RunDefense)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			if isLE {
				positionMap["LE"] = append(positionMap["LE"], dcpObj)
			} else {
				positionMap["RE"] = append(positionMap["RE"], dcpObj)
			}
			isLE = !isLE
		}

		// Add to DT list
		if pos == "DE" || pos == "DT" || pos == "OLB" || pos == "ATH" {
			score := 0
			if pos == "DT" {
				score += 100
			} else if pos == "DE" {
				score += 25
			} else if pos == "OLB" {
				score += 12
			} else if pos == "ATH" && (arch == "Lineman" || arch == "Strongside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.05) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.PassRush)*0.75) +
				int(float64(cp.RunDefense)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["DT"] = append(positionMap["DT"], dcpObj)
		}

		// Add to OLB list
		if pos == "OLB" || pos == "DE" || pos == "ILB" || pos == "SS" || pos == "FS" || pos == "ATH" {
			score := 0
			if pos == "OLB" {
				score += 100
			} else if pos == "DE" {
				score += 10
			} else if pos == "ILB" {
				score += 25
			} else if pos == "SS" {
				score += 3
			} else if pos == "ATH" && (arch == "Weakside" || arch == "Strongside" || arch == "Bandit") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.6) +
				int(float64(cp.Strength)*0.025) +
				int(float64(cp.Tackle)*0.055) +
				int(float64(cp.PassRush)*0.0755) +
				int(float64(cp.RunDefense)*0.0755) +
				int(float64(cp.ManCoverage)*0.075) +
				int(float64(cp.ZoneCoverage)*0.075) +
				int(float64(cp.Agility)*0.025)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			if isLOLB {
				positionMap["LOLB"] = append(positionMap["LOLB"], dcpObj)
			} else {
				positionMap["ROLB"] = append(positionMap["ROLB"], dcpObj)
			}
			isLOLB = !isLOLB
		}

		// Add to ILB list
		if pos == "OLB" || pos == "DE" || pos == "ILB" || pos == "SS" || pos == "FS" || pos == "ATH" {
			score := 0
			if pos == "ILB" {
				score += 100
			} else if pos == "OLB" {
				score += 25
			} else if pos == "SS" {
				score += 8
			} else if pos == "DE" {
				score += 3
			} else if pos == "ATH" && (arch == "Weakside" || arch == "Bandit" || arch == "Field General") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.6) +
				int(float64(cp.Strength)*0.025) +
				int(float64(cp.Tackle)*0.055) +
				int(float64(cp.PassRush)*0.0755) +
				int(float64(cp.RunDefense)*0.0755) +
				int(float64(cp.ManCoverage)*0.075) +
				int(float64(cp.ZoneCoverage)*0.075) +
				int(float64(cp.Agility)*0.025)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["MLB"] = append(positionMap["MLB"], dcpObj)
		}

		// Add to CB List
		if pos == "CB" || pos == "FS" || pos == "SS" || pos == "ATH" {
			score := 0
			if pos == "CB" {
				score += 100
			} else if pos == "FS" {
				score += 10
			} else if pos == "SS" {
				score += 8
			} else if pos == "ATH" && (arch == "Triple-Threat" || arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["CB"] = append(positionMap["CB"], dcpObj)
		}

		// Add to FS list
		if pos == "CB" || pos == "FS" || pos == "SS" || pos == "ATH" {
			score := 0
			if pos == "FS" {
				score += 100
			} else if pos == "CB" {
				score += 25
			} else if pos == "SS" {
				score += 12
			} else if pos == "ATH" && (arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["FS"] = append(positionMap["FS"], dcpObj)
		}

		// Add to SS list
		if pos == "CB" || pos == "FS" || pos == "SS" || pos == "ATH" {
			score := 0
			if pos == "SS" {
				score += 100
			} else if pos == "FS" {
				score += 25
			} else if pos == "CB" {
				score += 12
			} else if pos == "ATH" && (arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["SS"] = append(positionMap["SS"], dcpObj)
		}

		// Add to P list
		if pos == "K" || pos == "P" || pos == "QB" || pos == "ATH" {
			score := 0
			if pos == "P" {
				score += 100
			} else if pos == "K" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(cp.PuntAccuracy) + int(cp.PuntPower)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["P"] = append(positionMap["P"], dcpObj)
		}

		// Add to K list (Field Goal)
		if pos == "K" || pos == "P" || pos == "QB" || pos == "ATH" {
			score := 0
			if pos == "K" {
				score += 100
			} else if pos == "P" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			score += int(cp.KickAccuracy) + int(cp.KickPower)
			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["K"] = append(positionMap["K"], dcpObj)
		}

		// FG List
		if pos == "K" || pos == "P" || pos == "QB" || pos == "ATH" {
			score := 0
			if pos == "K" {
				score += 100
			} else if pos == "P" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(cp.KickAccuracy) + int(cp.KickPower)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["FG"] = append(positionMap["FG"], dcpObj)
		}

		// PR
		if pos == "WR" || pos == "RB" || pos == "FS" || pos == "SS" || pos == "CB" || pos == "ATH" {
			score := 0
			if pos == "ATH" && arch == "Return Specialist" {
				score += 50
			} else if pos == "WR" || pos == "RB" {
				score += 25
			}
			score += int(cp.Agility)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["PR"] = append(positionMap["PR"], dcpObj)
		}

		// KR
		if pos == "WR" || pos == "RB" || pos == "FS" || pos == "SS" || pos == "CB" || pos == "ATH" {
			score := 0
			if pos == "ATH" && arch == "Return Specialist" {
				score += 50
			} else if pos == "WR" || pos == "RB" {
				score += 25
			}
			score += int(cp.Speed)

			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["KR"] = append(positionMap["KR"], dcpObj)
		}

		// STU
		if pos == "FB" || pos == "TE" || pos == "ILB" || pos == "OLB" || pos == "RB" || pos == "CB" || pos == "FS" || pos == "SS" || pos == "WR" || pos == "ATH" {
			score := 0
			if cp.Year == 2 || cp.Year == 1 {
				score += 50
			} else if cp.Year == 3 && cp.IsRedshirt {
				score += 25
			}

			score += int(cp.Tackle)
			dcpObj := structs.DepthChartPositionDTO{
				Position:      pos,
				Archetype:     arch,
				Score:         score,
				CollegePlayer: cp,
			}
			positionMap["STU"] = append(positionMap["STU"], dcpObj)
		}
	}

	// Sort Each DC Position
	sort.Sort(structs.ByDCPosition(positionMap["QB"]))
	sort.Sort(structs.ByDCPosition(positionMap["RB"]))
	sort.Sort(structs.ByDCPosition(positionMap["FB"]))
	sort.Sort(structs.ByDCPosition(positionMap["WR"]))
	sort.Sort(structs.ByDCPosition(positionMap["TE"]))
	sort.Sort(structs.ByDCPosition(positionMap["LT"]))
	sort.Sort(structs.ByDCPosition(positionMap["RT"]))
	sort.Sort(structs.ByDCPosition(positionMap["LG"]))
	sort.Sort(structs.ByDCPosition(positionMap["RG"]))
	sort.Sort(structs.ByDCPosition(positionMap["C"]))
	sort.Sort(structs.ByDCPosition(positionMap["DT"]))
	sort.Sort(structs.ByDCPosition(positionMap["LE"]))
	sort.Sort(structs.ByDCPosition(positionMap["RE"]))
	sort.Sort(structs.ByDCPosition(positionMap["LOLB"]))
	sort.Sort(structs.ByDCPosition(positionMap["ROLB"]))
	sort.Sort(structs.ByDCPosition(positionMap["MLB"]))
	sort.Sort(structs.ByDCPosition(positionMap["CB"]))
	sort.Sort(structs.ByDCPosition(positionMap["FS"]))
	sort.Sort(structs.ByDCPosition(positionMap["SS"]))
	sort.Sort(structs.ByDCPosition(positionMap["P"]))
	sort.Sort(structs.ByDCPosition(positionMap["K"]))
	sort.Sort(structs.ByDCPosition(positionMap["PR"]))
	sort.Sort(structs.ByDCPosition(positionMap["KR"]))
	sort.Sort(structs.ByDCPosition(positionMap["FG"]))
	sort.Sort(structs.ByDCPosition(positionMap["STU"]))

	for _, dcp := range dcPositions {
		positionList := positionMap[dcp.Position]
		for _, pos := range positionList {
			playerID := pos.CollegePlayer.ID
			if starterMap[playerID] && !isSpecialTeams(dcp.Position) {
				continue
			}
			if backupMap[pos.CollegePlayer.ID] && dcp.PositionLevel != "1" && dcp.Position != "STU" {
				continue
			}
			if dcp.Position == "STU" && stuMap[pos.CollegePlayer.ID] {
				continue
			}

			if dcp.Position == "WR" {
				runnerDistPostition := gp.RunnerDistributionWRPosition
				positionLabel := dcp.Position + "" + dcp.PositionLevel
				if runnerDistPostition == positionLabel {
					gp.AssignRunnerWRID(dcp.CollegePlayer.ID)
				}
			}

			if dcp.Position == "STU" {
				stuMap[pos.CollegePlayer.ID] = true
			} else if dcp.PositionLevel == "1" && !starterMap[pos.CollegePlayer.ID] {
				starterMap[pos.CollegePlayer.ID] = true
			} else {
				backupMap[pos.CollegePlayer.ID] = true
			}
			dto := structs.CollegeDepthChartPosition{
				DepthChartID:     dcp.DepthChartID,
				PlayerID:         int(pos.CollegePlayer.ID),
				FirstName:        pos.CollegePlayer.FirstName,
				LastName:         pos.CollegePlayer.LastName,
				OriginalPosition: pos.CollegePlayer.Position,
			}
			dto.AssignID(dcp.ID)
			dcp.UpdateDepthChartPosition(dto)
			db.Save(&dcp)
			break
		}
	}
}

func isSpecialTeams(pos string) bool {
	switch pos {
	case "FG", "PR", "KR":
		return true
	default:
		return false
	}
}

// UpdateCollegeAIDepthCharts
func UpdateNFLAIDepthCharts() {
	db := dbprovider.GetInstance().GetDB()
	teams := GetAllNFLTeams()
	for _, team := range teams {
		if len(team.NFLOwnerName) > 0 || len(team.NFLCoachName) > 0 {
			continue
		}
		teamID := strconv.Itoa(int(team.ID))
		gp := GetNFLGameplanByTeamID(teamID)
		depthchartPositions := GetNFLDepthChartPositionsByDepthchartID(teamID)
		ReAlignNFLDepthChart(db, teamID, gp, depthchartPositions)
	}
}

func ReAlignNFLDepthChart(db *gorm.DB, teamID string, gp structs.NFLGameplan, dcPositions []structs.NFLDepthChartPosition) {
	roster := GetNFLPlayersWithContractsByTeamID(teamID)
	positionMap := make(map[string][]structs.DepthChartPositionDTO)
	starterMap := make(map[uint]bool)
	backupMap := make(map[uint]bool)
	stuMap := make(map[uint]bool)
	offScheme := gp.OffensiveScheme
	defScheme := gp.DefensiveScheme
	isLT := true
	isLG := true
	isLE := true
	isLOLB := true
	goodFits := GetFitsByScheme(offScheme, false)
	badFits := GetFitsByScheme(defScheme, false)
	bonus := 5

	// Allocate the Position Map
	for _, cp := range roster {
		if cp.IsInjured || cp.IsPracticeSquad || cp.WeeksOfRecovery > 0 || cp.DeletedAt != nil {
			continue
		}
		pos := cp.Position
		arch := cp.Archetype
		player := arch + " " + pos
		isGoodFit := CheckPlayerFits(player, goodFits)
		isBadFit := CheckPlayerFits(player, badFits)

		if pos == "QB" || pos == "WR" || pos == "TE" || pos == "RB" || pos == "FB" || pos == "K" || pos == "P" {
			score := 0
			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			if pos == "QB" {
				score += 75
			} else if pos == "ATH" && (arch == "Triple-Threat" || arch == "Field General") {
				score += 50
			}
			score += int(cp.Overall)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["QB"] = append(positionMap["QB"], dcpObj)
		}
		// Add to RB List
		if pos == "RB" || pos == "FB" || pos == "WR" || pos == "TE" {
			score := 0
			if pos == "RB" {
				score += 100
			} else if pos == "FB" {
				score += 25
			} else if pos == "ATH" && (arch == "Wingback" || arch == "Soccer Player" || arch == "Triple-Threat") {
				score += 50
			}
			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += ((int(cp.Speed) + int(cp.Agility) + int(cp.Strength) + int(cp.Carrying)) / 4)
			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["RB"] = append(positionMap["RB"], dcpObj)
		}

		// Add to FB List
		if pos == "FB" || pos == "TE" || pos == "RB" || pos == "ILB" || pos == "OLB" {
			score := 0
			if pos == "FB" {
				score += 100
			} else if pos == "ATH" && (arch == "Wingback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			score += ((int(cp.Strength) + int(cp.Carrying) + int(cp.PassBlock) + int(cp.RunBlock)) / 4)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["FB"] = append(positionMap["FB"], dcpObj)
		}

		// Add to TE List
		if pos == "FB" || pos == "TE" || pos == "WR" {
			score := 0
			if pos == "TE" {
				score += 100
			} else if pos == "ATH" && (arch == "Slotback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) + int(float64(cp.RunBlock)*0.125) + int(float64(cp.PassBlock)*0.125) + int(float64(cp.Catching)*0.125) + int(float64(cp.Strength)*0.125)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["TE"] = append(positionMap["TE"], dcpObj)
		}
		// Add to WR List
		if pos == "WR" || pos == "TE" || pos == "RB" || pos == "CB" {
			score := 0
			if pos == "WR" {
				score += 100
			} else if pos == "ATH" && (arch == "Wingback" || arch == "Slotback") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.4) +
				int(float64(cp.Speed)*0.12) +
				int(float64(cp.Agility)*0.12) +
				int(float64(cp.Catching)*0.12) +
				int(float64(cp.Strength)*0.12) +
				int(float64(cp.RouteRunning)*0.12)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["WR"] = append(positionMap["WR"], dcpObj)
		}
		// Add to LT and RT List
		if pos == "OT" || pos == "OG" || pos == "C" {
			score := 0
			if pos == "OT" {
				score += 100
			} else if pos == "OG" {
				score += 15
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			if isLT {
				positionMap["LT"] = append(positionMap["LT"], dcpObj)
			} else {
				positionMap["RT"] = append(positionMap["RT"], dcpObj)
			}
			isLT = !isLT
		}
		// Add to LG and RG List
		if pos == "OT" || pos == "OG" || pos == "C" {
			score := 0
			if pos == "OG" {
				score += 100
			} else if pos == "C" {
				score += 25
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)
			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			if isLG {
				positionMap["LG"] = append(positionMap["LG"], dcpObj)
			} else {
				positionMap["RG"] = append(positionMap["RG"], dcpObj)
			}
			isLG = !isLG
		}
		// Add to C List
		if pos == "OT" || pos == "OG" || pos == "C" {
			score := 0
			if pos == "C" {
				score += 100
			} else if pos == "OG" {
				score += 15
			} else if pos == "ATH" && (arch == "Lineman") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.10) +
				int(float64(cp.RunBlock)*0.75) +
				int(float64(cp.PassBlock)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["C"] = append(positionMap["C"], dcpObj)
		}
		// Add to LE List
		if pos == "DE" || pos == "DT" || pos == "OLB" {
			score := 0
			if pos == "DE" {
				score += 100
			} else if pos == "OLB" {
				score += 25
			} else if pos == "DT" {
				score += 3
			} else if pos == "ATH" && (arch == "Lineman" || arch == "Strongside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.05) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.PassRush)*0.75) +
				int(float64(cp.RunDefense)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			if isLE {
				positionMap["LE"] = append(positionMap["LE"], dcpObj)
			} else {
				positionMap["RE"] = append(positionMap["RE"], dcpObj)
			}
			isLE = !isLE
		}

		// Add to DT list
		if pos == "DE" || pos == "DT" || pos == "OLB" {
			score := 0
			if pos == "DT" {
				score += 100
			} else if pos == "DE" {
				score += 25
			} else if pos == "OLB" {
				score += 12
			} else if pos == "ATH" && (arch == "Lineman" || arch == "Strongside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.7) +
				int(float64(cp.Strength)*0.05) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.PassRush)*0.75) +
				int(float64(cp.RunDefense)*0.75) +
				int(float64(cp.Agility)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["DT"] = append(positionMap["DT"], dcpObj)
		}

		// Add to OLB list
		if pos == "OLB" || pos == "DE" || pos == "ILB" || pos == "SS" || pos == "FS" {
			score := 0
			if pos == "OLB" {
				score += 100
			} else if pos == "DE" {
				score += 10
			} else if pos == "ILB" {
				score += 25
			} else if pos == "SS" {
				score += 3
			} else if pos == "ATH" && (arch == "Weakside" || arch == "Strongside" || arch == "Bandit") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.6) +
				int(float64(cp.Strength)*0.025) +
				int(float64(cp.Tackle)*0.055) +
				int(float64(cp.PassRush)*0.0755) +
				int(float64(cp.RunDefense)*0.0755) +
				int(float64(cp.ManCoverage)*0.075) +
				int(float64(cp.ZoneCoverage)*0.075) +
				int(float64(cp.Agility)*0.025)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			if isLOLB {
				positionMap["LOLB"] = append(positionMap["LOLB"], dcpObj)
			} else {
				positionMap["ROLB"] = append(positionMap["ROLB"], dcpObj)
			}
			isLOLB = !isLOLB
		}

		// Add to ILB list
		if pos == "OLB" || pos == "DE" || pos == "ILB" || pos == "SS" || pos == "FS" {
			score := 0
			if pos == "ILB" {
				score += 100
			} else if pos == "OLB" {
				score += 25
			} else if pos == "SS" {
				score += 8
			} else if pos == "DE" {
				score += 3
			} else if pos == "ATH" && (arch == "Weakside" || arch == "Bandit" || arch == "Field General") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.6) +
				int(float64(cp.Strength)*0.025) +
				int(float64(cp.Tackle)*0.055) +
				int(float64(cp.PassRush)*0.0755) +
				int(float64(cp.RunDefense)*0.0755) +
				int(float64(cp.ManCoverage)*0.075) +
				int(float64(cp.ZoneCoverage)*0.075) +
				int(float64(cp.Agility)*0.025)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["ILB"] = append(positionMap["ILB"], dcpObj)
		}

		// Add to CB List
		if pos == "CB" || pos == "FS" || pos == "SS" {
			score := 0
			if pos == "CB" {
				score += 100
			} else if pos == "FS" {
				score += 10
			} else if pos == "SS" {
				score += 8
			} else if pos == "ATH" && (arch == "Triple-Threat" || arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["CB"] = append(positionMap["CB"], dcpObj)
		}

		// Add to FS list
		if pos == "CB" || pos == "FS" || pos == "SS" {
			score := 0
			if pos == "FS" {
				score += 100
			} else if pos == "CB" {
				score += 25
			} else if pos == "SS" {
				score += 12
			} else if pos == "ATH" && (arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["FS"] = append(positionMap["FS"], dcpObj)
		}

		// Add to SS list
		if pos == "CB" || pos == "FS" || pos == "SS" {
			score := 0
			if pos == "SS" {
				score += 100
			} else if pos == "FS" {
				score += 25
			} else if pos == "CB" {
				score += 12
			} else if pos == "ATH" && (arch == "Bandit" || arch == "Weakside") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(float64(cp.Overall)*0.5) +
				int(float64(cp.Tackle)*0.05) +
				int(float64(cp.Agility)*0.1) +
				int(float64(cp.Catching)*0.1) +
				int(float64(cp.ManCoverage)*0.01) +
				int(float64(cp.ZoneCoverage)*0.01) +
				int(float64(cp.Speed)*0.05)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["SS"] = append(positionMap["SS"], dcpObj)
		}
		// Add to P list
		if pos == "K" || pos == "P" || pos == "QB" {
			score := 0
			if pos == "P" {
				score += 100
			} else if pos == "K" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}

			score += int(cp.PuntAccuracy) + int(cp.PuntPower)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["P"] = append(positionMap["P"], dcpObj)
		}
		// Add to K list (Field Goal)
		if pos == "K" || pos == "P" || pos == "QB" {
			score := 0
			if pos == "K" {
				score += 100
			} else if pos == "P" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += bonus
			} else if isBadFit && !isGoodFit {
				score -= bonus
			}
			score += int(cp.KickAccuracy) + int(cp.KickPower)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["K"] = append(positionMap["K"], dcpObj)
		}

		if pos == "K" || pos == "P" || pos == "QB" {
			score := 0
			if pos == "K" {
				score += 100
			} else if pos == "P" {
				score += 25
			} else if pos == "ATH" && (arch == "Soccer Player") {
				score += 50
			}

			if isGoodFit && !isBadFit {
				score += 50
			} else if isBadFit && !isGoodFit {
				score -= 50
			}

			score += int(cp.KickAccuracy) + int(cp.KickPower)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["FG"] = append(positionMap["FG"], dcpObj)
		}

		// PR
		if pos == "WR" || pos == "RB" || pos == "FS" || pos == "SS" || pos == "CB" {
			score := 0
			if pos == "ATH" && arch == "Return Specialist" {
				score += 50
			} else if pos == "WR" || pos == "RB" {
				score += 25
			}
			score += int(cp.Agility)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["PR"] = append(positionMap["PR"], dcpObj)
		}
		// KR
		if pos == "WR" || pos == "RB" || pos == "FS" || pos == "SS" || pos == "CB" {
			score := 0
			if pos == "ATH" && arch == "Return Specialist" {
				score += 50
			} else if pos == "WR" || pos == "RB" {
				score += 25
			}
			score += int(cp.Speed)

			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["KR"] = append(positionMap["KR"], dcpObj)
		}
		// STU
		if pos == "FB" || pos == "TE" || pos == "ILB" || pos == "OLB" || pos == "RB" || pos == "CB" || pos == "FS" || pos == "SS" {
			score := 0
			switch cp.Experience {
			case 2:
				score += 50
			case 1:
				score += 45
			case 3:
				score += 15
			}

			score += int(cp.Tackle)
			dcpObj := structs.DepthChartPositionDTO{
				Position:  pos,
				Archetype: arch,
				Score:     score,
				NFLPlayer: cp,
			}
			positionMap["STU"] = append(positionMap["STU"], dcpObj)
		}
	}

	// Sort Each DC Position
	sort.Sort(structs.ByDCPosition(positionMap["QB"]))
	sort.Sort(structs.ByDCPosition(positionMap["RB"]))
	sort.Sort(structs.ByDCPosition(positionMap["FB"]))
	sort.Sort(structs.ByDCPosition(positionMap["WR"]))
	sort.Sort(structs.ByDCPosition(positionMap["TE"]))
	sort.Sort(structs.ByDCPosition(positionMap["LT"]))
	sort.Sort(structs.ByDCPosition(positionMap["RT"]))
	sort.Sort(structs.ByDCPosition(positionMap["LG"]))
	sort.Sort(structs.ByDCPosition(positionMap["RG"]))
	sort.Sort(structs.ByDCPosition(positionMap["C"]))
	sort.Sort(structs.ByDCPosition(positionMap["DT"]))
	sort.Sort(structs.ByDCPosition(positionMap["LE"]))
	sort.Sort(structs.ByDCPosition(positionMap["RE"]))
	sort.Sort(structs.ByDCPosition(positionMap["LOLB"]))
	sort.Sort(structs.ByDCPosition(positionMap["ROLB"]))
	sort.Sort(structs.ByDCPosition(positionMap["ILB"]))
	sort.Sort(structs.ByDCPosition(positionMap["CB"]))
	sort.Sort(structs.ByDCPosition(positionMap["FS"]))
	sort.Sort(structs.ByDCPosition(positionMap["SS"]))
	sort.Sort(structs.ByDCPosition(positionMap["P"]))
	sort.Sort(structs.ByDCPosition(positionMap["K"]))
	sort.Sort(structs.ByDCPosition(positionMap["PR"]))
	sort.Sort(structs.ByDCPosition(positionMap["KR"]))
	sort.Sort(structs.ByDCPosition(positionMap["FG"]))
	sort.Sort(structs.ByDCPosition(positionMap["STU"]))

	for _, dcp := range dcPositions {
		positionList := positionMap[dcp.Position]
		for _, pos := range positionList {
			if starterMap[pos.NFLPlayer.ID] {
				continue
			}
			if backupMap[pos.NFLPlayer.ID] && dcp.PositionLevel != "1" {
				continue
			}
			if dcp.Position == "STU" && stuMap[pos.NFLPlayer.ID] {
				continue
			}

			if dcp.Position == "WR" {
				runnerDistPostition := gp.RunnerDistributionWRPosition
				positionLabel := dcp.Position + "" + dcp.PositionLevel
				if runnerDistPostition == positionLabel {
					gp.AssignRunnerWRID(dcp.NFLPlayer.ID)
				}
			}

			if dcp.Position == "STU" {
				stuMap[pos.NFLPlayer.ID] = true
			} else if dcp.PositionLevel == "1" && !starterMap[pos.NFLPlayer.ID] {
				starterMap[pos.NFLPlayer.ID] = true
			} else {
				backupMap[pos.NFLPlayer.ID] = true
			}
			dto := structs.NFLDepthChartPosition{
				DepthChartID:     dcp.DepthChartID,
				PlayerID:         pos.NFLPlayer.ID,
				FirstName:        pos.NFLPlayer.FirstName,
				LastName:         pos.NFLPlayer.LastName,
				OriginalPosition: pos.NFLPlayer.Position,
			}
			dto.AssignID(dcp.ID)
			dcp.UpdateDepthChartPosition(dto)
			repository.SaveNFLDepthChartPosition(dcp, db)
			break
		}
	}

	db.Save(&gp)
}

func GetDepthChartMap() map[uint]structs.CollegeTeamDepthChart {
	m := &sync.Mutex{}
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 10)
	collegeTeams := GetAllCollegeTeams()
	dcMap := make(map[uint]structs.CollegeTeamDepthChart)

	for _, team := range collegeTeams {
		semaphore <- struct{}{}
		wg.Add(1)
		go func(t structs.CollegeTeam) {
			defer wg.Done()
			id := strconv.Itoa(int(t.ID))
			depthChart := GetDepthchartByTeamID(id)

			m.Lock()
			dcMap[t.ID] = depthChart
			m.Unlock()

			<-semaphore
		}(team)
	}

	wg.Wait()
	close(semaphore)
	return dcMap
}

func DetermineAIGameplan() {
	db := dbprovider.GetInstance().GetDB()

	teams := GetAllCollegeTeams()
	offensiveSchemes := GetOffensiveDefaultSchemes()
	defensiveSchemes := GetDefensiveDefaultSchemes()
	goodFitsPR := GetFitsByScheme("Power Run", false)
	badFitsPR := GetFitsByScheme("Power Run", true)
	goodFitsV := GetFitsByScheme("Vertical", false)
	badFitsV := GetFitsByScheme("Vertical", true)
	goodFitsWC := GetFitsByScheme("West Coast", false)
	badFitsWC := GetFitsByScheme("West Coast", true)
	goodFitsI := GetFitsByScheme("I Option", false)
	badFitsI := GetFitsByScheme("I Option", true)
	goodFitsRS := GetFitsByScheme("Run and Shoot", false)
	badFitsRS := GetFitsByScheme("Run and Shoot", true)
	goodFitsAR := GetFitsByScheme("Air Raid", false)
	badFitsAR := GetFitsByScheme("Air Raid", true)
	goodFitsPi := GetFitsByScheme("Pistol", false)
	badFitsPi := GetFitsByScheme("Pistol", true)
	goodFitsSO := GetFitsByScheme("Spread Option", false)
	badFitsSO := GetFitsByScheme("Spread Option", true)
	goodFitsWT := GetFitsByScheme("Wing-T", false)
	badFitsWT := GetFitsByScheme("Wing-T", true)
	goodFitsDW := GetFitsByScheme("Double Wing", false)
	badFitsDW := GetFitsByScheme("Double Wing", true)
	goodFitsFB := GetFitsByScheme("Flexbone", false)
	badFitsFB := GetFitsByScheme("Flexbone", true)
	goodFitsWB := GetFitsByScheme("Wishbone", false)
	badFitsWB := GetFitsByScheme("Wishbone", true)
	goodFitsOS := GetFitsByScheme("Old School", false)
	badFitsOS := GetFitsByScheme("Old School", true)
	goodFits2G := GetFitsByScheme("2-Gap", false)
	badFits2G := GetFitsByScheme("2-Gap", true)
	goodFits4M := GetFitsByScheme("4-Man Front Spread Stopper", false)
	badFits4M := GetFitsByScheme("4-Man Front Spread Stopper", true)
	goodFits3M := GetFitsByScheme("3-Man Front Spread Stopper", false)
	badFits3M := GetFitsByScheme("3-Man Front Spread Stopper", true)
	goodFitsSP := GetFitsByScheme("Speed", false)
	badFitsSP := GetFitsByScheme("Speed", true)
	goodFitsM := GetFitsByScheme("Multiple", false)
	badFitsM := GetFitsByScheme("Multiple", true)

	for _, t := range teams {
		if t.Coach != "AI" {
			continue
		}
		if t.ID < 265 {
			continue
		}
		id := strconv.Itoa(int(t.ID))

		roster := GetAllCollegePlayersByTeamId(id)
		gp := GetGameplanByTeamID(id)
		schemeCounter := structs.SchemeCount{}
		count := 0
		positionMap := make(map[string]int)
		for _, p := range roster {
			if count == 24 {
				break
			}
			if p.IsRedshirting || positionMap[p.Position] > 2 {
				continue
			}
			positionMap[p.Position] += 1
			count += 1
			player := p.Archetype + " " + p.Position

			for scheme, goodFits := range map[string][]string{
				"Power Run":                  goodFitsPR,
				"Vertical":                   goodFitsV,
				"West Coast":                 goodFitsWC,
				"I Option":                   goodFitsI,
				"Run and Shoot":              goodFitsRS,
				"Air Raid":                   goodFitsAR,
				"Pistol":                     goodFitsPi,
				"Spread Option":              goodFitsSO,
				"Wing-T":                     goodFitsWT,
				"Double Wing":                goodFitsDW,
				"Flexbone":                   goodFitsFB,
				"Wishbone":                   goodFitsWB,
				"Old School":                 goodFitsOS,
				"2-Gap":                      goodFits2G,
				"4-Man Front Spread Stopper": goodFits4M,
				"3-Man Front Spread Stopper": goodFits3M,
				"Speed":                      goodFitsSP,
				"Multiple":                   goodFitsM,
			} {
				badFits := map[string][]string{
					"Power Run":                  badFitsPR,
					"Vertical":                   badFitsV,
					"West Coast":                 badFitsWC,
					"I-Option":                   badFitsI,
					"Run and Shoot":              badFitsRS,
					"Air Raid":                   badFitsAR,
					"Pistol":                     badFitsPi,
					"Spread Option":              badFitsSO,
					"Wing-T":                     badFitsWT,
					"Double Wing":                badFitsDW,
					"Flexbone":                   badFitsFB,
					"Wishbone":                   badFitsWB,
					"Old School":                 badFitsOS,
					"2-Gap":                      badFits2G,
					"4-Man Front Spread Stopper": badFits4M,
					"3-Man Front Spread Stopper": badFits3M,
					"Speed":                      badFitsSP,
					"Multiple":                   badFitsM,
				}[scheme]

				isGoodFit := CheckPlayerFits(player, goodFits)
				isBadFit := CheckPlayerFits(player, badFits)
				value := 1
				if p.Position == "ILB" {
					value = 3
				}
				if p.Position == "QB" {
					value = 5
				}
				if isGoodFit {
					schemeCounter.IncrementScheme(scheme, value)
				}
				if isBadFit {
					schemeCounter.DecrementScheme(scheme, value)
				}
			}
		}

		highestCount := -1000
		offScheme := ""
		defScheme := ""
		if schemeCounter.PowerRun > highestCount {
			highestCount = schemeCounter.PowerRun
			offScheme = "Power Run"
		}
		if schemeCounter.Vertical > highestCount {
			highestCount = schemeCounter.Vertical
			offScheme = "Vertical"
		}
		if schemeCounter.WestCoast > highestCount {
			highestCount = schemeCounter.WestCoast
			offScheme = "West Coast"
		}
		if schemeCounter.IOption > highestCount {
			highestCount = schemeCounter.IOption
			offScheme = "I Option"
		}
		if schemeCounter.RunAndShoot > highestCount {
			highestCount = schemeCounter.RunAndShoot
			offScheme = "Run and Shoot"
		}
		if schemeCounter.AirRaid > highestCount {
			highestCount = schemeCounter.AirRaid
			offScheme = "Air Raid"
		}
		if schemeCounter.Pistol > highestCount {
			highestCount = schemeCounter.Pistol
			offScheme = "Pistol"
		}
		if schemeCounter.SpreadOption > highestCount {
			highestCount = schemeCounter.SpreadOption
			offScheme = "Spread Option"
		}
		if schemeCounter.WingT > highestCount {
			highestCount = schemeCounter.WingT
			offScheme = "Wing-T"
		}
		if schemeCounter.DoubleWing > highestCount {
			highestCount = schemeCounter.DoubleWing
			offScheme = "Double Wing"
		}
		if schemeCounter.Flexbone > highestCount {
			highestCount = schemeCounter.Flexbone
			offScheme = "Flexbone"
		}
		if schemeCounter.Wishbone > highestCount {
			offScheme = "Wishbone"
		}
		highestCount = -1000
		if schemeCounter.OldSchool > highestCount {
			highestCount = schemeCounter.OldSchool
			defScheme = "Old School"
		}
		if schemeCounter.TwoGap > highestCount {
			highestCount = schemeCounter.TwoGap
			defScheme = "2-Gap"
		}
		if schemeCounter.FourManFront > highestCount {
			highestCount = schemeCounter.FourManFront
			defScheme = "4-Man Front Spread Stopper"
		}
		if schemeCounter.ThreeManFront > highestCount {
			highestCount = schemeCounter.ThreeManFront
			defScheme = "3-Man Front Spread Stopper"
		}
		if schemeCounter.Speed > highestCount {
			highestCount = schemeCounter.Speed
			defScheme = "Speed"
		}
		if schemeCounter.Multiple > highestCount {
			defScheme = "Multiple"
		}

		gp.UpdateSchemes(offScheme, defScheme)
		offFormations := offensiveSchemes[offScheme]
		defFormations := defensiveSchemes[defScheme][offScheme]
		dto := structs.CollegeGameplan{
			TeamID: int(t.ID),
			BaseGameplan: structs.BaseGameplan{
				OffensiveScheme:    offScheme,
				DefensiveScheme:    defScheme,
				OffensiveFormation: offFormations,
				DefensiveFormation: defFormations,
				BlitzSafeties:      gp.BlitzSafeties,
				BlitzCorners:       gp.BlitzCorners,
				LinebackerCoverage: gp.LinebackerCoverage,
				MaximumFGDistance:  gp.MaximumFGDistance,
				GoFor4AndShort:     gp.GoFor4AndShort,
				GoFor4AndLong:      gp.GoFor4AndLong,
				DefaultOffense:     gp.DefaultOffense,
				DefaultDefense:     gp.DefaultDefense,
				PrimaryHB:          75,
				PitchFocus:         50,
				DiveFocus:          50,
			},
		}

		gp.UpdateCollegeGameplan(dto)

		// Autosort Depth Chart
		ReAlignCollegeDepthChart(db, id, gp)
		repository.SaveCFBGameplanRecord(gp, db)
	}
}

func SetAIGameplan() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()
	seasonID := strconv.Itoa(ts.CollegeSeasonID)
	teams := GetAllAvailableCollegeTeams()
	gameplanMap := GetCollegeGameplanMap()
	offensiveSchemes := GetOffensiveDefaultSchemes()
	defensiveSchemes := GetDefensiveDefaultSchemes()
	for _, t := range teams {
		if t.Coach != "AI" {
			continue
		}

		gp := gameplanMap[t.ID]

		teamID := strconv.Itoa(int(t.ID))
		games := GetCollegeGamesByTeamIdAndSeasonId(teamID, seasonID, ts.CFBSpringGames)

		os := ""
		for _, g := range games {
			if g.GameComplete {
				continue
			}
			opponentID := 0
			if t.ID == uint(g.HomeTeamID) {
				opponentID = g.AwayTeamID
			} else {
				opponentID = g.HomeTeamID
			}
			opponentGP := gameplanMap[uint(opponentID)]
			os = opponentGP.OffensiveScheme
			break
		}

		if os == "" {
			os = "Power Run"
		}

		offFormations := offensiveSchemes[gp.OffensiveScheme]
		defFormations := defensiveSchemes[gp.DefensiveScheme][os]
		dto := structs.CollegeGameplan{
			TeamID: int(t.ID),
			BaseGameplan: structs.BaseGameplan{
				OffensiveScheme:    gp.OffensiveScheme,
				DefensiveScheme:    gp.DefensiveScheme,
				OffensiveFormation: offFormations,
				DefensiveFormation: defFormations,
				BlitzSafeties:      gp.BlitzSafeties,
				BlitzCorners:       gp.BlitzCorners,
				LinebackerCoverage: gp.LinebackerCoverage,
				MaximumFGDistance:  gp.MaximumFGDistance,
				GoFor4AndShort:     gp.GoFor4AndShort,
				GoFor4AndLong:      gp.GoFor4AndLong,
				DefaultOffense:     gp.DefaultOffense,
				DefaultDefense:     gp.DefaultDefense,
				PrimaryHB:          75,
				PitchFocus:         50,
				DiveFocus:          50,
			},
		}

		gp.UpdateCollegeGameplan(dto)
		repository.SaveCFBGameplanRecord(gp, db)
	}
}

func FixBrokenGameplans() {
	db := dbprovider.GetInstance().GetDB()

	collegeTeams := GetAllCollegeTeams()
	teamMap := make(map[uint]structs.CollegeTeam)

	for _, t := range collegeTeams {
		teamMap[t.ID] = t
	}
	gameplanMap := GetCollegeGameplanMap()
	recruitingProfileMap := GetTeamProfileMap()
	ts := GetTimestamp()
	currentGames := GetCollegeGamesByWeekIdAndSeasonID(strconv.Itoa(ts.CollegeWeekID), strconv.Itoa(ts.CollegeSeasonID), ts.CFBSpringGames)
	teamIDs := []uint{}

	for _, g := range currentGames {
		teamIDs = append(teamIDs, uint(g.HomeTeamID), uint(g.AwayTeamID))
	}
	for _, t := range teamIDs {
		team := teamMap[t]
		id := strconv.Itoa(int(t))
		gp := gameplanMap[t]
		dc := GetDepthchartByTeamID(id)
		rosterPlayers, err := loadCollegeDepthChartPlayers(db, dc.DepthChartPlayers)
		if err != nil {
			log.Printf("GameplanManager: cannot check college depth chart for team %d: %v", t, err)
			continue
		}
		playerMap := make(map[int]structs.CollegePlayer, len(rosterPlayers))
		for _, player := range rosterPlayers {
			if player.DeletedAt == nil {
				playerMap[int(player.ID)] = player
			}
		}
		issues := collegeDepthChartIssues(t, dc.DepthChartPlayers, rosterPlayers)
		if len(issues) > 0 {
			message := fmt.Sprintf("%s (team %d, coach %s) has an invalid depth chart:\n%s", team.TeamName, team.ID, team.Coach, strings.Join(issues, "\n"))
			reportBrokenDepthChart("cfb", t, message, ts)
		}

		isBroken := false
		playerLabel := ""

		players := dc.DepthChartPlayers
		for _, dcp := range players {
			p := playerMap[dcp.PlayerID]
			if p.IsRedshirting || (p.IsInjured && p.WeeksOfRecovery > 0) {
				isBroken = true
				playerLabel = p.Position + " " + p.FirstName + " " + p.LastName
				break
			}
			if dcp.PlayerID == 0 && (dcp.PositionLevel == "1" || dcp.PositionLevel == "2") {
				isBroken = true
				playerLabel = p.Position + " " + p.FirstName + " " + p.LastName
				break
			}
			if dcp.PlayerID != 0 && p.ID == 0 {
				isBroken = true
				playerLabel = p.Position + " " + p.FirstName + " " + p.LastName
				break
			}
		}

		if isBroken {
			// Penalize CFB Team
			profile := recruitingProfileMap[id]
			teamAbbr := team.TeamAbbr
			if profile != nil {
				profile.SubtractScholarshipsAvailable()
				repository.SaveRecruitingTeamProfile(*profile, db)
				teamAbbr = profile.TeamAbbreviation
			} else {
				log.Printf("GameplanManager: cannot apply scholarship penalty for team %d: recruiting profile unavailable", t)
			}
			team.MarkTeamForPenalty()
			repository.SaveCFBTeam(team, db)
			// Notify team coach via Firebase
			if team.Coach != "" && team.Coach != "AI" {
				message := teamAbbr + " has been marked for a broken depth chart (" + playerLabel + "). This is penalty number " + strconv.Itoa(int(team.PenaltyMarks)) + "."
				if profile != nil {
					message = teamAbbr + " has lost a scholarship due to a broken depth chart (" + playerLabel + "). This is penalty number " + strconv.Itoa(int(team.PenaltyMarks)) + "."
				}
				ctx := context.Background()
				uids := fbsvc.ResolveUIDsByUsernames(ctx, []string{team.Coach})
				if len(uids) > 0 {
					eventKey := fbsvc.BuildSourceEventKey("gameplan_penalty", "cfb", strconv.Itoa(int(t)))
					_ = fbsvc.NotifyGameplanIssue(ctx, fbsvc.GameplanNotificationInput{
						League:         "cfb",
						Domain:         fbsvc.DomainCFB,
						TeamID:         t,
						TeamName:       team.TeamName,
						TeamAbbr:       teamAbbr,
						Message:        message,
						RecipientUIDs:  uids,
						SourceEventKey: eventKey,
					})
				}
			}
		}
		if isBroken || len(issues) > 0 {
			ReAlignCollegeDepthChart(db, id, gp)
		}
	}

	nflTeams := GetAllNFLTeams()

	for _, n := range nflTeams {
		id := strconv.Itoa(int(n.ID))

		gp := GetNFLGameplanByTeamID(id)
		dc := GetNFLDepthchartByTeamID(id)
		rosterPlayers, err := loadNFLDepthChartPlayers(db, dc.DepthChartPlayers)
		if err != nil {
			log.Printf("GameplanManager: cannot check NFL depth chart for team %d: %v", n.ID, err)
			continue
		}
		playerMap := make(map[uint]structs.NFLPlayer, len(rosterPlayers))
		for _, player := range rosterPlayers {
			if player.DeletedAt == nil {
				playerMap[player.ID] = player
			}
		}
		issues := nflDepthChartIssues(n.ID, dc.DepthChartPlayers, rosterPlayers)
		if len(issues) > 0 {
			message := fmt.Sprintf("%s (team %d) has an invalid depth chart:\n%s", n.TeamName, n.ID, strings.Join(issues, "\n"))
			reportBrokenDepthChart("nfl", n.ID, message, ts)
		}

		isBroken := false
		playerLabel := ""

		players := dc.DepthChartPlayers
		for _, dcp := range players {
			if dcp.PlayerID == 0 && dcp.PositionLevel != "1" && dcp.PositionLevel != "2" {
				continue
			}
			p := playerMap[dcp.PlayerID]
			if p.IsPracticeSquad || (p.TeamID != int(n.ID)) || (p.IsInjured && p.WeeksOfRecovery > 0) {
				isBroken = true
				playerLabel = p.Position + " " + p.FirstName + " " + p.LastName
				break
			}
		}

		if isBroken {
			n.MarkTeamForPenalty()
			repository.SaveNFLTeam(n, db)

			// Notify team owner via Firebase
			if n.NFLOwnerName != "" && n.NFLOwnerName != "AI" {
				message := n.TeamName + " has been marked for having an injured player (" + playerLabel + ") on their depthchart. This is penalty number " + strconv.Itoa(int(n.PenaltyMarks)) + "."
				ctx := context.Background()
				uids := fbsvc.ResolveUIDsByUsernames(ctx, []string{n.NFLOwnerName})
				if len(uids) > 0 {
					eventKey := fbsvc.BuildSourceEventKey("gameplan_penalty", "nfl", strconv.Itoa(int(n.ID)))
					_ = fbsvc.NotifyGameplanIssue(ctx, fbsvc.GameplanNotificationInput{
						League:         "nfl",
						Domain:         fbsvc.DomainNFL,
						TeamID:         n.ID,
						TeamName:       n.TeamName,
						TeamAbbr:       n.TeamAbbr,
						Message:        message,
						RecipientUIDs:  uids,
						SourceEventKey: eventKey,
					})
				}
			}

		}
		if isBroken || len(issues) > 0 {
			ReAlignNFLDepthChart(db, id, gp, players)
		}
	}
}

func CheckForSchemePenalties() {
	db := dbprovider.GetInstance().GetDB()

	gameplanMap := GetCollegeGameplanMap()
	ts := GetTimestamp()
	currentGames := GetCollegeGamesByWeekIdAndSeasonID(strconv.Itoa(ts.CollegeWeekID), strconv.Itoa(ts.CollegeSeasonID), ts.CFBSpringGames)
	teamIDs := []uint{}

	for _, g := range currentGames {
		teamIDs = append(teamIDs, uint(g.HomeTeamID), uint(g.AwayTeamID))
	}
	seasonID := strconv.Itoa(ts.CollegeSeasonID)
	for _, t := range teamIDs {
		gameplan := gameplanMap[t]
		if gameplan.ID == 0 {
			continue
		}
		teamID := strconv.Itoa(int(t))
		teamStats := GetHistoricalTeamStats(teamID, seasonID)
		lastStatsIdx := len(teamStats) - 1
		if lastStatsIdx < 0 {
			continue
		}
		offScheme := teamStats[lastStatsIdx].OffensiveScheme
		defScheme := teamStats[lastStatsIdx].DefensiveScheme
		diff := ts.CollegeWeekID - teamStats[lastStatsIdx].WeekID
		schemePenalty := false
		if offScheme != gameplan.OffensiveScheme && !ts.IsOffSeason && !ts.CFBSpringGames {
			if ts.CollegeWeek > 1 {
				gameplan.ApplySchemePenalty(true, diff)
				schemePenalty = true
			}
		}

		if defScheme != gameplan.DefensiveScheme && !ts.IsOffSeason && !ts.CFBSpringGames {
			if ts.CollegeWeek > 1 {
				gameplan.ApplySchemePenalty(false, diff)
				schemePenalty = true
			}
		}

		if schemePenalty {
			repository.SaveCFBGameplanRecord(gameplan, db)
		}
	}

	nflTeams := GetAllNFLTeams()
	for _, t := range nflTeams {
		teamID := strconv.Itoa(int(t.ID))
		gameplan := GetNFLGameplanByTeamID(teamID)
		teamStats := GetNFLHistoricalTeamStats(teamID, seasonID)
		lastStatsIdx := len(teamStats) - 1
		offScheme := teamStats[lastStatsIdx].OffensiveScheme
		defScheme := teamStats[lastStatsIdx].DefensiveScheme
		diff := ts.CollegeWeekID - int(teamStats[lastStatsIdx].WeekID)
		schemePenalty := false
		if offScheme != gameplan.OffensiveScheme && !ts.IsNFLOffSeason && !ts.NFLPreseason {
			if ts.NFLWeek > 1 {
				gameplan.ApplySchemePenalty(true, diff)
				schemePenalty = true
			}
		}

		if defScheme != gameplan.DefensiveScheme && !ts.IsNFLOffSeason && !ts.NFLPreseason {
			if ts.NFLWeek > 1 {
				gameplan.ApplySchemePenalty(false, diff)
				schemePenalty = true
			}
		}

		if schemePenalty {
			repository.SaveNFLGameplanRecord(gameplan, db)
		}
	}
}

func FixOffensiveFormationNames() {
	db := dbprovider.GetInstance().GetDB()
	gameplans := GetAllCollegeGameplans()
	defaultOffensiveSchemes := GetOffensiveDefaultSchemes()
	for _, gp := range gameplans {
		offensiveScheme := gp.OffensiveScheme
		defaultFormations := defaultOffensiveSchemes[offensiveScheme]
		gp.UpdateFormations(defaultFormations)
		repository.SaveCFBGameplanRecord(gp, db)
	}

	nflGameplans := GetAllNFLGameplans()
	for _, gp := range nflGameplans {
		offensiveScheme := gp.OffensiveScheme
		defaultFormations := defaultOffensiveSchemes[offensiveScheme]
		gp.UpdateFormations(defaultFormations)
		repository.SaveNFLGameplanRecord(gp, db)
	}
}

func reportIncompleteRoster(league, message string, teamID uint, ts structs.Timestamp) {
	if ts.ID == 0 {
		log.Printf("GameplanManager: cannot report incomplete %s roster for team %d: timestamp unavailable", league, teamID)
		return
	}
	report, err := fbsvc.IncompleteRosterReport(league, message, teamID, ts)
	if err != nil {
		log.Printf("GameplanManager: cannot report incomplete %s roster for team %d: %v", league, teamID, err)
		return
	}
	id := fmt.Sprintf("incomplete-roster-%s-%d-%d-%d", report.League, report.TeamID, report.WeekID, report.Phase)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := fbsvc.CreateAdminReport(ctx, id, report); err != nil {
		log.Printf("GameplanManager: failed to create incomplete %s roster report for team %d: %v", league, teamID, err)
	}
}
