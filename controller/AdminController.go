package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/CalebRose/SimFBA/dbprovider"
	"github.com/CalebRose/SimFBA/managers"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/CalebRose/SimFBA/ws"
	"github.com/gorilla/mux"
)

// GetTimeStamp
func GetCurrentTimestamp(w http.ResponseWriter, r *http.Request) {
	timestamp := managers.GetTimestamp()
	json.NewEncoder(w).Encode(timestamp)
}

// SyncWeek?
func SyncTimestamp(w http.ResponseWriter, r *http.Request) {
	var updateTimestampDto structs.UpdateTimestampDto
	err := json.NewDecoder(r.Body).Decode(&updateTimestampDto)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	newTimestamp := managers.UpdateTimestamp(updateTimestampDto)
	json.NewEncoder(w).Encode(newTimestamp)
}

func SyncRecruiting(w http.ResponseWriter, r *http.Request) {
	ts := managers.GetTimestamp()
	managers.SyncRecruiting(ts)
	json.NewEncoder(w).Encode("Sync Complete")
}

func SyncWeek(w http.ResponseWriter, r *http.Request) {
	newTimestamp := managers.MoveUpWeek()
	json.NewEncoder(w).Encode(newTimestamp)
}

func SyncTimeslot(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	timeslot := vars["timeslot"]
	if len(timeslot) == 0 {
		log.Panicln("Missing timeslot!")
	}
	managers.SyncTimeslot(timeslot)
	json.NewEncoder(w).Encode("Timeslot updated")
}

func SyncFreeAgencyRound(w http.ResponseWriter, r *http.Request) {
	managers.SyncFreeAgencyOffers()
	managers.MoveUpInOffseasonFreeAgency()
	json.NewEncoder(w).Encode("Moved to next free agency round")
}

func SyncMissingRES(w http.ResponseWriter, r *http.Request) {
	managers.SyncAllMissingEfficiencies()
}

func GetWeeksInSeason(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	seasonID := vars["seasonID"]
	weekID := vars["weekID"]
	weeks := managers.GetWeeksInASeason(seasonID, weekID)
	json.NewEncoder(w).Encode(weeks)
}

func GenerateWalkOns(w http.ResponseWriter, r *http.Request) {
	managers.GenerateWalkOns()
	fmt.Println(w, "Walk ons successfully generated.")
}

func SyncTeamRecruitingRanks(w http.ResponseWriter, r *http.Request) {
	managers.SyncTeamRankings()
	fmt.Println(w, "Team Ranks successfully generated.")
}

func ProgressToNextSeason(w http.ResponseWriter, r *http.Request) {
	managers.CFBProgressionMain()
	fmt.Println(w, "Team Ranks successfully generated.")
}

func ProgressNFL(w http.ResponseWriter, r *http.Request) {
	managers.NFLProgressionMain()
	fmt.Println(w, "Progressions Complete.")
}

func FillAIBoards(w http.ResponseWriter, r *http.Request) {
	managers.FillAIRecruitingBoards()
	fmt.Println(w, "Team Ranks successfully generated.")
}

func SyncAIBoards(w http.ResponseWriter, r *http.Request) {
	managers.ResetAIBoardsForCompletedTeams()
	managers.AllocatePointsToAIBoards()
	fmt.Println(w, "Team Ranks successfully generated.")
}

func AllocateAIRedshirts(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	seasonID := vars["seasonID"]
	managers.AllocateAIRedshirts(seasonID)
	http.ResponseWriter(w).Write([]byte("Redshirts allocated to AI teams."))
}

func RunTheGames(w http.ResponseWriter, r *http.Request) {
	managers.RunTheGames()
	fmt.Println(w, "Games for current week are set to run.")
}

func WeatherGenerator(w http.ResponseWriter, r *http.Request) {
	managers.GenerateWeatherForGames()
	fmt.Println(w, "Congrats, you generated the GODDAM WEATHER!")
}

func FixSmallTownBigCityAIBoards(w http.ResponseWriter, r *http.Request) {
	managers.FixSmallTownBigCityAIBoards()
	fmt.Println(w, "Affinities fixed!")
}

func ImportMissingDraftees(w http.ResponseWriter, r *http.Request) {
	managers.MigrateHistoricPlayersToNFLDraftees()
	fmt.Println(w, "Affinities fixed!")
}

func ImportMissingStats(w http.ResponseWriter, r *http.Request) {
	managers.MigrateCFBPlayerStatsFromPreviousSeason()
	fmt.Println(w, "NFL Stats fixed!")
}

func GenerateNewGameplans(w http.ResponseWriter, r *http.Request) {
	managers.MigrateCFBGameplansAndDepthChartsForRemainingFCSTeams()
	fmt.Println(w, "NFL Stats fixed!")
}

func SyncRES(w http.ResponseWriter, r *http.Request) {
	ts := managers.GetTimestamp()
	managers.SyncRecruitingEfficiency(ts)
}

func SyncToNextSeason(w http.ResponseWriter, r *http.Request) {
	db := dbprovider.GetInstance().GetDB()
	ts := managers.GetTimestamp()
	ts.MoveUpSeason()
	repository.SaveTimestamp(ts, db)
	managers.GenerateOffseasonData()
}

func NFLAttributePercentilesReport(w http.ResponseWriter, r *http.Request) {
	managers.NFLAttributePercentilesReport()
}

func CFBAttributePercentilesReport(w http.ResponseWriter, r *http.Request) {
	managers.CFBAttributePercentilesReport()
}

func FlipSeason(w http.ResponseWriter, r *http.Request) {
	var dto structs.FlipSeasonDTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	res, err := managers.FlipSeason(dto)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, managers.ErrSeasonFlipInProgress) {
			status = http.StatusConflict
		}
		http.Error(w, err.Error(), status)
		return
	}

	if !dto.DryRun {
		ws.BroadcastTSUpdate(res.Timestamp)
	}
	json.NewEncoder(w).Encode(res)
}

func RunSchemaMigrations(w http.ResponseWriter, r *http.Request) {
	var dto structs.RunMigrationsDTO
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	res, err := managers.RunPendingSchemaMigrationsAdmin(dto.DryRun)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(res)
}
