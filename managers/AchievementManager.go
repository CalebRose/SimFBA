package managers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	time "time"

	"github.com/CalebRose/SimFBA/dbprovider"
	fb "github.com/CalebRose/SimFBA/firebase"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
)

type postseasonTeamSeason struct {
	season, team uint
}

type PendingAchievement struct {
	username string
	award    fb.AchievementAward
}

// achievementBatchTimeout bounds large historical batches, which write sequentially.
const achievementBatchTimeout = 15 * time.Minute

func humanAchievementUsername(username string) string {
	username = strings.TrimSpace(username)
	if strings.EqualFold(username, "ai") {
		return ""
	}
	return username
}

func AwardPendingAchievements(ctx context.Context, awards []PendingAchievement, uids map[string]string) error {
	var ready []fb.AchievementAward
	var errs []error
	missing := make(map[string]bool)
	for _, pending := range awards {
		if missing[pending.username] {
			continue
		}
		uid, found := uids[pending.username]
		if !found {
			var err error
			uid, err = fb.ResolveAchievementRecipient(ctx, pending.username)
			if err != nil {
				missing[pending.username] = true
				errs = append(errs, err)
				continue
			}
			uids[pending.username] = uid
		}
		pending.award.UserID = uid
		ready = append(ready, pending.award)
	}
	if err := fb.AwardAchievements(ctx, ready); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func collegeTeamAchievements(team structs.CollegeTeam, season uint) ([]PendingAchievement, error) {
	add := func(awards *[]PendingAchievement, username string, teamID uint, typeID int64, replacements map[string]string) {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") {
			return
		}
		*awards = append(*awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(teamID),
				Replacements: replacements,
			},
		})
	}
	var awards []PendingAchievement
	if nonD1CollegeTeams[int(team.ID)] && team.Coach != "AI" {
		add(&awards, team.Coach, team.ID, 119, nil)
	}
	return awards, nil
}

// GamePlayerUsage contains game-time identity evidence, not the current roster.
type GamePlayerUsage struct {
	PlayerID    uint
	TeamID      int
	Position    string
	Archetype   string
	QBSnaps     uint16
	StartedAtQB bool
}

type CollegeGameAchievementContext struct {
	HomeStadiumVerified *bool
	WinnerStandings     *structs.CollegeStandings
	Players             []GamePlayerUsage
	// Historical FBS status by team for the game's season; missing teams are skipped.
	TeamIsFBS map[int]bool
}

type NFLGameAchievementContext struct {
	HomeStadiumVerified *bool
	// Staff must be the event-time roster; a missing team falls back to the game coach.
	StaffByTeam map[int][]string
	Players     []GamePlayerUsage
}

var collegeHomeWinAchievements = map[int]int64{
	107: 126, 3: 148, 77: 149, 53: 150, 34: 151, 59: 152,
	78: 153, 84: 154, 67: 155, 157: 156, 158: 157,
	32: 160, 82: 161, 144: 162, 101: 163, 1: 164,
	39: 165, 15: 166, 128: 167, 71: 168, 115: 172,
	12: 173, 98: 174, 108: 315, 9: 273, 65: 274,
}

var nflHomeWinAchievements = map[int]int64{
	13: 180, 20: 181, 23: 182, 14: 183, 19: 184, 2: 185,
	8: 186, 15: 187, 30: 188, 32: 189, 31: 190, 21: 191, 17: 192,
	7: 271, 22: 272,
}

func addGameAchievement(awards *[]PendingAchievement, username string, teamID, seasonID int, typeID int64, replacements map[string]string) {
	username = strings.TrimSpace(username)
	if username == "" || strings.EqualFold(username, "ai") {
		return
	}
	for _, pending := range *awards {
		if strings.EqualFold(pending.username, username) && pending.award.TeamID == int64(teamID) &&
			pending.award.AchievementTypeID == typeID {
			return
		}
	}
	*awards = append(*awards, PendingAchievement{
		username: username,
		award: fb.AchievementAward{
			AchievementTypeID: typeID, TeamID: int64(teamID), SeasonID: int64(seasonID),
			Replacements: replacements,
		},
	})
}

func validateGameResult(homeID, awayID, homeScore, awayScore int, homeWin, awayWin bool) error {
	if homeID <= 0 || awayID <= 0 || homeID == awayID || homeScore < 0 || awayScore < 0 {
		return fmt.Errorf("invalid teams or scores")
	}
	if homeScore != awayScore && (homeWin == awayWin || homeWin != (homeScore > awayScore)) {
		return fmt.Errorf("winner flags do not match scores")
	}
	return nil
}

// collegeGameAchievements returns candidates and any missing contextual evidence.
// Callers should process candidates even when the returned error is non-nil.
func collegeGameAchievements(game structs.CollegeGame, season uint, context CollegeGameAchievementContext) ([]PendingAchievement, error) {
	if !game.GameComplete || game.IsSpringGame {
		return nil, nil
	}
	if err := validateGameResult(game.HomeTeamID, game.AwayTeamID, game.HomeTeamScore, game.AwayTeamScore, game.HomeTeamWin, game.AwayTeamWin); err != nil {
		return nil, fmt.Errorf("college game %d: %w", game.ID, err)
	}
	tie := game.HomeTeamScore == game.AwayTeamScore
	if tie && (game.IsNationalChampionship || game.IsConferenceChampionship || game.IsBowlGame || game.IsPlayoffGame) {
		return nil, fmt.Errorf("college postseason game %d is tied", game.ID)
	}
	var awards []PendingAchievement
	var errs []error
	add := func(username string, teamID int, typeID int64, replacements map[string]string) {
		addGameAchievement(&awards, username, teamID, game.SeasonID, typeID, replacements)
	}
	for _, team := range []struct {
		id                   int
		coach                string
		score, opponentScore int
	}{
		{game.HomeTeamID, game.HomeTeamCoach, game.HomeTeamScore, game.AwayTeamScore},
		{game.AwayTeamID, game.AwayTeamCoach, game.AwayTeamScore, game.HomeTeamScore},
	} {
		if team.score > 100 {
			add(team.coach, team.id, 96, nil)
		}
		if team.opponentScore > 100 {
			add(team.coach, team.id, 97, nil)
		}
		if team.score == 69 {
			add(team.coach, team.id, 169, nil)
		}
	}
	_, homeWinAchievement := collegeHomeWinAchievements[game.HomeTeamID]
	needsHomeStadium := game.HomeTeamID == 267 || game.HomeTeamID == 268 ||
		(homeWinAchievement && !tie && game.AwayTeamScore > game.HomeTeamScore)
	if !game.IsNeutral && needsHomeStadium && context.HomeStadiumVerified == nil {
		errs = append(errs, fmt.Errorf("college game %d has no home stadium evidence", game.ID))
	}
	if !game.IsNeutral && context.HomeStadiumVerified != nil && *context.HomeStadiumVerified {
		switch game.HomeTeamID {
		case 267:
			add(game.AwayTeamCoach, game.AwayTeamID, 82, nil)
		case 268:
			add(game.AwayTeamCoach, game.AwayTeamID, 84, nil)
		}
		if !tie && game.AwayTeamScore > game.HomeTeamScore {
			if id, ok := collegeHomeWinAchievements[game.HomeTeamID]; ok {
				add(game.AwayTeamCoach, game.AwayTeamID, id, nil)
			}
			if game.HomeTeamID == 98 && game.HomeTeamScore == 0 {
				add(game.AwayTeamCoach, game.AwayTeamID, 175, nil)
			}
		}
	}
	for _, player := range context.Players {
		punterStart := player.StartedAtQB && player.Position == "P"
		scramblerPlayoff := (game.IsPlayoffGame || game.IsNationalChampionship) && player.QBSnaps > 0 && player.Position == "QB" && player.Archetype == "Scrambler"
		if !punterStart && !scramblerPlayoff {
			continue
		}
		var coach string
		switch player.TeamID {
		case game.HomeTeamID:
			coach = game.HomeTeamCoach
		case game.AwayTeamID:
			coach = game.AwayTeamCoach
		default:
			errs = append(errs, fmt.Errorf("college game %d: player %d has invalid team %d", game.ID, player.PlayerID, player.TeamID))
			continue
		}
		if punterStart {
			add(coach, player.TeamID, 102, nil)
		}
		if scramblerPlayoff {
			add(coach, player.TeamID, 171, nil)
		}
	}
	if tie {
		return awards, errors.Join(errs...)
	}
	winner, loser := game.AwayTeamCoach, game.HomeTeamCoach
	winnerID, loserID := game.AwayTeamID, game.HomeTeamID
	if game.HomeTeamScore > game.AwayTeamScore {
		winner, loser = game.HomeTeamCoach, game.AwayTeamCoach
		winnerID, loserID = game.HomeTeamID, game.AwayTeamID
	}
	if strings.EqualFold(strings.TrimSpace(loser), "TuscanSota") {
		add(winner, winnerID, 110, nil)
	}
	if winnerID != loserID {
		winnerFBS, winnerKnown := context.TeamIsFBS[winnerID]
		loserFBS, loserKnown := context.TeamIsFBS[loserID]
		if winnerKnown && loserKnown && !winnerFBS && loserFBS {
			add(loser, loserID, 176, nil)
			add(winner, winnerID, 177, nil)
		}
	}
	// Underdog means Tennessee was ranked and the winner was unranked or ranked lower.
	if winnerID != 100 && loserID == 100 {
		winnerRank, tennesseeRank := game.AwayTeamRank, game.HomeTeamRank
		if game.HomeTeamID == winnerID {
			winnerRank, tennesseeRank = game.HomeTeamRank, game.AwayTeamRank
		}
		if tennesseeRank > 0 && (winnerRank == 0 || winnerRank > tennesseeRank) {
			add(winner, winnerID, 113, nil)
		}
	}
	if strings.EqualFold(strings.TrimSpace(game.GameTitle), "The Toilet Bowl") {
		add(winner, winnerID, 69, nil)
		add(loser, loserID, 63, nil)
	}
	if game.IsNationalChampionship || game.IsBowlGame || game.IsConferenceChampionship {
		if season == 0 || game.SeasonID <= 0 {
			errs = append(errs, fmt.Errorf("college game %d has no season ID or year", game.ID))
		} else {
			year := strconv.FormatUint(uint64(season), 10)
			if game.IsNationalChampionship {
				add(winner, winnerID, 1, map[string]string{"Season": year})
			}
			if game.IsBowlGame && !game.IsNationalChampionship &&
				(!game.IsPlayoffGame || strings.Contains(strings.ToLower(game.GameTitle), "bowl")) {
				bowl := strings.TrimSpace(game.GameTitle)
				if bowl == "" {
					errs = append(errs, fmt.Errorf("college bowl game %d has no title", game.ID))
				} else {
					add(winner, winnerID, 10, map[string]string{"Season": year, "Bowl Name": bowl, "Bowl": bowl})
				}
			}
			if game.IsConferenceChampionship {
				standing := context.WinnerStandings
				if standing == nil || standing.TeamID != winnerID || standing.SeasonID != game.SeasonID || strings.TrimSpace(standing.ConferenceName) == "" {
					errs = append(errs, fmt.Errorf("college game %d has no matching winner conference standings", game.ID))
				} else {
					add(winner, winnerID, 11, map[string]string{"Season": year, "Conference": strings.TrimSpace(standing.ConferenceName)})
				}
			}
		}
	}
	return awards, errors.Join(errs...)
}

func nflGameAchievements(game structs.NFLGame, season uint, context NFLGameAchievementContext) ([]PendingAchievement, error) {
	if !game.GameComplete || game.IsPreseasonGame {
		return nil, nil
	}
	if err := validateGameResult(game.HomeTeamID, game.AwayTeamID, game.HomeTeamScore, game.AwayTeamScore, game.HomeTeamWin, game.AwayTeamWin); err != nil {
		return nil, fmt.Errorf("NFL game %d: %w", game.ID, err)
	}
	tie := game.HomeTeamScore == game.AwayTeamScore
	if tie && (game.IsPlayoffGame || game.IsSuperBowl) {
		return nil, fmt.Errorf("NFL postseason game %d is tied", game.ID)
	}
	var awards []PendingAchievement
	var errs []error
	addTeam := func(teamID int, coach string, typeID int64, replacements map[string]string) {
		staff, present := context.StaffByTeam[teamID]
		if !present {
			staff = []string{coach}
		}
		seen := make(map[string]bool)
		for _, username := range staff {
			key := strings.ToLower(strings.TrimSpace(username))
			if !seen[key] {
				addGameAchievement(&awards, username, teamID, game.SeasonID, typeID, replacements)
				seen[key] = true
			}
		}
	}
	if game.IsPlayoffGame || game.IsSuperBowl {
		for _, team := range []struct {
			id    int
			coach string
		}{{game.HomeTeamID, game.HomeTeamCoach}, {game.AwayTeamID, game.AwayTeamCoach}} {
			switch team.id {
			case 3, 6, 10, 24, 31, 32:
				addTeam(team.id, team.coach, 193, nil)
			}
		}
	}
	for _, player := range context.Players {
		mattHowardStart := player.StartedAtQB && player.PlayerID == 10
		scramblerStart := player.StartedAtQB && (game.IsPlayoffGame || game.IsSuperBowl) &&
			player.Position == "QB" && player.Archetype == "Scrambler"
		if !mattHowardStart && !scramblerStart {
			continue
		}
		var coach string
		switch player.TeamID {
		case game.HomeTeamID:
			coach = game.HomeTeamCoach
		case game.AwayTeamID:
			coach = game.AwayTeamCoach
		default:
			errs = append(errs, fmt.Errorf("NFL game %d: player %d has invalid team %d", game.ID, player.PlayerID, player.TeamID))
			continue
		}
		if mattHowardStart {
			addTeam(player.TeamID, coach, 132, nil)
		}
		if scramblerStart {
			addTeam(player.TeamID, coach, 194, nil)
		}
	}
	if !tie && game.AwayTeamScore > game.HomeTeamScore && !game.IsNeutral {
		if id, ok := nflHomeWinAchievements[game.HomeTeamID]; ok && context.HomeStadiumVerified == nil {
			errs = append(errs, fmt.Errorf("NFL game %d has no home stadium evidence", game.ID))
		} else if ok && *context.HomeStadiumVerified {
			addTeam(game.AwayTeamID, game.AwayTeamCoach, id, nil)
		}
	}
	if game.IsSuperBowl {
		if season == 0 || game.SeasonID <= 0 {
			errs = append(errs, fmt.Errorf("NFL game %d has no season ID or year", game.ID))
		} else if game.HomeTeamScore > game.AwayTeamScore {
			addTeam(game.HomeTeamID, game.HomeTeamCoach, 6, map[string]string{"Season": strconv.FormatUint(uint64(season), 10)})
		} else {
			addTeam(game.AwayTeamID, game.AwayTeamCoach, 6, map[string]string{"Season": strconv.FormatUint(uint64(season), 10)})
		}
	}
	return awards, errors.Join(errs...)
}

func journeymanAchievements(standings []structs.CollegeStandings) []PendingAchievement {
	records := append([]structs.CollegeStandings(nil), standings...)
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	teamsByCoach := make(map[string]map[uint]bool)
	awarded := make(map[string]bool)
	var awards []PendingAchievement
	for _, record := range records {
		username := strings.TrimSpace(record.Coach)
		if record.TeamID == 0 || record.SeasonID == 0 ||
			username == "" || strings.EqualFold(username, "ai") {
			continue
		}
		teams := teamsByCoach[username]
		if teams == nil {
			teams = make(map[uint]bool)
			teamsByCoach[username] = teams
		}
		teams[uint(record.TeamID)] = true
		if len(teams) >= 5 && !awarded[username] {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 48, TeamID: int64(record.TeamID), SeasonID: int64(record.SeasonID),
			}})
			awarded[username] = true
		}
	}
	return awards
}

func noPlaceLikeHomeAchievements(standings []structs.CollegeStandings, games []structs.CollegeGame) []PendingAchievement {
	type seasonTeam struct{ season, team uint }
	type record struct {
		home, away int
		coach      string
		invalid    bool
	}
	records := make(map[seasonTeam]*record)
	for _, s := range standings {
		if s.TeamID != 0 && s.SeasonID != 0 {
			records[seasonTeam{uint(s.SeasonID), uint(s.TeamID)}] = &record{}
		}
	}
	for _, game := range games {
		if game.IsSpringGame || game.IsPlayoffGame || game.IsNationalChampionship || game.IsNeutral {
			continue
		}
		for _, home := range []bool{true, false} {
			teamID, username := game.AwayTeamID, game.AwayTeamCoach
			win := game.AwayTeamWin
			if home {
				teamID, username, win = game.HomeTeamID, game.HomeTeamCoach, game.HomeTeamWin
			}
			r := records[seasonTeam{uint(game.SeasonID), uint(teamID)}]
			if r == nil {
				continue
			}
			username = strings.TrimSpace(username)
			if !game.GameComplete || game.HomeTeamWin == game.AwayTeamWin ||
				username == "" || strings.EqualFold(username, "ai") ||
				(r.coach != "" && r.coach != username) {
				r.invalid = true
			}
			if r.coach == "" {
				r.coach = username
			}
			if home {
				r.home++
				if !win {
					r.invalid = true
				}
			} else {
				r.away++
				if win {
					r.invalid = true
				}
			}
		}
	}
	var awards []PendingAchievement
	for key, r := range records {
		if !r.invalid && r.home > 0 && r.away > 0 {
			awards = append(awards, PendingAchievement{username: r.coach, award: fb.AchievementAward{
				AchievementTypeID: 60, TeamID: int64(key.team), SeasonID: int64(key.season),
			}})
		}
	}
	sort.Slice(awards, func(i, j int) bool {
		if awards[i].award.SeasonID != awards[j].award.SeasonID {
			return awards[i].award.SeasonID < awards[j].award.SeasonID
		}
		return awards[i].award.TeamID < awards[j].award.TeamID
	})
	return awards
}

var collegeSweepAchievements = []struct {
	typeID    int64
	opponents []int
}{
	{158, []int{13, 128, 91}},      // Boise State, Western Michigan, SMU
	{159, []int{12, 18, 111}},      // Baylor, California, UCLA
	{302, []int{125, 17, 39}},      // Wazzu, BYU, Houston
	{303, []int{5, 45, 47}},        // Arizona, Kansas State, Kentucky
	{304, []int{10, 53, 64}},       // Auburn, LSU, Missouri
	{305, []int{34, 33, 51, 63}},   // Georgia, Mississippi State, Louisiana Tech, Fresno State
	{306, []int{128, 19, 28}},      // WMU, EMU, CMU
	{307, []int{5, 6, 118, 24}},    // Arizona, Utah, Arizona State, Colorado
	{308, []int{5, 69, 118, 24}},   // Arizona, Utah, Arizona State, Colorado
	{309, []int{115, 111, 96, 18}}, // USC, UCLA, Stanford, California
	{310, []int{82, 83, 124, 125}}, // Oregon, Oregon State, Washington, Washington State
	{311, []int{57, 30, 32}},       // Miami, Florida State, Florida
	{312, []int{66, 71, 26, 123}},  // UNC, NC State, Duke, Wake Forest
	{313, []int{142, 144, 145}},    // North Dakota, South Dakota, South Dakota State
	{314, []int{49, 50, 51}},       // Louisiana, Louisiana Tech, UL Monroe
}

// collegeSweepAchievementAwards awards a coach who beat every listed opponent with one team in one season.
func collegeSweepAchievementAwards(games []structs.CollegeGame) []PendingAchievement {
	ordered := append([]structs.CollegeGame(nil), games...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].SeasonID != ordered[j].SeasonID {
			return ordered[i].SeasonID < ordered[j].SeasonID
		}
		if ordered[i].WeekID != ordered[j].WeekID {
			return ordered[i].WeekID < ordered[j].WeekID
		}
		return ordered[i].ID < ordered[j].ID
	})
	type key struct {
		season, team int
		coach        string
	}
	beaten := make(map[key]map[int]bool)
	var awards []PendingAchievement
	for _, game := range ordered {
		if !game.GameComplete || game.IsSpringGame || game.HomeTeamScore == game.AwayTeamScore {
			continue
		}
		winnerID, loserID, coach := game.AwayTeamID, game.HomeTeamID, game.AwayTeamCoach
		if game.HomeTeamScore > game.AwayTeamScore {
			winnerID, loserID, coach = game.HomeTeamID, game.AwayTeamID, game.HomeTeamCoach
		}
		coach = humanAchievementUsername(coach)
		if coach == "" {
			continue
		}
		k := key{game.SeasonID, winnerID, strings.ToLower(coach)}
		if beaten[k] == nil {
			beaten[k] = make(map[int]bool)
		}
		beaten[k][loserID] = true
		for _, sweep := range collegeSweepAchievements {
			complete := true
			for _, opponent := range sweep.opponents {
				complete = complete && beaten[k][opponent]
			}
			if complete {
				addGameAchievement(&awards, coach, winnerID, game.SeasonID, sweep.typeID, nil)
			}
		}
	}
	return awards
}

// Guam, American Samoa and team 270 are not real D1 football schools.
var nonD1CollegeTeams = map[int]bool{267: true, 268: true, 270: true}

func nonD1Achievements(standings []structs.CollegeStandings) []PendingAchievement {
	records := append([]structs.CollegeStandings(nil), standings...)
	sort.Slice(records, func(i, j int) bool { return records[i].SeasonID < records[j].SeasonID })
	var awards []PendingAchievement
	for _, s := range records {
		if nonD1CollegeTeams[s.TeamID] && s.SeasonID != 0 {
			addGameAchievement(&awards, s.Coach, s.TeamID, s.SeasonID, 119, nil)
		}
	}
	return awards
}

func awardCompletedCollegeSeasonAchievements(standings []structs.CollegeStandings, games []structs.CollegeGame, throughSeasonID uint) error {
	seasonStandings := []structs.CollegeStandings{}
	for _, s := range standings {
		if uint(s.SeasonID) <= throughSeasonID {
			seasonStandings = append(seasonStandings, s)
		}
	}

	previousGames := []structs.CollegeGame{}
	for _, g := range games {
		if g.IsSpringGame || g.IsPlayoffGame || g.IsNationalChampionship || g.IsConferenceChampionship || g.IsBowlGame {
			continue
		}
		if uint(g.SeasonID) <= throughSeasonID {
			previousGames = append(previousGames, g)
		}
	}

	allGames := []structs.CollegeGame{}
	for _, g := range games {
		if uint(g.SeasonID) <= throughSeasonID {
			allGames = append(allGames, g)
		}
	}

	// Journeyman, No place like home, For the Lore and opponent sweep achievements
	awards := append(journeymanAchievements(seasonStandings), noPlaceLikeHomeAchievements(seasonStandings, previousGames)...)
	awards = append(awards, nonD1Achievements(seasonStandings)...)
	awards = append(awards, collegeSweepAchievementAwards(allGames)...)
	awards = append(awards, collegeRecordAchievements(allGames, seasonStandings)...)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), achievementBatchTimeout)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func professionalJourneymanAchievements(standings []structs.NFLStandings, teams []structs.NFLTeam) []PendingAchievement {
	records := append([]structs.NFLStandings(nil), standings...)
	nflTeams := make(map[uint]bool)
	for _, team := range teams {

		nflTeams[team.ID] = true

	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].SeasonID != records[j].SeasonID {
			return records[i].SeasonID < records[j].SeasonID
		}
		return records[i].TeamID < records[j].TeamID
	})
	teamsByCoach := make(map[string]map[uint]bool)
	var awards []PendingAchievement
	for _, record := range records {
		username := humanAchievementUsername(record.Coach)
		if !nflTeams[record.TeamID] || record.SeasonID == 0 || username == "" {
			continue
		}
		if teamsByCoach[username] == nil {
			teamsByCoach[username] = make(map[uint]bool)
		}
		teams := teamsByCoach[username]
		if teams[record.TeamID] {
			continue
		}
		teams[record.TeamID] = true
		if len(teams) == 5 {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 49, TeamID: int64(record.TeamID), SeasonID: int64(record.SeasonID),
			}})
		}
	}
	return awards
}

func awardHistoricalProfessionalJourneyman(teams []structs.NFLTeam, standings []structs.NFLStandings, throughSeasonID uint) error {
	if len(standings) == 0 || len(teams) == 0 {
		return nil
	}
	awards := professionalJourneymanAchievements(standings, teams)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func professsionalTradeAchievements(teams []structs.NFLTeam, seasonID int64) []PendingAchievement {
	var awards []PendingAchievement
	for _, team := range teams {
		username := humanAchievementUsername(team.NFLOwnerName)
		if team.TradesInASeason >= 5 {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 43, TeamID: int64(team.ID), SeasonID: seasonID,
			}})
		}
	}
	return awards
}

func professionalCutAchievements(teams []structs.NFLTeam, seasonID int64) []PendingAchievement {
	var awards []PendingAchievement
	for _, team := range teams {
		username := humanAchievementUsername(team.NFLOwnerName)
		if team.CutsInASeason >= 15 {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: 44, TeamID: int64(team.ID), SeasonID: seasonID,
			}})
		}
	}
	return awards
}

func awardNFLTradeCount(teams []structs.NFLTeam, seasonID int64) error {
	if len(teams) == 0 {
		return nil
	}
	awards := professsionalTradeAchievements(teams, seasonID)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))

}

func awardProfessionalCuts(teams []structs.NFLTeam, seasonID int64) error {
	if len(teams) == 0 {
		return nil
	}
	awards := professionalCutAchievements(teams, seasonID)
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func hasSeasonResults(s structs.BaseStandings) bool {
	return s.TotalWins > 0 || s.TotalLosses > 0
}

// Missing standings or an incomplete postseason field are not evidence of missed playoffs.
func missedThreePostseasons(teamID, seasonID uint, standings map[postseasonTeamSeason]structs.BaseStandings,
	qualified map[postseasonTeamSeason]bool, completeField map[uint]bool) bool {
	if seasonID <= 3 {
		return false
	}
	for prior := seasonID - 3; prior < seasonID; prior++ {
		key := postseasonTeamSeason{prior, teamID}
		s, found := standings[key]
		if !found || !hasSeasonResults(s) || !completeField[prior] || qualified[key] {
			return false
		}
	}
	return true
}

func collegeRebuilderAchievements(standings []structs.CollegeStandings, games []structs.CollegeGame, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	for _, s := range standings {
		if (s.IsFBS || s.LeagueID == 1) && s.SeasonID != 0 && s.TeamID != 0 {
			records[postseasonTeamSeason{uint(s.SeasonID), uint(s.TeamID)}] = s.BaseStandings
		}
	}
	games = append([]structs.CollegeGame(nil), games...)
	sort.Slice(games, func(i, j int) bool {
		if games[i].WeekID != games[j].WeekID {
			return games[i].WeekID < games[j].WeekID
		}
		return games[i].ID < games[j].ID
	})
	qualified := make(map[postseasonTeamSeason]bool)
	coaches := make(map[postseasonTeamSeason]string)
	completeField := make(map[uint]bool)
	for _, game := range games {
		if game.IsSpringGame || game.SeasonID <= 0 || !(game.IsPlayoffGame || game.IsNationalChampionship) ||
			strings.Contains(strings.ToLower(game.GameTitle), "toilet") {
			continue
		}
		home := postseasonTeamSeason{uint(game.SeasonID), uint(game.HomeTeamID)}
		away := postseasonTeamSeason{uint(game.SeasonID), uint(game.AwayTeamID)}
		if game.HomeTeamID == 0 || game.AwayTeamID == 0 || game.HomeTeamID == game.AwayTeamID {
			continue
		}
		if _, ok := records[home]; !ok {
			continue
		}
		if _, ok := records[away]; !ok {
			continue
		}
		for _, participant := range []struct {
			key   postseasonTeamSeason
			coach string
		}{{home, game.HomeTeamCoach}, {away, game.AwayTeamCoach}} {
			if !qualified[participant.key] {
				coaches[participant.key] = participant.coach
			}
			qualified[participant.key] = true
		}
		// The completed national championship proves the whole bracket was played.
		if game.IsNationalChampionship && game.GameComplete {
			completeField[uint(game.SeasonID)] = true
		}
	}
	return rebuilderAwards(54, seasonID, records, qualified, coaches, completeField)
}

func rebuilderAwards(typeID int64, seasonID uint, records map[postseasonTeamSeason]structs.BaseStandings,
	qualified map[postseasonTeamSeason]bool, coaches map[postseasonTeamSeason]string, completeField map[uint]bool) []PendingAchievement {
	var awards []PendingAchievement
	for key := range qualified {
		if key.season != seasonID || !missedThreePostseasons(key.team, seasonID, records, qualified, completeField) {
			continue
		}
		username := coaches[key]
		if strings.TrimSpace(username) == "" {
			username = records[key].Coach
		}
		username = humanAchievementUsername(username)
		if username != "" {
			awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(key.team), SeasonID: int64(seasonID),
			}})
		}
	}
	return awards
}

func nflRebuilderAchievements(standings []structs.NFLStandings, games []structs.NFLGame, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	for _, s := range standings {
		if s.SeasonID != 0 && s.TeamID != 0 {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	qualified := make(map[postseasonTeamSeason]bool)
	coaches := make(map[postseasonTeamSeason]string)
	completeField := make(map[uint]bool)
	for _, game := range games {
		if game.SeasonID <= 0 || !(game.IsPlayoffGame || game.IsConferenceChampionship || game.IsSuperBowl) ||
			game.HomeTeamID == 0 || game.AwayTeamID == 0 {
			continue
		}
		for _, participant := range []struct {
			key   postseasonTeamSeason
			coach string
		}{
			{postseasonTeamSeason{uint(game.SeasonID), uint(game.HomeTeamID)}, game.HomeTeamCoach},
			{postseasonTeamSeason{uint(game.SeasonID), uint(game.AwayTeamID)}, game.AwayTeamCoach},
		} {
			if _, ok := records[participant.key]; !ok {
				continue
			}
			if !qualified[participant.key] {
				coaches[participant.key] = participant.coach
			}
			qualified[participant.key] = true
		}
		if game.IsSuperBowl && game.GameComplete {
			completeField[uint(game.SeasonID)] = true
		}
	}
	return rebuilderAwards(55, seasonID, records, qualified, coaches, completeField)
}

func awardHistoricalCollegeRebuilders(standings []structs.CollegeStandings, games []structs.CollegeGame) error {
	seasons := make(map[uint]bool)
	for _, s := range standings {
		if (s.IsFBS || s.LeagueID == 1) && s.SeasonID > 3 {
			seasons[uint(s.SeasonID)] = true
		}
	}
	var seasonIDs []uint
	for seasonID := range seasons {
		seasonIDs = append(seasonIDs, seasonID)
	}
	sort.Slice(seasonIDs, func(i, j int) bool { return seasonIDs[i] < seasonIDs[j] })
	var awards []PendingAchievement
	for _, seasonID := range seasonIDs {
		awards = append(awards, collegeRebuilderAchievements(standings, games, seasonID)...)
	}
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func awardHistoricalNFLRebuilders(standings []structs.NFLStandings, games []structs.NFLGame) error {
	seasons := make(map[uint]bool)
	for _, s := range standings {
		if s.SeasonID > 3 {
			seasons[s.SeasonID] = true
		}
	}
	var seasonIDs []uint
	for seasonID := range seasons {
		seasonIDs = append(seasonIDs, seasonID)
	}
	sort.Slice(seasonIDs, func(i, j int) bool { return seasonIDs[i] < seasonIDs[j] })
	var awards []PendingAchievement
	for _, seasonID := range seasonIDs {
		awards = append(awards, nflRebuilderAchievements(standings, games, seasonID)...)
	}
	if len(awards) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return AwardPendingAchievements(ctx, awards, make(map[string]string))
}

func backfillCollegeGameAchievements(games []structs.CollegeGame, standings []structs.CollegeStandings,
	teams map[uint]structs.CollegeTeam, currentSeasonID int, usageByGame map[int][]GamePlayerUsage, award func([]PendingAchievement) error) error {
	if currentSeasonID <= 0 {
		return fmt.Errorf("cannot backfill college games without a current season")
	}

	type seasonTeam struct{ season, team int }
	years := make(map[int]int)
	conflictingYears := make(map[int]bool)
	standingsByTeam := make(map[seasonTeam]structs.CollegeStandings)
	duplicateStandings := make(map[seasonTeam]bool)
	for _, standing := range standings {
		if standing.SeasonID <= 0 || standing.SeasonID >= currentSeasonID {
			continue
		}
		if standing.Season > 0 {
			if year, ok := years[standing.SeasonID]; ok && year != standing.Season {
				conflictingYears[standing.SeasonID] = true
			} else {
				years[standing.SeasonID] = standing.Season
			}
		}
		if standing.TeamID <= 0 {
			continue
		}
		key := seasonTeam{standing.SeasonID, standing.TeamID}
		if _, ok := standingsByTeam[key]; ok {
			duplicateStandings[key] = true
		} else {
			standingsByTeam[key] = standing
		}
	}

	orderedGames := append([]structs.CollegeGame(nil), games...)
	sort.Slice(orderedGames, func(i, j int) bool {
		a, b := orderedGames[i], orderedGames[j]
		if a.SeasonID != b.SeasonID {
			return a.SeasonID < b.SeasonID
		}
		if a.WeekID != b.WeekID {
			return a.WeekID < b.WeekID
		}
		return a.ID < b.ID
	})
	var errs []error
	for _, game := range orderedGames {
		if !game.GameComplete || game.IsSpringGame || game.SeasonID >= currentSeasonID {
			continue
		}
		if game.SeasonID <= 0 {
			errs = append(errs, fmt.Errorf("college game %d has invalid season ID %d", game.ID, game.SeasonID))
			continue
		}
		var year uint
		if conflictingYears[game.SeasonID] {
			errs = append(errs, fmt.Errorf("college game %d: conflicting years for season %d", game.ID, game.SeasonID))
		} else if years[game.SeasonID] > 0 {
			year = uint(years[game.SeasonID])
		}

		var gameContext CollegeGameAchievementContext
		gameContext.Players = usageByGame[int(game.ID)]
		homeStanding, homeOK := standingsByTeam[seasonTeam{game.SeasonID, game.HomeTeamID}]
		awayStanding, awayOK := standingsByTeam[seasonTeam{game.SeasonID, game.AwayTeamID}]
		if homeOK && awayOK && !duplicateStandings[seasonTeam{game.SeasonID, game.HomeTeamID}] &&
			!duplicateStandings[seasonTeam{game.SeasonID, game.AwayTeamID}] {
			gameContext.TeamIsFBS = map[int]bool{game.HomeTeamID: homeStanding.IsFBS, game.AwayTeamID: awayStanding.IsFBS}
		}
		if game.IsConferenceChampionship && game.HomeTeamScore != game.AwayTeamScore {
			winnerID := game.AwayTeamID
			if game.HomeTeamScore > game.AwayTeamScore {
				winnerID = game.HomeTeamID
			}
			key := seasonTeam{game.SeasonID, winnerID}
			if duplicateStandings[key] {
				errs = append(errs, fmt.Errorf("college game %d: duplicate standings for team %d season %d", game.ID, winnerID, game.SeasonID))
			} else if standing, ok := standingsByTeam[key]; ok {
				gameContext.WinnerStandings = &standing
			}
		}

		if team, ok := teams[uint(game.HomeTeamID)]; ok && !game.IsNeutral {
			matchesID := game.StadiumID != 0 && team.StadiumID != 0 && game.StadiumID == team.StadiumID
			matchesName := strings.TrimSpace(game.Stadium) != "" && strings.TrimSpace(team.Stadium) != "" &&
				strings.EqualFold(strings.TrimSpace(game.Stadium), strings.TrimSpace(team.Stadium))
			if matchesID || (game.StadiumID == 0 || team.StadiumID == 0) && matchesName {
				verified := true
				gameContext.HomeStadiumVerified = &verified
			}
		}

		awards, err := collegeGameAchievements(game, year, gameContext)
		if err != nil {
			errs = append(errs, fmt.Errorf("college game %d: %w", game.ID, err))
		}
		for _, candidate := range awards {
			switch candidate.award.AchievementTypeID {
			case 82, 84, 126, 148, 149, 150, 151, 152, 153, 154, 155, 156, 157,
				160, 161, 162, 163, 164, 165, 166, 167, 168, 172, 173, 174, 175:
				log.Printf("achievement: college game %d venue award %d uses current stadium as a historical proxy", game.ID, candidate.award.AchievementTypeID)
			case 102, 171:
				log.Printf("achievement: college game %d award %d uses any QB snap as a start and the current player record as proxies", game.ID, candidate.award.AchievementTypeID)
			}
		}
		if len(awards) > 0 {
			if err := award(awards); err != nil {
				errs = append(errs, fmt.Errorf("college game %d awards: %w", game.ID, err))
			}
		}
	}
	return errors.Join(errs...)
}

type qbSnapRow struct {
	playerID uint
	gameID   int
	teamID   int
	qbSnaps  uint16
}

// qbUsageByGame turns QB snap rows into per-game usage. A QB start is any
// QB snap in the game (agreed proxy); position and archetype are current
// player-record values (also a proxy).
func qbUsageByGame(rows []qbSnapRow, participants map[int][2]int, identity func(uint) (position, archetype string, found bool)) (map[int][]GamePlayerUsage, error) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].gameID != rows[j].gameID {
			return rows[i].gameID < rows[j].gameID
		}
		return rows[i].playerID < rows[j].playerID
	})
	type rowKey struct {
		player uint
		game   int
	}
	seen := make(map[rowKey]bool)
	usage := make(map[int][]GamePlayerUsage)
	var errs []error
	for _, row := range rows {
		key := rowKey{row.playerID, row.gameID}
		if seen[key] {
			errs = append(errs, fmt.Errorf("player %d game %d: duplicate snap rows", row.playerID, row.gameID))
			continue
		}
		seen[key] = true
		position, archetype, found := identity(row.playerID)
		if !found {
			errs = append(errs, fmt.Errorf("player %d game %d: no player record for QB usage", row.playerID, row.gameID))
			continue
		}
		if position != "QB" && position != "P" {
			continue
		}
		teams, ok := participants[row.gameID]
		if !ok || (row.teamID != teams[0] && row.teamID != teams[1]) {
			errs = append(errs, fmt.Errorf("player %d game %d: team cannot be established from game stats", row.playerID, row.gameID))
			continue
		}
		usage[row.gameID] = append(usage[row.gameID], GamePlayerUsage{
			PlayerID: row.playerID, TeamID: row.teamID, Position: position, Archetype: archetype,
			QBSnaps: row.qbSnaps, StartedAtQB: true,
		})
	}
	return usage, errors.Join(errs...)
}

func collegeQBUsageByGame(players map[uint]structs.CollegePlayer, snapsByPlayer map[uint][]structs.CollegePlayerGameSnaps,
	statsByPlayer map[uint][]structs.CollegePlayerStats, games []structs.CollegeGame) (map[int][]GamePlayerUsage, error) {
	participants := make(map[int][2]int)
	for _, game := range games {
		if game.GameComplete && !game.IsSpringGame {
			participants[int(game.ID)] = [2]int{game.HomeTeamID, game.AwayTeamID}
		}
	}
	var rows []qbSnapRow
	var errs []error
	for playerID, snaps := range snapsByPlayer {
		teams := make(map[int]int)
		for _, stat := range statsByPlayer[playerID] {
			teams[stat.GameID] = int(stat.TeamID)
		}
		for _, snap := range snaps {
			if snap.QBSnaps == 0 {
				continue
			}
			if _, ok := participants[int(snap.GameID)]; !ok {
				continue
			}
			rows = append(rows, qbSnapRow{playerID, int(snap.GameID), teams[int(snap.GameID)], snap.QBSnaps})
		}
	}
	usage, err := qbUsageByGame(rows, participants, func(id uint) (string, string, bool) {
		player, found := players[id]
		return player.Position, player.Archetype, found
	})
	if err != nil {
		errs = append(errs, err)
	}
	return usage, errors.Join(errs...)
}

func nflQBUsageByGame(players map[uint]structs.NFLPlayer, snapsByPlayer map[uint][]structs.NFLPlayerGameSnaps,
	statsByPlayer map[uint][]structs.NFLPlayerStats, games []structs.NFLGame) (map[int][]GamePlayerUsage, error) {
	participants := make(map[int][2]int)
	for _, game := range games {
		if game.GameComplete && !game.IsPreseasonGame {
			participants[int(game.ID)] = [2]int{game.HomeTeamID, game.AwayTeamID}
		}
	}
	var rows []qbSnapRow
	for playerID, snaps := range snapsByPlayer {
		teams := make(map[int]int)
		for _, stat := range statsByPlayer[playerID] {
			teams[stat.GameID] = int(stat.TeamID)
		}
		for _, snap := range snaps {
			if snap.QBSnaps == 0 {
				continue
			}
			if _, ok := participants[int(snap.GameID)]; !ok {
				continue
			}
			rows = append(rows, qbSnapRow{playerID, int(snap.GameID), teams[int(snap.GameID)], snap.QBSnaps})
		}
	}
	return qbUsageByGame(rows, participants, func(id uint) (string, string, bool) {
		player, found := players[id]
		return player.Position, player.Archetype, found
	})
}

// collegePunterQBGameAchievements awards ID 103 to each game coach whose team
// used the same punter at QB in at least 12 games in one season.
func collegePunterQBGameAchievements(games []structs.CollegeGame, usageByGame map[int][]GamePlayerUsage, currentSeasonID int) []PendingAchievement {
	type key struct {
		player       uint
		season, team int
		coach        string
	}
	counts := make(map[key]int)
	for _, game := range games {
		if !game.GameComplete || game.IsSpringGame || game.SeasonID <= 0 || game.SeasonID >= currentSeasonID {
			continue
		}
		for _, player := range usageByGame[int(game.ID)] {
			if player.Position != "P" || player.QBSnaps == 0 {
				continue
			}
			coach := game.AwayTeamCoach
			if player.TeamID == game.HomeTeamID {
				coach = game.HomeTeamCoach
			} else if player.TeamID != game.AwayTeamID {
				continue
			}
			counts[key{player.PlayerID, game.SeasonID, player.TeamID, strings.ToLower(strings.TrimSpace(coach))}]++
		}
	}
	keys := make([]key, 0, len(counts))
	for k, n := range counts {
		if n >= 12 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].season != keys[j].season {
			return keys[i].season < keys[j].season
		}
		if keys[i].team != keys[j].team {
			return keys[i].team < keys[j].team
		}
		return keys[i].player < keys[j].player
	})
	var awards []PendingAchievement
	for _, k := range keys {
		addGameAchievement(&awards, k.coach, k.team, k.season, 103, nil)
	}
	return awards
}

func nflPlayerMapWithRetired(players []structs.NFLPlayer, retired []structs.NFLRetiredPlayer) map[uint]structs.NFLPlayer {
	playerMap := MakeNFLPlayerMap(players)
	for _, r := range retired {
		if _, ok := playerMap[r.ID]; !ok {
			record := structs.NFLPlayer{BasePlayer: r.BasePlayer, PlayerID: r.PlayerID, TeamID: r.TeamID}
			record.ID = r.ID
			playerMap[r.ID] = record
		}
	}
	return playerMap
}

// backfillNFLGameAchievements evaluates completed NFL games before the current
// season. Staff history does not exist, so team awards go to the game coach
// only, and home venues use the current team stadium as a proxy.
func backfillNFLGameAchievements(games []structs.NFLGame, standings []structs.NFLStandings, teams map[uint]structs.NFLTeam,
	currentSeasonID int, usageByGame map[int][]GamePlayerUsage, award func([]PendingAchievement) error) error {
	if currentSeasonID <= 0 {
		return fmt.Errorf("cannot backfill NFL games without a current season")
	}
	years := make(map[int]uint)
	conflictingYears := make(map[int]bool)
	for _, standing := range standings {
		season := int(standing.SeasonID)
		if season <= 0 || season >= currentSeasonID || standing.Season == 0 {
			continue
		}
		if year, ok := years[season]; ok && year != standing.Season {
			conflictingYears[season] = true
		} else {
			years[season] = standing.Season
		}
	}
	orderedGames := append([]structs.NFLGame(nil), games...)
	sort.Slice(orderedGames, func(i, j int) bool {
		a, b := orderedGames[i], orderedGames[j]
		if a.SeasonID != b.SeasonID {
			return a.SeasonID < b.SeasonID
		}
		if a.WeekID != b.WeekID {
			return a.WeekID < b.WeekID
		}
		return a.ID < b.ID
	})
	var errs []error
	for _, game := range orderedGames {
		if !game.GameComplete || game.IsPreseasonGame || game.SeasonID >= currentSeasonID {
			continue
		}
		if game.SeasonID <= 0 {
			errs = append(errs, fmt.Errorf("NFL game %d has invalid season ID %d", game.ID, game.SeasonID))
			continue
		}
		var year uint
		if conflictingYears[game.SeasonID] {
			errs = append(errs, fmt.Errorf("NFL game %d: conflicting years for season %d", game.ID, game.SeasonID))
		} else {
			year = years[game.SeasonID]
		}
		gameContext := NFLGameAchievementContext{Players: usageByGame[int(game.ID)]}
		if team, ok := teams[uint(game.HomeTeamID)]; ok && !game.IsNeutral {
			matchesID := game.StadiumID != 0 && team.StadiumID != 0 && game.StadiumID == team.StadiumID
			matchesName := strings.TrimSpace(game.Stadium) != "" && strings.TrimSpace(team.Stadium) != "" &&
				strings.EqualFold(strings.TrimSpace(game.Stadium), strings.TrimSpace(team.Stadium))
			if matchesID || (game.StadiumID == 0 || team.StadiumID == 0) && matchesName {
				verified := true
				gameContext.HomeStadiumVerified = &verified
			}
		}
		awards, err := nflGameAchievements(game, year, gameContext)
		if err != nil {
			errs = append(errs, fmt.Errorf("NFL game %d: %w", game.ID, err))
		}
		for _, candidate := range awards {
			switch id := candidate.award.AchievementTypeID; {
			case id == 6 || id >= 180 && id <= 193:
				log.Printf("achievement: NFL game %d award %d goes to the game coach only; owner, GM and assistant history is unavailable", game.ID, id)
			case id == 132 || id == 194:
				log.Printf("achievement: NFL game %d award %d uses any QB snap as a start and the current player record as proxies", game.ID, id)
			}
		}
		if len(awards) > 0 {
			if err := award(awards); err != nil {
				errs = append(errs, fmt.Errorf("NFL game %d awards: %w", game.ID, err))
			}
		}
	}
	return errors.Join(errs...)
}

const seasonLongSnapThreshold = 552

// collegeSeasonUsageAchievements awards IDs 143-147 from regular-season snaps and
// passing yards. Position and archetype come from the supplied player records,
// which hold current (or retired) values and are therefore a labeled proxy for
// the season being scanned. The coach is the season's standings coach, also a proxy.
func collegeSeasonUsageAchievements(players map[uint]structs.CollegePlayer, snapsByPlayer map[uint][]structs.CollegePlayerGameSnaps,
	statsByPlayer map[uint][]structs.CollegePlayerStats, games []structs.CollegeGame, standings []structs.CollegeStandings,
	currentSeasonID int) ([]PendingAchievement, error) {
	if currentSeasonID <= 0 {
		return nil, fmt.Errorf("cannot evaluate season usage without a current college season")
	}
	gamesByID := make(map[int]structs.CollegeGame, len(games))
	for _, game := range games {
		if game.GameComplete && !game.IsSpringGame && !game.IsConferenceChampionship && !game.IsBowlGame &&
			!game.IsPlayoffGame && !game.IsNationalChampionship {
			gamesByID[int(game.ID)] = game
		}
	}
	type seasonTeam struct{ season, team int }
	coaches := make(map[seasonTeam]string)
	ambiguous := make(map[seasonTeam]bool)
	for _, standing := range standings {
		key := seasonTeam{standing.SeasonID, standing.TeamID}
		if _, ok := coaches[key]; ok {
			ambiguous[key] = true
		}
		coaches[key] = standing.Coach
	}

	type usageKey struct {
		player       uint
		season, team int
	}
	type usage struct {
		snaps        map[string]int
		passingYards int
	}
	totals := make(map[usageKey]*usage)
	var errs []error
	playerIDs := make([]uint, 0, len(snapsByPlayer))
	for id := range snapsByPlayer {
		playerIDs = append(playerIDs, id)
	}
	sort.Slice(playerIDs, func(i, j int) bool { return playerIDs[i] < playerIDs[j] })

	for _, playerID := range playerIDs {
		player, found := players[playerID]
		if !found {
			errs = append(errs, fmt.Errorf("player %d: no player record for season usage", playerID))
			continue
		}
		if player.Position != "QB" && player.Position != "P" {
			continue
		}
		statGames := make(map[int]structs.CollegePlayerStats)
		for _, stat := range statsByPlayer[playerID] {
			if stat.GameType != 0 && stat.GameType != 2 {
				continue
			}
			if _, dup := statGames[stat.GameID]; dup {
				errs = append(errs, fmt.Errorf("player %d game %d: duplicate stat rows", playerID, stat.GameID))
				continue
			}
			statGames[stat.GameID] = stat
		}
		seenSnaps := make(map[int]bool)
		for _, snap := range snapsByPlayer[playerID] {
			game, ok := gamesByID[int(snap.GameID)]
			if !ok || game.SeasonID >= currentSeasonID {
				continue
			}
			if seenSnaps[int(snap.GameID)] {
				errs = append(errs, fmt.Errorf("player %d game %d: duplicate snap rows", playerID, snap.GameID))
				continue
			}
			seenSnaps[int(snap.GameID)] = true
			if int(snap.SeasonID) != game.SeasonID {
				errs = append(errs, fmt.Errorf("player %d game %d: snap season %d does not match game season %d", playerID, snap.GameID, snap.SeasonID, game.SeasonID))
				continue
			}
			stat, hasStat := statGames[int(snap.GameID)]
			teamID := int(stat.TeamID)
			if !hasStat || (teamID != game.HomeTeamID && teamID != game.AwayTeamID) {
				errs = append(errs, fmt.Errorf("player %d game %d: team cannot be established from game stats", playerID, snap.GameID))
				continue
			}
			key := usageKey{playerID, game.SeasonID, teamID}
			u := totals[key]
			if u == nil {
				u = &usage{snaps: make(map[string]int)}
				totals[key] = u
			}
			u.snaps["QB"] += int(snap.QBSnaps)
			u.snaps["RB"] += int(snap.RBSnaps)
			u.snaps["TE"] += int(snap.TESnaps)
			u.passingYards += int(stat.PassingYards)
		}
	}

	keys := make([]usageKey, 0, len(totals))
	for key := range totals {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].season != keys[j].season {
			return keys[i].season < keys[j].season
		}
		if keys[i].team != keys[j].team {
			return keys[i].team < keys[j].team
		}
		return keys[i].player < keys[j].player
	})
	var awards []PendingAchievement
	for _, key := range keys {
		u := totals[key]
		player := players[key.player]
		isQB := player.Position == "QB"
		var typeIDs []int64
		if isQB && player.Archetype == "Scrambler" && u.snaps["RB"] >= seasonLongSnapThreshold {
			typeIDs = append(typeIDs, 143)
		}
		if player.Position == "P" && u.snaps["QB"] >= seasonLongSnapThreshold {
			typeIDs = append(typeIDs, 144)
		}
		if isQB && player.Archetype == "Pocket" && u.snaps["TE"] >= seasonLongSnapThreshold {
			typeIDs = append(typeIDs, 145)
		}
		if isQB && u.snaps["QB"] >= seasonLongSnapThreshold {
			if player.Archetype == "Scrambler" && u.passingYards >= 2000 {
				typeIDs = append(typeIDs, 146)
			}
			if player.Archetype == "Pocket" && u.passingYards >= 4000 {
				typeIDs = append(typeIDs, 147)
			}
		}
		if len(typeIDs) == 0 {
			continue
		}
		standingKey := seasonTeam{key.season, key.team}
		if ambiguous[standingKey] {
			errs = append(errs, fmt.Errorf("season %d team %d: duplicate standings, cannot attribute player %d achievements", key.season, key.team, key.player))
			continue
		}
		coach, ok := coaches[standingKey]
		if !ok {
			errs = append(errs, fmt.Errorf("season %d team %d: no standings coach for player %d achievements", key.season, key.team, key.player))
			continue
		}
		for _, typeID := range typeIDs {
			log.Printf("achievement: college season usage %d for player %d season %d team %d uses current position/archetype and standings coach as proxies", typeID, key.player, key.season, key.team)
			addGameAchievement(&awards, coach, key.team, key.season, typeID, nil)
		}
	}
	return awards, errors.Join(errs...)
}

// awardRecruitingAchievements gives 170 to a human coach who signed more than 11 QBs in one class.
func awardRecruitingAchievements(team structs.CollegeTeam, seasonID int, recruits []structs.Recruit) []PendingAchievement {
	qbs := 0
	for _, recruit := range recruits {
		if recruit.IsSigned && recruit.Position == "QB" {
			qbs++
		}
	}
	var awards []PendingAchievement
	if qbs > 11 {
		addGameAchievement(&awards, team.Coach, int(team.ID), seasonID, 170, nil)
	}
	return awards
}

func rewardRecruitingAchievements(team structs.CollegeTeam, seasonID int, recruits []structs.Recruit) {
	awards := awardRecruitingAchievements(team, seasonID, recruits)
	if len(awards) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := AwardPendingAchievements(ctx, awards, make(map[string]string))
	cancel()
	if err != nil {
		log.Printf("achievement: recruiting team %d: %v", team.ID, err)
	}
}

func BackfillAchievements() error {
	ts := GetTimestamp()
	if ts.CollegeSeasonID <= 0 {
		return fmt.Errorf("cannot backfill achievements without a current college season")
	}
	collegeTeams := GetAllCollegeTeams()
	collegeTeamMap := MakeCollegeTeamMap(collegeTeams)
	nflTeams := GetAllNFLTeams()
	nflStandings := repository.FindAllNFLStandingsRecords(repository.StandingsQuery{})
	db := dbprovider.GetInstance().GetDB()
	var collegeGames []structs.CollegeGame
	if err := db.Find(&collegeGames).Error; err != nil {
		return fmt.Errorf("load college games: %w", err)
	}
	var collegeStandings []structs.CollegeStandings
	if err := db.Find(&collegeStandings).Error; err != nil {
		return fmt.Errorf("load college standings: %w", err)
	}
	collegePlayers := repository.FindAllCollegePlayers(repository.PlayerQuery{})
	historicCollegePlayers := GetAllHistoricCollegePlayers()
	collegePlayerMap := MakeCollegePlayerMap(MakeFullCollegePlayerList(collegePlayers, historicCollegePlayers))
	collegePlayerStatsMap := MakeCollegePlayerStatsMap(repository.FindCollegePlayerGameStatsRecords("", "", "", ""))
	collegePlayerGameSnapsMap := MakeCollegePlayerGameSnapsMap(repository.FindCollegePlayerGameSnapsRecords("", "", "", ""))

	uids := make(map[string]string)
	var errs []error
	if ts.CollegeSeasonID > 1 {
		if err := awardCompletedCollegeSeasonAchievements(collegeStandings, collegeGames, uint(ts.CollegeSeasonID)-1); err != nil {
			errs = append(errs, fmt.Errorf("historical college season achievements: %w", err))
		}
		if err := awardHistoricalCollegeRebuilders(collegeStandings, collegeGames); err != nil {
			errs = append(errs, fmt.Errorf("historical college rebuilder: %w", err))
		}
	}
	if ts.NFLSeasonID > 1 {
		if err := awardHistoricalProfessionalJourneyman(nflTeams, nflStandings, uint(ts.NFLSeasonID)-1); err != nil {
			errs = append(errs, fmt.Errorf("historical professional journeyman: %w", err))
		}

		if cutErr := awardProfessionalCuts(nflTeams, int64(ts.NFLSeasonID)-1); cutErr != nil {
			errs = append(errs, fmt.Errorf("historical professional cuts: %w", cutErr))
		}

		if tradeErr := awardNFLTradeCount(nflTeams, int64(ts.NFLSeasonID)-1); tradeErr != nil {
			errs = append(errs, fmt.Errorf("historical professional trades: %w", tradeErr))
		}
	}

	for _, team := range collegeTeams {
		awards, err := collegeTeamAchievements(team, uint(ts.CollegeSeasonID))
		if err != nil {
			errs = append(errs, fmt.Errorf("college team achievements: %w", err))
		}
		if len(awards) == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), achievementBatchTimeout)
		err = AwardPendingAchievements(ctx, awards, uids)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("college team %d: %w", team.ID, err))
		}
	}

	usageAwards, err := collegeSeasonUsageAchievements(collegePlayerMap, collegePlayerGameSnapsMap, collegePlayerStatsMap,
		collegeGames, collegeStandings, ts.CollegeSeasonID)
	if err != nil {
		errs = append(errs, fmt.Errorf("college season usage achievements: %w", err))
	}
	if len(usageAwards) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), achievementBatchTimeout)
		err = AwardPendingAchievements(ctx, usageAwards, uids)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("college season usage awards: %w", err))
		}
	}

	awardBatch := func(awards []PendingAchievement) error {
		ctx, cancel := context.WithTimeout(context.Background(), achievementBatchTimeout)
		defer cancel()
		return AwardPendingAchievements(ctx, awards, uids)
	}
	collegeUsage, err := collegeQBUsageByGame(collegePlayerMap, collegePlayerGameSnapsMap, collegePlayerStatsMap, collegeGames)
	if err != nil {
		errs = append(errs, fmt.Errorf("college QB usage: %w", err))
	}
	if awards := collegePunterQBGameAchievements(collegeGames, collegeUsage, ts.CollegeSeasonID); len(awards) > 0 {
		if err := awardBatch(awards); err != nil {
			errs = append(errs, fmt.Errorf("college punter at QB awards: %w", err))
		}
	}
	if err := backfillCollegeGameAchievements(collegeGames, collegeStandings, collegeTeamMap, ts.CollegeSeasonID, collegeUsage, awardBatch); err != nil {
		errs = append(errs, err)
	}

	if ts.NFLSeasonID > 1 {
		nflGames := repository.FindNFLGamesRecords(repository.GamesQuery{})
		if err := awardHistoricalNFLRebuilders(nflStandings, nflGames); err != nil {
			errs = append(errs, fmt.Errorf("historical NFL rebuilder: %w", err))
		}
		if err := awardBatch(nflUndefeatedAchievements(nflGames, ts.NFLSeasonID-1, nil)); err != nil {
			errs = append(errs, fmt.Errorf("historical NFL undefeated seasons: %w", err))
		}
		nflPlayerMap := nflPlayerMapWithRetired(GetAllNFLPlayers(), GetAllRetiredPlayers())
		nflStatsMap := MakeNFLPlayerStatsMap(repository.FindProPlayerGameStatsRecords("", "", "", ""))
		nflSnapsMap := MakeNFLPlayerGameSnapsMap(repository.FindNFLPlayerGameSnapsRecords("", "", "", ""))
		nflUsage, err := nflQBUsageByGame(nflPlayerMap, nflSnapsMap, nflStatsMap, nflGames)
		if err != nil {
			errs = append(errs, fmt.Errorf("NFL QB usage: %w", err))
		}
		if err := backfillNFLGameAchievements(nflGames, nflStandings, MakeNFLTeamMap(nflTeams), ts.NFLSeasonID, nflUsage, awardBatch); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func topRecruitingClassAchievements(profiles []structs.RecruitingTeamProfile, seasonID, season uint) []PendingAchievement {
	profiles = append([]structs.RecruitingTeamProfile(nil), profiles...)
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].CompositeScore > profiles[j].CompositeScore
	})
	var awards []PendingAchievement
	for i, profile := range profiles {
		if i >= 25 {
			break
		}
		username := humanAchievementUsername(profile.Recruiter)
		if !profile.IsUserTeam || username == "" || profile.TeamID == 0 {
			continue
		}
		awards = append(awards, PendingAchievement{username: username, award: fb.AchievementAward{
			AchievementTypeID: 37, TeamID: int64(profile.TeamID), SeasonID: int64(seasonID),
			Replacements: map[string]string{"Season": strconv.FormatUint(uint64(season), 10)},
		}})
	}
	return awards
}

func professionalStaffAchievements(team structs.NFLTeam, seasonID uint, typeID int64, replacements map[string]string) []PendingAchievement {
	seen := make(map[string]bool)
	var awards []PendingAchievement
	for _, username := range []string{team.NFLOwnerName, team.NFLGMName, team.NFLAssistantName, team.Coach} {
		username = strings.TrimSpace(username)
		if username == "" || strings.EqualFold(username, "ai") || seen[username] {
			continue
		}
		seen[username] = true
		awards = append(awards, PendingAchievement{
			username: username,
			award: fb.AchievementAward{
				AchievementTypeID: typeID, TeamID: int64(team.ID), SeasonID: int64(seasonID),
				Replacements: replacements,
			},
		})
	}
	return awards
}

func eliteRosterAchievements(teams []structs.NFLTeam, players []structs.NFLPlayer, seasonID uint) []PendingAchievement {
	elite := make(map[uint]bool)
	for _, player := range players {
		if player.TeamID != 0 && player.Overall >= 90 && !player.IsPracticeSquad && !player.IsFreeAgent && !player.IsWaived {
			elite[uint(player.TeamID)] = true
		}
	}
	var awards []PendingAchievement
	for _, team := range teams {
		if elite[team.ID] {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 30, nil)...)
		}
	}
	return awards
}

func professionalRebuilderAchievements(standings []structs.NFLStandings, games []structs.NFLGame, teams []structs.NFLTeam, seasonID uint) []PendingAchievement {
	records := make(map[postseasonTeamSeason]structs.BaseStandings)
	nflTeams := make(map[uint]bool)
	for _, team := range teams {
		nflTeams[team.ID] = true
	}
	for _, s := range standings {
		if s.SeasonID != 0 && nflTeams[s.TeamID] {
			records[postseasonTeamSeason{s.SeasonID, s.TeamID}] = s.BaseStandings
		}
	}
	qualified := make(map[postseasonTeamSeason]bool)
	completeField := make(map[uint]bool)
	for _, matchup := range games {
		if !(matchup.IsPlayoffGame || matchup.IsConferenceChampionship || matchup.IsSuperBowl) || matchup.HomeTeamID == 0 ||
			matchup.AwayTeamID == 0 || matchup.HomeTeamID == matchup.AwayTeamID {
			continue
		}
		for _, id := range []int{matchup.HomeTeamID, matchup.AwayTeamID} {
			key := postseasonTeamSeason{uint(matchup.SeasonID), uint(id)}
			if _, ok := records[key]; ok {
				qualified[key] = true
			}
		}
		// A completed Super Bowl proves the whole bracket was played.
		if matchup.IsSuperBowl && matchup.GameComplete {
			completeField[uint(matchup.SeasonID)] = true
		}
	}
	var awards []PendingAchievement
	for _, team := range teams {
		key := postseasonTeamSeason{seasonID, team.ID}
		if qualified[key] &&
			missedThreePostseasons(team.ID, seasonID, records, qualified, completeField) {
			awards = append(awards, professionalStaffAchievements(team, seasonID, 55, nil)...)
		}
	}
	return awards
}

// HandlePostSeasonAchievements runs before recruiting scores are reset. Failures are
// returned for logging; migration deliberately continues even if awards fail.
func HandlePostSeasonAchievements(ts structs.Timestamp) error {
	if ts.CollegeSeasonID == 0 || ts.Season == 0 {
		return fmt.Errorf("missing postseason season ID or year")
	}
	db := dbprovider.GetInstance().GetDB()
	uids := make(map[string]string)
	var errs []error
	award := func(label string, awards []PendingAchievement, err error) {
		if err == nil && len(awards) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), achievementBatchTimeout)
			err = AwardPendingAchievements(ctx, awards, uids)
			cancel()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
		}
	}
	var profiles []structs.RecruitingTeamProfile
	err := db.Find(&profiles).Error
	award("top recruiting classes", topRecruitingClassAchievements(profiles, uint(ts.CollegeSeasonID), uint(ts.Season)), err)

	var teams []structs.NFLTeam
	teamErr := db.Find(&teams).Error
	var players []structs.NFLPlayer
	playerErr := db.Where("overall >= ?", 45).Find(&players).Error
	award("elite professional rosters", eliteRosterAchievements(teams, players, uint(ts.NFLSeasonID)), errors.Join(teamErr, playerErr))

	var proStandings []structs.NFLStandings
	proErr := db.Where("season_id <= ?", ts.NFLSeasonID).Find(&proStandings).Error
	var proGames []structs.NFLGame
	proGameErr := db.Where("season_id <= ? AND (is_playoff_game = ? OR is_conference_championship = ? OR is_super_bowl = ?)",
		ts.NFLSeasonID, true, true, true).Find(&proGames).Error
	award("professional journeyman", professionalJourneymanAchievements(proStandings, teams), errors.Join(proErr, teamErr, proGameErr))

	if ts.CollegeSeasonID > 3 {
		first := ts.CollegeSeasonID - 3
		var collegeStandings []structs.CollegeStandings
		collegeErr := db.Where("season_id BETWEEN ? AND ? AND is_fbs = ?", first, ts.CollegeSeasonID, true).Find(&collegeStandings).Error
		var games []structs.CollegeGame
		gameErr := db.Where("season_id BETWEEN ? AND ? AND (is_playoff_game = ? OR is_national_championship = ?)", first, ts.CollegeSeasonID, true, true).Find(&games).Error
		award("college rebuilder", collegeRebuilderAchievements(collegeStandings, games, uint(ts.CollegeSeasonID)), errors.Join(collegeErr, gameErr))
	}
	if ts.NFLSeasonID > 3 {
		award("professional rebuilder", professionalRebuilderAchievements(proStandings, proGames, teams, uint(ts.NFLSeasonID)), errors.Join(proErr, teamErr, proGameErr))
	}

	var recordGames []structs.CollegeGame
	recordGameErr := db.Where("is_spring_game = ?", false).Find(&recordGames).Error
	var recordStandings []structs.CollegeStandings
	recordStandingsErr := db.Find(&recordStandings).Error
	award("college records and streaks", collegeRecordAchievements(recordGames, recordStandings), errors.Join(recordGameErr, recordStandingsErr))

	var seasonGames []structs.NFLGame
	seasonGameErr := db.Where("season_id = ?", ts.NFLSeasonID).Find(&seasonGames).Error
	staff := make(map[int][]string)
	for _, team := range teams {
		for _, awardRow := range professionalStaffAchievements(team, uint(ts.NFLSeasonID), 259, nil) {
			staff[int(team.ID)] = append(staff[int(team.ID)], awardRow.username)
		}
	}
	award("professional undefeated seasons", nflUndefeatedAchievements(seasonGames, ts.NFLSeasonID, staff), errors.Join(seasonGameErr, teamErr))
	return errors.Join(errs...)
}

func expensiveContractAchievements(team structs.NFLTeam, seasonID uint, length int, salaries [10]float64) ([]PendingAchievement, error) {
	if length < 1 || length > 5 {
		return nil, fmt.Errorf("invalid contract length %d for team %d", length, team.ID)
	}
	// salaries holds five base salaries followed by five bonuses, in millions.
	var total float64
	for i := 0; i < length; i++ {
		for _, salary := range []float64{salaries[i], salaries[i+5]} {
			if math.IsNaN(salary) || math.IsInf(salary, 0) || salary < 0 {
				return nil, fmt.Errorf("invalid salary for team %d", team.ID)
			}
			total += salary
		}
	}
	var awards []PendingAchievement
	if total > 50 {
		awards = append(awards, professionalStaffAchievements(team, seasonID, 122, nil)...)
	}
	if total > 100 {
		awards = append(awards, professionalStaffAchievements(team, seasonID, 123, nil)...)
	}
	return awards, nil
}

// remainingContractValue sums the base salary and bonus of every contract year, in millions.
func remainingContractValue(c structs.NFLContract) float64 {
	years := [][2]float64{{c.Y1BaseSalary, c.Y1Bonus}, {c.Y2BaseSalary, c.Y2Bonus}, {c.Y3BaseSalary, c.Y3Bonus},
		{c.Y4BaseSalary, c.Y4Bonus}, {c.Y5BaseSalary, c.Y5Bonus}}
	var total float64
	for i := 0; i < c.ContractLength && i < len(years); i++ {
		total += years[i][0] + years[i][1]
	}
	return total
}

// expensiveCutAchievementIDs returns 128 (>= $30M remaining) and 131 (>= $50M remaining).
func expensiveCutAchievementIDs(remaining float64) []int64 {
	var ids []int64
	if remaining >= 30 {
		ids = append(ids, 128)
	}
	if remaining >= 50 {
		ids = append(ids, 131)
	}
	return ids
}

func rewardExpensiveContract(team structs.NFLTeam, seasonID uint, length int, salaries [10]float64) {
	awards, err := expensiveContractAchievements(team, seasonID, length, salaries)
	if err == nil && len(awards) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = AwardPendingAchievements(ctx, awards, make(map[string]string))
		cancel()
	}
	if err != nil {
		log.Printf("achievement: expensive contract team %d: %v", team.ID, err)
	}
}
