package managers

import (
	"sort"
	"strings"

	"github.com/CalebRose/SimFBA/structs"
)

// Cumulative-win thresholds shared by the conference, FCS and Notre Dame ladders.
var winTotalThresholds = []int{5, 15, 30, 50, 100}

// collegeConferenceWinLadders maps a college conference ID to its five win-total achievement IDs.
var collegeConferenceWinLadders = map[int][]int64{
	3:  {196, 197, 198, 199, 200}, // ACC
	4:  {201, 202, 203, 204, 205}, // Big Ten
	6:  {206, 207, 208, 209, 210}, // Pac-12
	5:  {211, 212, 213, 214, 215}, // Big 12
	7:  {216, 217, 218, 219, 220}, // SEC
	8:  {221, 222, 223, 224, 225}, // American
	12: {226, 227, 228, 229, 230}, // Sun Belt
	11: {231, 232, 233, 234, 235}, // Mountain West
	10: {236, 237, 238, 239, 240}, // MAC
	9:  {241, 242, 243, 244, 245}, // C-USA
}

var fcsWinLadder = []int64{247, 248, 249, 250, 251}

const notreDameHundredWinsID int64 = 246

var winStreakLadder = []struct {
	wins   int
	typeID int64
}{
	{10, 260}, {20, 261}, {30, 262}, {40, 263}, {50, 264},
	{60, 265}, {70, 266}, {80, 267}, {90, 268}, {100, 269}, {101, 270},
}

// minimumUndefeatedGames guards against stray partial schedules being treated as a season.
const minimumUndefeatedGames = 8

func sortCollegeGames(games []structs.CollegeGame) []structs.CollegeGame {
	ordered := append([]structs.CollegeGame(nil), games...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.SeasonID != b.SeasonID {
			return a.SeasonID < b.SeasonID
		}
		if a.WeekID != b.WeekID {
			return a.WeekID < b.WeekID
		}
		return a.ID < b.ID
	})
	return ordered
}

func isCollegeRegularSeasonGame(g structs.CollegeGame) bool {
	return !g.IsConferenceChampionship && !g.IsBowlGame && !g.IsPlayoffGame && !g.IsNationalChampionship
}

func isNotreDame(team string) bool {
	team = strings.TrimSpace(team)
	return strings.EqualFold(team, "ND") || strings.EqualFold(team, "Notre Dame")
}

// collegeRecordAchievements evaluates career win totals (196-251), win streaks (260-270) and
// undefeated seasons (252, 255) from every completed game. Coaches are taken from each game.
// Games must include every completed game through the season being evaluated.
func collegeRecordAchievements(games []structs.CollegeGame, standings []structs.CollegeStandings) []PendingAchievement {
	type seasonTeam struct{ season, team int }
	standingsByTeam := make(map[seasonTeam]structs.CollegeStandings)
	for _, s := range standings {
		key := seasonTeam{s.SeasonID, s.TeamID}
		if _, ok := standingsByTeam[key]; !ok {
			standingsByTeam[key] = s
		}
	}

	type coachConference struct {
		coach string
		conf  int
	}
	type seasonRecord struct {
		regular, regularBad, regularOpen int
		postBad, postOpen                int
		coach                            string
	}
	confWins := make(map[coachConference]int)
	fcsWins := make(map[string]int)
	irishWins := make(map[string]int)
	streaks := make(map[string]int)
	seasons := make(map[seasonTeam]*seasonRecord)
	var awards []PendingAchievement

	record := func(season, team int) *seasonRecord {
		key := seasonTeam{season, team}
		if seasons[key] == nil {
			seasons[key] = &seasonRecord{}
		}
		return seasons[key]
	}

	for _, game := range sortCollegeGames(games) {
		if game.IsSpringGame {
			continue
		}
		regular := isCollegeRegularSeasonGame(game)
		for _, side := range []struct {
			team  int
			coach string
		}{{game.HomeTeamID, game.HomeTeamCoach}, {game.AwayTeamID, game.AwayTeamCoach}} {
			if side.team <= 0 {
				continue
			}
			rec := record(game.SeasonID, side.team)
			if !game.GameComplete {
				if regular {
					rec.regularOpen++
				} else {
					rec.postOpen++
				}
				continue
			}
			won := (side.team == game.HomeTeamID && game.HomeTeamScore > game.AwayTeamScore) ||
				(side.team == game.AwayTeamID && game.AwayTeamScore > game.HomeTeamScore)
			if regular {
				rec.regular++
				if !won {
					rec.regularBad++
				}
			} else if !won {
				rec.postBad++
			}
			if human := humanAchievementUsername(side.coach); human != "" {
				rec.coach = human
			}
		}
		if !game.GameComplete || game.HomeTeamID <= 0 || game.AwayTeamID <= 0 || game.HomeTeamID == game.AwayTeamID {
			continue
		}

		winnerID, winnerName, winnerCoach := game.AwayTeamID, game.AwayTeam, humanAchievementUsername(game.AwayTeamCoach)
		loserCoach := humanAchievementUsername(game.HomeTeamCoach)
		tie := game.HomeTeamScore == game.AwayTeamScore
		if game.HomeTeamScore > game.AwayTeamScore {
			winnerID, winnerName, winnerCoach = game.HomeTeamID, game.HomeTeam, humanAchievementUsername(game.HomeTeamCoach)
			loserCoach = humanAchievementUsername(game.AwayTeamCoach)
		}
		homeCoach, awayCoach := humanAchievementUsername(game.HomeTeamCoach), humanAchievementUsername(game.AwayTeamCoach)
		if homeCoach != "" && strings.EqualFold(homeCoach, awayCoach) {
			continue
		}

		if tie {
			for _, coach := range []string{homeCoach, awayCoach} {
				if coach != "" {
					streaks[strings.ToLower(coach)] = 0
				}
			}
			continue
		}
		if loserCoach != "" {
			streaks[strings.ToLower(loserCoach)] = 0
		}
		if winnerCoach == "" {
			continue
		}
		coachKey := strings.ToLower(winnerCoach)

		streaks[coachKey]++
		for _, step := range winStreakLadder {
			if streaks[coachKey] == step.wins {
				addGameAchievement(&awards, winnerCoach, winnerID, game.SeasonID, step.typeID, nil)
			}
		}

		standing, hasStanding := standingsByTeam[seasonTeam{game.SeasonID, winnerID}]
		if game.IsConference || game.IsConferenceChampionship {
			conf := int(game.ConferenceID)
			if hasStanding && standing.ConferenceID > 0 {
				conf = standing.ConferenceID
			}
			if ladder, ok := collegeConferenceWinLadders[conf]; ok {
				key := coachConference{coachKey, conf}
				confWins[key]++
				awardWinLadder(&awards, winnerCoach, winnerID, game.SeasonID, confWins[key], ladder)
			}
		}
		if hasStanding && !standing.IsFBS {
			fcsWins[coachKey]++
			awardWinLadder(&awards, winnerCoach, winnerID, game.SeasonID, fcsWins[coachKey], fcsWinLadder)
		}
		if isNotreDame(winnerName) {
			irishWins[coachKey]++
			if irishWins[coachKey] == 100 {
				addGameAchievement(&awards, winnerCoach, winnerID, game.SeasonID, notreDameHundredWinsID, nil)
			}
		}
	}

	for key, rec := range seasons {
		if rec.coach == "" || rec.regular < minimumUndefeatedGames || rec.regularOpen > 0 || rec.regularBad > 0 {
			continue
		}
		addGameAchievement(&awards, rec.coach, key.team, key.season, 252, nil)
		if rec.postBad == 0 && rec.postOpen == 0 {
			addGameAchievement(&awards, rec.coach, key.team, key.season, 255, nil)
		}
	}
	return awards
}

func awardWinLadder(awards *[]PendingAchievement, coach string, teamID, seasonID, wins int, ladder []int64) {
	for i, threshold := range winTotalThresholds {
		if wins == threshold && i < len(ladder) {
			addGameAchievement(awards, coach, teamID, seasonID, ladder[i], nil)
		}
	}
}

// nflUndefeatedAchievements awards 258 (undefeated regular season) and 259 (undefeated including
// playoffs) for seasons up to throughSeasonID. staffByTeam supplies recipients; without an
// entry the last game coach is used.
func nflUndefeatedAchievements(games []structs.NFLGame, throughSeasonID int, staffByTeam map[int][]string) []PendingAchievement {
	type seasonTeam struct{ season, team int }
	type seasonRecord struct {
		regular, regularBad, regularOpen int
		postBad, postOpen                int
		coach                            string
	}
	ordered := append([]structs.NFLGame(nil), games...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.SeasonID != b.SeasonID {
			return a.SeasonID < b.SeasonID
		}
		if a.WeekID != b.WeekID {
			return a.WeekID < b.WeekID
		}
		return a.ID < b.ID
	})
	seasons := make(map[seasonTeam]*seasonRecord)
	for _, game := range ordered {
		if game.IsPreseasonGame || game.SeasonID <= 0 || game.SeasonID > throughSeasonID {
			continue
		}
		regular := !game.IsPlayoffGame && !game.IsConferenceChampionship && !game.IsSuperBowl
		for _, side := range []struct {
			team  int
			coach string
		}{{game.HomeTeamID, game.HomeTeamCoach}, {game.AwayTeamID, game.AwayTeamCoach}} {
			if side.team <= 0 {
				continue
			}
			key := seasonTeam{game.SeasonID, side.team}
			if seasons[key] == nil {
				seasons[key] = &seasonRecord{}
			}
			rec := seasons[key]
			if !game.GameComplete {
				if regular {
					rec.regularOpen++
				} else {
					rec.postOpen++
				}
				continue
			}
			won := (side.team == game.HomeTeamID && game.HomeTeamScore > game.AwayTeamScore) ||
				(side.team == game.AwayTeamID && game.AwayTeamScore > game.HomeTeamScore)
			if regular {
				rec.regular++
				if !won {
					rec.regularBad++
				}
			} else if !won {
				rec.postBad++
			}
			if human := humanAchievementUsername(side.coach); human != "" {
				rec.coach = human
			}
		}
	}

	var awards []PendingAchievement
	grant := func(key seasonTeam, rec *seasonRecord, typeID int64) {
		recipients := staffByTeam[key.team]
		if len(recipients) == 0 {
			recipients = []string{rec.coach}
		}
		for _, username := range recipients {
			addGameAchievement(&awards, username, key.team, key.season, typeID, nil)
		}
	}
	for key, rec := range seasons {
		if rec.regular < minimumUndefeatedGames || rec.regularOpen > 0 || rec.regularBad > 0 {
			continue
		}
		grant(key, rec, 258)
		if rec.postBad == 0 && rec.postOpen == 0 {
			grant(key, rec, 259)
		}
	}
	return awards
}
