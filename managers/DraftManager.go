package managers

import (
	"fmt"
	"log"
	"sort"
	"strconv"

	"github.com/CalebRose/SimFBA/dbprovider"
	fb "github.com/CalebRose/SimFBA/firebase"
	"github.com/CalebRose/SimFBA/models"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/CalebRose/SimFBA/util"
)

func ToggleDraftTime() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	ts.ToggleDraftTime()

	db.Save(&ts)
}

// Gets all Current Season and Beyond Draft Picks
func GetDraftPicksByTeamID(TeamID string) []structs.NFLDraftPick {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	seasonID := strconv.Itoa(int(ts.NFLSeasonID))
	var picks []structs.NFLDraftPick

	db.Where("team_id = ? AND season_id >= ?", TeamID, seasonID).Find(&picks)

	return picks
}

// Gets all Current Season and Beyond Draft Picks
func GetDraftPickByDraftPickID(DraftPickID string) structs.NFLDraftPick {
	db := dbprovider.GetInstance().GetDB()

	var pick structs.NFLDraftPick

	db.Where("id = ?", DraftPickID).Find(&pick)

	return pick
}

func GetAllRelevantNFLDraftPicks() []structs.NFLDraftPick {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	seasonID := strconv.Itoa(int(ts.NFLSeasonID))

	seasonIDPlusFive := strconv.Itoa(int(ts.NFLSeasonID + 5))

	draftPicks := []structs.NFLDraftPick{}

	db.Order("season_id asc").Order("draft_number asc").Where("season_id >= ? AND season_id <= ?", seasonID, seasonIDPlusFive).Find(&draftPicks)

	return draftPicks
}

func GetAllCurrentSeasonDraftPicks() []structs.NFLDraftPick {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	draftPicks := []structs.NFLDraftPick{}

	db.Order("draft_number asc").Where("season_id = ?", strconv.Itoa(int(ts.NFLSeasonID))).Find(&draftPicks)

	return draftPicks
}

func GetAllCurrentSeasonDraftPicksForDraftRoom() [7][]structs.NFLDraftPick {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	draftPicks := []structs.NFLDraftPick{}

	db.Order("draft_number asc").Where("season_id = ?", strconv.Itoa(int(ts.NFLSeasonID))).Find(&draftPicks)

	draftList := [7][]structs.NFLDraftPick{}
	for _, pick := range draftPicks {
		roundIdx := int(pick.DraftRound) - 1
		if roundIdx >= 0 && roundIdx < len(draftList) {
			draftList[roundIdx] = append(draftList[roundIdx], pick)
		} else {
			log.Panicln("Invalid round to insert pick!")
		}

	}

	return draftList
}

func GetOnlyNFLWarRoomByTeamID(TeamID string) models.NFLWarRoom {
	db := dbprovider.GetInstance().GetDB()

	warRoom := models.NFLWarRoom{}

	err := db.
		Where("team_id = ?", TeamID).Find(&warRoom).Error
	if err != nil {
		return warRoom
	}

	return warRoom
}

func GetNFLWarRoomByTeamID(TeamID string) models.NFLWarRoom {
	db := dbprovider.GetInstance().GetDB()

	warRoom := models.NFLWarRoom{}
	ts := GetTimestamp()
	err := db.Preload("DraftPicks", "season_id = ?", strconv.Itoa(int(ts.NFLSeasonID))).
		Preload("ScoutProfiles.Draftee").
		Preload("ScoutProfiles", "removed_from_board = ? AND team_id = ?", false, TeamID).
		Where("team_id = ?", TeamID).Find(&warRoom).Error
	if err != nil {
		return warRoom
	}

	return warRoom
}

func GetNFLWarRooms() []models.NFLWarRoom {
	db := dbprovider.GetInstance().GetDB()

	warRooms := []models.NFLWarRoom{}
	ts := GetTimestamp()
	err := db.Preload("DraftPicks", "season_id = ?", strconv.Itoa(int(ts.NFLSeasonID))).
		Find(&warRooms).Error
	if err != nil {
		return warRooms
	}

	return warRooms
}

func GetAllScoutingProfiles() []models.ScoutingProfile {
	db := dbprovider.GetInstance().GetDB()

	profiles := []models.ScoutingProfile{}
	err := db.Where("removed_from_board = ?", false).
		Find(&profiles).Error
	if err != nil {
		return profiles
	}

	return profiles
}

func GetNFLDrafteesForDraftPage() []models.NFLDraftee {
	db := dbprovider.GetInstance().GetDB()
	draftees := []models.NFLDraftee{}

	db.Find(&draftees)

	sort.Slice(draftees, func(i, j int) bool {
		iVal := util.GetNumericalSortValueByLetterGrade(draftees[i].OverallGrade)
		jVal := util.GetNumericalSortValueByLetterGrade(draftees[j].OverallGrade)
		return iVal < jVal
	})

	return draftees
}

func GetScoutProfileByScoutProfileID(profileID string) models.ScoutingProfile {
	db := dbprovider.GetInstance().GetDB()

	var scoutProfile models.ScoutingProfile

	err := db.Where("id = ?", profileID).Find(&scoutProfile).Error
	if err != nil {
		return models.ScoutingProfile{}
	}

	return scoutProfile
}

func GetOnlyScoutProfileByPlayerIDandTeamID(playerID, teamID string) models.ScoutingProfile {
	db := dbprovider.GetInstance().GetDB()

	var scoutProfile models.ScoutingProfile

	err := db.Where("player_id = ? AND team_id = ?", playerID, teamID).Find(&scoutProfile).Error
	if err != nil {
		return models.ScoutingProfile{}
	}

	return scoutProfile
}

func CreateScoutingProfile(dto models.ScoutingProfileDTO) models.ScoutingProfile {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := GetOnlyScoutProfileByPlayerIDandTeamID(strconv.Itoa(int(dto.PlayerID)), strconv.Itoa(int(dto.TeamID)))

	// If Recruit Already Exists
	if scoutProfile.PlayerID > 0 && scoutProfile.TeamID > 0 {
		scoutProfile.ReplaceOnBoard()
		db.Save(&scoutProfile)
		return scoutProfile
	}

	newScoutingProfile := models.ScoutingProfile{
		PlayerID:         dto.PlayerID,
		TeamID:           dto.TeamID,
		ShowCount:        0,
		RemovedFromBoard: false,
	}

	db.Create(&newScoutingProfile)

	return newScoutingProfile
}

func RemovePlayerFromScoutBoard(id string) {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := GetScoutProfileByScoutProfileID(id)

	scoutProfile.RemoveFromBoard()

	db.Save(&scoutProfile)
}

func GetScoutingDataByPlayerID(id string) models.ScoutingDataResponse {
	ts := GetTimestamp()
	lastSeasonID := ts.NFLSeasonID - 1
	lastSeasonIDSTR := strconv.Itoa(int(lastSeasonID))

	draftee := GetHistoricCollegePlayerByID(id)

	seasonStats := GetCollegeSeasonStatsByPlayerAndSeason(id, lastSeasonIDSTR, "2")
	teamID := strconv.Itoa(int(draftee.TeamID))
	collegeStandings := GetCollegeStandingsRecordByTeamID(teamID, lastSeasonIDSTR)

	return models.ScoutingDataResponse{
		DrafteeSeasonStats: seasonStats,
		TeamStandings:      collegeStandings,
	}
}

func RevealScoutingAttribute(dto models.RevealAttributeDTO) bool {
	db := dbprovider.GetInstance().GetDB()

	scoutProfile := GetScoutProfileByScoutProfileID(strconv.Itoa(int(dto.ScoutProfileID)))

	if scoutProfile.ID == 0 {
		return false
	}

	scoutProfile.RevealAttribute(dto.Attribute)

	warRoom := GetOnlyNFLWarRoomByTeamID(strconv.Itoa(int(dto.TeamID)))

	if warRoom.ID == 0 || warRoom.SpentPoints >= warRoom.ScoutingPoints || warRoom.SpentPoints+dto.Points > warRoom.ScoutingPoints {
		return false
	}

	warRoom.AddToSpentPoints(dto.Points)

	err := db.Save(&scoutProfile).Error
	if err != nil {
		return false
	}
	err = db.Save(&warRoom).Error
	return err == nil
}

func ExportDraftedPlayers(picks []structs.NFLDraftPick) bool {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	newNFLPlayerRecords := []structs.NFLPlayer{}
	newNFLContractRecords := []structs.NFLContract{}
	nflPlayerMap := GetAllNFLPlayersMap()
	collegeStandings := repository.FindAllCollegeStandingsRecords(repository.StandingsQuery{SeasonID: strconv.Itoa(int(ts.CollegeSeasonID) - 1)})
	collegeStandingsMap := MakeCollegeStandingsMapByTeamID(collegeStandings)
	draftPicks := GetAllCurrentSeasonDraftPicks()
	draftPickMap := MakeDraftPickMapByID(draftPicks)
	var achievements []PendingAchievement
	collectAchievement := func(pick structs.NFLDraftPick, draftee models.NFLDraftee) {
		if pick.SeasonID != uint(ts.NFLSeasonID) {
			return
		}
		awards, err := draftDevelopmentAchievements(pick, draftee, collegeStandingsMap)
		if err != nil {
			log.Printf("achievement: draft pick %d: %v", pick.ID, err)
		} else {
			achievements = append(achievements, awards...)
		}
	}
	for _, pick := range picks {
		if pick.IsVoid {
			continue
		}
		playerId := strconv.Itoa(int(pick.DrafteeID))
		teamId := strconv.Itoa(int(pick.TeamID))
		draftee := GetNFLDrafteeByID(playerId)
		scoutProfile := GetOnlyScoutProfileByPlayerIDandTeamID(playerId, teamId)

		draftee.AssignDraftedTeam(pick.OverallPickNumber, pick.DraftRound, pick.ID, pick.TeamID, pick.Team)

		showLetterGrade := scoutProfile.ShowCount < 4
		NFLPlayer := structs.NFLPlayer{
			BasePlayer:      draftee.BasePlayer, // Assuming BasePlayer fields are common
			PlayerID:        draftee.PlayerID,
			TeamID:          int(pick.TeamID),
			TeamAbbr:        pick.Team,
			CollegeID:       draftee.CollegeID,
			College:         draftee.College,
			DraftPickID:     pick.ID,
			DraftedTeamID:   pick.TeamID,
			DraftedTeam:     pick.Team,
			DraftedRound:    pick.DraftRound,
			DraftedPick:     pick.OverallPickNumber,
			ShowLetterGrade: showLetterGrade,
			HighSchool:      draftee.HighSchool,
			Hometown:        draftee.City,
			State:           draftee.State,
			IsActive:        true,
			Experience:      1,
		}

		NFLPlayer.SetID(pick.DrafteeID)
		playerReference := nflPlayerMap[NFLPlayer.ID]
		if playerReference.ID > 0 {

			continue
		}
		year1Salary := util.GetDrafteeSalary(pick.OverallPickNumber, 1, pick.DraftRound, true)
		year2Salary := util.GetDrafteeSalary(pick.OverallPickNumber, 2, pick.DraftRound, true)
		year3Salary := util.GetDrafteeSalary(pick.OverallPickNumber, 3, pick.DraftRound, true)
		year4Salary := util.GetDrafteeSalary(pick.OverallPickNumber, 4, pick.DraftRound, true)
		year1Bonus := util.GetDrafteeSalary(pick.OverallPickNumber, 1, pick.DraftRound, false)
		year2Bonus := util.GetDrafteeSalary(pick.OverallPickNumber, 2, pick.DraftRound, false)
		year3Bonus := util.GetDrafteeSalary(pick.OverallPickNumber, 3, pick.DraftRound, false)
		year4Bonus := util.GetDrafteeSalary(pick.OverallPickNumber, 4, pick.DraftRound, false)
		yearsRemaining := 4
		contract := structs.NFLContract{
			PlayerID:       NFLPlayer.PlayerID,
			NFLPlayerID:    NFLPlayer.PlayerID,
			TeamID:         uint(NFLPlayer.TeamID),
			Team:           NFLPlayer.TeamAbbr,
			OriginalTeamID: uint(NFLPlayer.TeamID),
			OriginalTeam:   NFLPlayer.TeamAbbr,
			ContractLength: yearsRemaining,
			ContractType:   "Rookie",
			Y1BaseSalary:   year1Salary,
			Y2BaseSalary:   year2Salary,
			Y3BaseSalary:   year3Salary,
			Y4BaseSalary:   year4Salary,
			Y1Bonus:        year1Bonus,
			Y2Bonus:        year2Bonus,
			Y3Bonus:        year3Bonus,
			Y4Bonus:        year4Bonus,
			IsActive:       true,
		}
		newNFLContractRecords = append(newNFLContractRecords, contract)
		newNFLPlayerRecords = append(newNFLPlayerRecords, NFLPlayer)
		db.Save(&draftee)

		draftPick := draftPickMap[pick.ID]
		draftPick.DrafteeID = pick.DrafteeID
		repository.SaveNFLDraftPickRecord(draftPick, db)
		collectAchievement(draftPick, draftee)
	}

	draftablePlayers := GetAllNFLDraftees()

	for _, draftee := range draftablePlayers {
		if draftee.DraftPickID > 0 {
			continue
		}

		nflPlayer := structs.NFLPlayer{
			BasePlayer:        draftee.BasePlayer, // Assuming BasePlayer fields are common
			PlayerID:          draftee.PlayerID,
			TeamID:            0,
			TeamAbbr:          "FA",
			CollegeID:         draftee.CollegeID,
			College:           draftee.College,
			DraftPickID:       0,
			DraftedTeamID:     0,
			DraftedTeam:       "UDFA",
			IsNegotiating:     false,
			IsAcceptingOffers: true,
			IsFreeAgent:       true,
			MinimumValue:      0.7,
			ShowLetterGrade:   true,
			HighSchool:        draftee.HighSchool,
			Hometown:          draftee.City,
			State:             draftee.State,
			IsActive:          true,
			Experience:        1,
		}

		nflPlayer.SetID(draftee.ID)
		playerReference := nflPlayerMap[nflPlayer.ID]
		if playerReference.ID > 0 {
			continue
		}
		newNFLPlayerRecords = append(newNFLPlayerRecords, nflPlayer)
	}

	repository.CreateNFLPlayerRecordsBatch(db, newNFLPlayerRecords, 250)
	repository.CreateNFLContractRecordsBatch(db, newNFLContractRecords, 250)

	ts.DraftIsOver()
	repository.SaveTimestamp(ts, db)
	return true
}

func BoomOrBust() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	SeasonID := strconv.Itoa(ts.NFLSeasonID)
	draftees := GetAllNFLDraftees()

	for _, player := range draftees {
		diceRoll := util.GenerateIntFromRange(1, 20)
		switch diceRoll {
		case 1:
			// Bust
			fmt.Println("BUST!")
			player.AssignBoomBustStatus("Bust")
			player = BoomBustDraftee(player, SeasonID, 51, false)
		case 20:
			// Boom
			fmt.Println("BOOM!")
			player.AssignBoomBustStatus("Boom")
			player = BoomBustDraftee(player, SeasonID, 51, true)
		default:
			continue
		}
		db.Save(&player)
	}
}

func draftDevelopmentAchievements(pick structs.NFLDraftPick,
	draftee models.NFLDraftee, standings map[uint]structs.CollegeStandings) ([]PendingAchievement, error) {
	if pick.IsVoid || pick.DraftRound != 1 || pick.DrafteeID == 0 {
		return nil, nil
	}
	var teamID uint
	if draftee.ID == pick.DrafteeID {
		teamID = draftee.CollegeID
	}
	standing, found := standings[teamID]
	if teamID == 0 || !found || uint(standing.TeamID) != teamID {
		return nil, nil
	}
	username := humanAchievementUsername(standing.Coach)
	if username == "" {
		return nil, nil
	}
	if standing.SeasonID == 0 || standing.Season == 0 {
		return nil, fmt.Errorf("college team %d has incomplete season data", teamID)
	}
	return []PendingAchievement{{username: username, award: fb.AchievementAward{
		AchievementTypeID: 34, TeamID: int64(teamID), SeasonID: int64(standing.SeasonID),
		Replacements: map[string]string{"Season": strconv.FormatUint(uint64(standing.Season), 10)},
	}}}, nil
}
