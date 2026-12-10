package managers

import (
	"fmt"
	"strings"
	"testing"

	"github.com/CalebRose/SimFBA/structs"
)

func findGameAward(awards []PendingAchievement, username string, id int64) *PendingAchievement {
	for i := range awards {
		if awards[i].username == username && awards[i].award.AchievementTypeID == id {
			return &awards[i]
		}
	}
	return nil
}

func TestBackfillCollegeGameAchievements(t *testing.T) {
	first := structs.CollegeGame{
		SeasonID: 1, WeekID: 1, GameComplete: true, HomeTeamID: 10, AwayTeamID: 20,
		HomeTeamCoach: "first", AwayTeamCoach: "away", HomeTeamScore: 69, AwayTeamScore: 7,
		HomeTeamWin: true, IsNationalChampionship: true,
	}
	first.ID = 1
	second := structs.CollegeGame{
		SeasonID: 2, WeekID: 2, GameComplete: true, HomeTeamID: 98, AwayTeamID: 20,
		HomeTeamCoach: "home", AwayTeamCoach: "second", HomeTeamScore: 3, AwayTeamScore: 69,
		AwayTeamWin: true, Stadium: "Carter Stadium",
	}
	second.ID = 2
	current := second
	current.ID, current.SeasonID = 3, 3
	spring := first
	spring.ID, spring.IsSpringGame = 4, true
	standings := []structs.CollegeStandings{
		{SeasonID: 1, Season: 2021, TeamID: 10},
		{SeasonID: 2, Season: 2022, TeamID: 98},
	}
	teams := map[uint]structs.CollegeTeam{98: {BaseTeam: structs.BaseTeam{Stadium: "Carter Stadium"}}}
	var batches [][]PendingAchievement
	err := backfillCollegeGameAchievements([]structs.CollegeGame{current, second, spring, first}, standings, teams, 3, nil, func(awards []PendingAchievement) error {
		batches = append(batches, awards)
		if len(batches) == 1 {
			return fmt.Errorf("simulated write failure")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "simulated write failure") {
		t.Fatalf("expected write error: %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("expected only prior completed nonspring games, got %d batches", len(batches))
	}
	champion := findGameAward(batches[0], "first", 1)
	if champion == nil || champion.award.Replacements["Season"] != "2021" {
		t.Fatalf("incorrect chronological champion award: %+v", batches[0])
	}
	if findGameAward(batches[1], "second", 174) == nil || findGameAward(batches[1], "second", 169) == nil {
		t.Fatalf("missing stadium proxy or score award: %+v", batches[1])
	}
}

func TestBackfillCollegeGameAchievementsPartialEvidence(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 2, GameComplete: true, HomeTeamID: 98, AwayTeamID: 20,
		HomeTeamScore: 3, AwayTeamScore: 69, AwayTeamWin: true, AwayTeamCoach: "coach",
		IsConferenceChampionship: true,
	}
	standings := []structs.CollegeStandings{
		{SeasonID: 2, Season: 2022, TeamID: 20, ConferenceName: "SEC"},
		{SeasonID: 2, Season: 2023, TeamID: 20, ConferenceName: "SEC"},
	}
	var got []PendingAchievement
	err := backfillCollegeGameAchievements([]structs.CollegeGame{game}, standings, nil, 3, nil, func(awards []PendingAchievement) error {
		got = append(got, awards...)
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "conflicting years") ||
		!strings.Contains(err.Error(), "duplicate standings") || !strings.Contains(err.Error(), "home stadium") {
		t.Fatalf("expected conflicting historical evidence errors: %v", err)
	}
	if findGameAward(got, "coach", 169) == nil || findGameAward(got, "coach", 11) != nil || findGameAward(got, "coach", 174) != nil {
		t.Fatalf("partial award lost or unsupported award produced: %+v", got)
	}
	game.IsNeutral = true
	got = nil
	err = backfillCollegeGameAchievements([]structs.CollegeGame{game}, standings[:1], nil, 3, nil, func(awards []PendingAchievement) error {
		got = append(got, awards...)
		return nil
	})
	conference := findGameAward(got, "coach", 11)
	if err != nil ||
		conference == nil || conference.award.Replacements["Conference"] != "SEC" || conference.award.Replacements["Season"] != "2022" {
		t.Fatalf("missing season-specific conference award: %+v %v", got, err)
	}
}
func stadiumEvidence(value bool) *bool { return &value }

func TestCollegeGameAchievements(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 6, GameComplete: true, HomeTeamID: 98, AwayTeamID: 3,
		HomeTeamCoach: " TuscanSota ", AwayTeamCoach: "coach",
		HomeTeamScore: 0, AwayTeamScore: 101, AwayTeamWin: true,
	}
	awards, err := collegeGameAchievements(game, 2026, CollegeGameAchievementContext{HomeStadiumVerified: stadiumEvidence(true)})
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		username string
		id       int64
	}{{"coach", 96}, {"TuscanSota", 97}, {"coach", 110}, {"coach", 174}, {"coach", 175}} {
		if findGameAward(awards, check.username, check.id) == nil {
			t.Errorf("missing %d for %s", check.id, check.username)
		}
	}
	if len(awards) != 5 {
		t.Fatalf("unexpected awards: %+v", awards)
	}

	game.AwayTeamScore = 100
	game.IsNeutral = true
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{HomeStadiumVerified: stadiumEvidence(true)})
	if err != nil {
		t.Fatal(err)
	}
	if len(awards) != 1 || findGameAward(awards, "coach", 110) == nil {
		t.Fatalf("100 points or neutral site produced incorrect awards: %+v", awards)
	}

	game.AwayTeamScore = 69
	game.IsNeutral = false
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{HomeStadiumVerified: stadiumEvidence(false)})
	if err != nil {
		t.Fatal(err)
	}
	if findGameAward(awards, "coach", 169) == nil || findGameAward(awards, "coach", 174) != nil {
		t.Fatalf("unexpected exact-score or unverified-stadium result: %+v", awards)
	}
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{})
	if err == nil || findGameAward(awards, "coach", 169) == nil || findGameAward(awards, "coach", 174) != nil {
		t.Fatalf("missing stadium evidence should be reported without losing score awards: %+v %v", awards, err)
	}
}

func TestCollegeChampionshipAndBowlAchievements(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 6, GameComplete: true, HomeTeamID: 10, AwayTeamID: 20,
		HomeTeamCoach: "home", AwayTeamCoach: "away", HomeTeamScore: 24,
		AwayTeamScore: 17, HomeTeamWin: true, IsConferenceChampionship: true,
	}
	standing := &structs.CollegeStandings{TeamID: 10, SeasonID: 6, ConferenceName: "SEC"}
	awards, err := collegeGameAchievements(game, 2026, CollegeGameAchievementContext{WinnerStandings: standing})
	if err != nil {
		t.Fatal(err)
	}
	conference := findGameAward(awards, "home", 11)
	if conference == nil || conference.award.Replacements["Conference"] != "SEC" || conference.award.Replacements["Season"] != "2026" {
		t.Fatalf("incorrect conference award: %+v", awards)
	}
	standing.TeamID = 20
	_, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{WinnerStandings: standing})
	if err == nil {
		t.Fatal("expected error for mismatched historical standings")
	}

	game.IsConferenceChampionship = false
	game.IsBowlGame, game.IsPlayoffGame = true, true
	game.GameTitle = "Rose Bowl"
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{})
	if err != nil {
		t.Fatal(err)
	}
	bowl := findGameAward(awards, "home", 10)
	if bowl == nil || bowl.award.Replacements["Bowl"] != "Rose Bowl" || bowl.award.Replacements["Bowl Name"] != "Rose Bowl" {
		t.Fatalf("incorrect bowl award: %+v", awards)
	}
	game.GameTitle = "2026 FBS Playoffs Round 1"
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{})
	if err != nil || findGameAward(awards, "home", 10) != nil {
		t.Fatalf("playoff round is not a named bowl: %+v %v", awards, err)
	}
	game.IsNationalChampionship = true
	awards, err = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{})
	if err != nil || findGameAward(awards, "home", 1) == nil || findGameAward(awards, "home", 10) != nil {
		t.Fatalf("incorrect championship awards: %+v %v", awards, err)
	}
}

func TestCollegeGamePlayerAndToiletBowl(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 4, GameComplete: true, HomeTeamID: 1, AwayTeamID: 2,
		HomeTeamCoach: "ai", AwayTeamCoach: "away", HomeTeamScore: 3,
		AwayTeamScore: 7, AwayTeamWin: true, IsPlayoffGame: true,
	}
	context := CollegeGameAchievementContext{HomeStadiumVerified: stadiumEvidence(false), Players: []GamePlayerUsage{
		{TeamID: 2, Position: "QB", Archetype: "Scrambler", QBSnaps: 1},
		{TeamID: 2, Position: "P", StartedAtQB: true},
		{TeamID: 1, Position: "P", StartedAtQB: true},
	}}
	awards, err := collegeGameAchievements(game, 2024, context)
	if err != nil || len(awards) != 2 || findGameAward(awards, "away", 102) == nil || findGameAward(awards, "away", 171) == nil {
		t.Fatalf("incorrect player awards: %+v %v", awards, err)
	}
	game.IsPlayoffGame = false
	game.IsBowlGame = true
	game.GameTitle = "The Toilet Bowl"
	awards, err = collegeGameAchievements(game, 2024, CollegeGameAchievementContext{HomeStadiumVerified: stadiumEvidence(false)})
	if err != nil || findGameAward(awards, "away", 69) == nil || findGameAward(awards, "ai", 63) != nil {
		t.Fatalf("incorrect toilet bowl awards: %+v %v", awards, err)
	}
	game.IsSpringGame = true
	awards, err = collegeGameAchievements(game, 2024, context)
	if err != nil || len(awards) != 0 {
		t.Fatalf("spring game produced awards: %+v %v", awards, err)
	}
}

func TestNFLGameAchievements(t *testing.T) {
	game := structs.NFLGame{
		SeasonID: 6, GameComplete: true, HomeTeamID: 30, AwayTeamID: 32,
		HomeTeamCoach: "home", AwayTeamCoach: "old coach", HomeTeamScore: 14,
		AwayTeamScore: 21, AwayTeamWin: true, IsPlayoffGame: true, IsSuperBowl: true,
	}
	context := NFLGameAchievementContext{
		HomeStadiumVerified: stadiumEvidence(true),
		StaffByTeam:         map[int][]string{32: {"owner", "coach", " owner ", "AI", "gm", "assistant"}},
		Players:             []GamePlayerUsage{{PlayerID: 10, TeamID: 32, Position: "QB", Archetype: "Scrambler", StartedAtQB: true}},
	}
	awards, err := nflGameAchievements(game, 2026, context)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{6, 132, 188, 193, 194} {
		for _, name := range []string{"owner", "coach", "gm", "assistant"} {
			if findGameAward(awards, name, id) == nil {
				t.Errorf("missing %d for %s", id, name)
			}
		}
	}
	if len(awards) != 20 {
		t.Fatalf("unexpected duplicate or extra awards: %+v", awards)
	}
	game.IsNeutral = true
	game.IsSuperBowl = false
	game.IsPlayoffGame = false
	awards, err = nflGameAchievements(game, 2026, NFLGameAchievementContext{HomeStadiumVerified: stadiumEvidence(true)})
	if err != nil || len(awards) != 0 {
		t.Fatalf("neutral game produced venue award: %+v %v", awards, err)
	}
}

func TestGameAchievementValidation(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 3, GameComplete: true, HomeTeamID: 1, AwayTeamID: 2,
		HomeTeamCoach: "home", AwayTeamCoach: "away", HomeTeamScore: 69,
		AwayTeamScore: 3, AwayTeamWin: true,
	}
	if _, err := collegeGameAchievements(game, 2023, CollegeGameAchievementContext{}); err == nil || !strings.Contains(err.Error(), "winner") {
		t.Fatalf("expected inconsistent winner error, got %v", err)
	}
	game.HomeTeamWin, game.AwayTeamWin = true, false
	game.IsNationalChampionship = true
	awards, err := collegeGameAchievements(game, 0, CollegeGameAchievementContext{})
	if err == nil || findGameAward(awards, "home", 169) == nil || findGameAward(awards, "home", 1) != nil {
		t.Fatalf("expected partial score award and missing season error: %+v %v", awards, err)
	}
	nfl := structs.NFLGame{GameComplete: true, HomeTeamID: 1, AwayTeamID: 2, HomeTeamScore: 10, AwayTeamScore: 10, AwayTeamWin: true}
	if _, err := nflGameAchievements(nfl, 2023, NFLGameAchievementContext{}); err != nil {
		t.Fatalf("regular-season tie rejected: %v", err)
	}
	nfl.IsSuperBowl = true
	if _, err := nflGameAchievements(nfl, 2023, NFLGameAchievementContext{}); err == nil {
		t.Fatal("expected error for tied Super Bowl")
	}
}

func TestCollegeSeasonUsageAchievements(t *testing.T) {
	standings := []structs.CollegeStandings{{SeasonID: 1, TeamID: 10}}
	standings[0].Coach = "coach"
	build := func(rbSnaps uint16, yards int16, game structs.CollegeGame) ([]PendingAchievement, error) {
		players := map[uint]structs.CollegePlayer{7: {BasePlayer: structs.BasePlayer{Position: "QB", Archetype: "Scrambler"}}}
		snaps := map[uint][]structs.CollegePlayerGameSnaps{7: {{BasePlayerGameSnaps: structs.BasePlayerGameSnaps{SeasonID: 1, PlayerID: 7, GameID: 1, QBSnaps: rbSnaps}}}}
		stat := structs.CollegePlayerStats{CollegePlayerID: 7, GameID: 1, SeasonID: 1}
		stat.TeamID, stat.PassingYards, stat.GameType = 10, yards, 2
		return collegeSeasonUsageAchievements(players, snaps, map[uint][]structs.CollegePlayerStats{7: {stat}},
			[]structs.CollegeGame{game}, standings, 2)
	}
	game := structs.CollegeGame{SeasonID: 1, GameComplete: true, HomeTeamID: 10, AwayTeamID: 20}
	game.ID = 1

	awards, err := build(552, 2000, game)
	if err != nil || findGameAward(awards, "coach", 146) == nil {
		t.Fatalf("expected 146 at the thresholds, got %v %v", awards, err)
	}
	if awards, _ = build(551, 2000, game); len(awards) != 0 {
		t.Fatalf("551 snaps must not qualify: %v", awards)
	}
	if awards, _ = build(552, 1999, game); len(awards) != 0 {
		t.Fatalf("1999 yards must not qualify: %v", awards)
	}
	playoff := game
	playoff.IsPlayoffGame = true
	if awards, _ = build(552, 2000, playoff); len(awards) != 0 {
		t.Fatalf("postseason snaps must not count: %v", awards)
	}
	other := game
	other.HomeTeamID = 30
	if awards, err = build(552, 2000, other); len(awards) != 0 || err == nil {
		t.Fatalf("a team that did not play must error: %v %v", awards, err)
	}
}

func TestCollegeQBStartAwards(t *testing.T) {
	players := map[uint]structs.CollegePlayer{
		7: {BasePlayer: structs.BasePlayer{Position: "P"}},
		8: {BasePlayer: structs.BasePlayer{Position: "QB", Archetype: "Scrambler"}},
	}
	snapsByPlayer := map[uint][]structs.CollegePlayerGameSnaps{}
	statsByPlayer := map[uint][]structs.CollegePlayerStats{}
	var games []structs.CollegeGame
	for i := 1; i <= 12; i++ {
		game := structs.CollegeGame{SeasonID: 1, WeekID: i, GameComplete: true, HomeTeamID: 10, AwayTeamID: 20, HomeTeamCoach: "coach", AwayTeamCoach: "away", HomeTeamScore: 7, AwayTeamScore: 3, HomeTeamWin: true}
		game.ID = uint(i)
		games = append(games, game)
		snapsByPlayer[7] = append(snapsByPlayer[7], structs.CollegePlayerGameSnaps{BasePlayerGameSnaps: structs.BasePlayerGameSnaps{SeasonID: 1, PlayerID: 7, GameID: uint(i), QBSnaps: 5}})
		stat := structs.CollegePlayerStats{CollegePlayerID: 7, GameID: i, SeasonID: 1}
		stat.TeamID = 10
		statsByPlayer[7] = append(statsByPlayer[7], stat)
	}
	games[11].IsPlayoffGame = true
	snapsByPlayer[8] = []structs.CollegePlayerGameSnaps{{BasePlayerGameSnaps: structs.BasePlayerGameSnaps{SeasonID: 1, PlayerID: 8, GameID: 12, QBSnaps: 30}}}
	stat := structs.CollegePlayerStats{CollegePlayerID: 8, GameID: 12, SeasonID: 1}
	stat.TeamID = 20
	statsByPlayer[8] = []structs.CollegePlayerStats{stat}

	usage, err := collegeQBUsageByGame(players, snapsByPlayer, statsByPlayer, games)
	if err != nil {
		t.Fatal(err)
	}
	if awards := collegePunterQBGameAchievements(games, usage, 2); findGameAward(awards, "coach", 103) == nil {
		t.Fatalf("expected 103 at 12 games, got %v", awards)
	}
	if awards := collegePunterQBGameAchievements(games[:11], usage, 2); len(awards) != 0 {
		t.Fatalf("11 games must not qualify: %v", awards)
	}
	game := games[11]
	awards, err := collegeGameAchievements(game, 2021, CollegeGameAchievementContext{Players: usage[12]})
	if err != nil {
		t.Fatal(err)
	}
	if findGameAward(awards, "coach", 102) == nil || findGameAward(awards, "away", 171) == nil {
		t.Fatalf("expected 102 and 171, got %v", awards)
	}

	delete(statsByPlayer, 8)
	if _, err := collegeQBUsageByGame(players, snapsByPlayer, statsByPlayer, games); err == nil {
		t.Fatal("missing stats must report an error")
	}
}

func TestBackfillNFLGameAchievements(t *testing.T) {
	game := structs.NFLGame{SeasonID: 1, GameComplete: true, HomeTeamID: 5, AwayTeamID: 6, HomeTeamCoach: "home", AwayTeamCoach: "away",
		HomeTeamScore: 10, AwayTeamScore: 3, HomeTeamWin: true, IsPlayoffGame: true}
	game.ID = 1
	standings := []structs.NFLStandings{{SeasonID: 1, Season: 2030, TeamID: 5}}
	usage := map[int][]GamePlayerUsage{1: {
		{PlayerID: 10, TeamID: 5, Position: "QB", Archetype: "Pocket", QBSnaps: 40, StartedAtQB: true},
		{PlayerID: 11, TeamID: 6, Position: "QB", Archetype: "Scrambler", QBSnaps: 40, StartedAtQB: true},
	}}
	var got []PendingAchievement
	err := backfillNFLGameAchievements([]structs.NFLGame{game}, standings, nil, 2, usage, func(a []PendingAchievement) error {
		got = append(got, a...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if findGameAward(got, "home", 132) == nil || findGameAward(got, "away", 194) == nil {
		t.Fatalf("expected 132 and 194, got %v", got)
	}
}
func TestCollegeFCSUpsetAndUnderdog(t *testing.T) {
	game := structs.CollegeGame{
		SeasonID: 3, GameComplete: true, HomeTeamID: 5, AwayTeamID: 6,
		HomeTeamCoach: "fbs", AwayTeamCoach: "fcs", HomeTeamScore: 10, AwayTeamScore: 14, AwayTeamWin: true,
	}
	ctx := CollegeGameAchievementContext{TeamIsFBS: map[int]bool{5: true, 6: false}}
	awards, err := collegeGameAchievements(game, 2026, ctx)
	if err != nil || findGameAward(awards, "fbs", 176) == nil || findGameAward(awards, "fcs", 177) == nil {
		t.Fatalf("incorrect FCS upset awards: %+v %v", awards, err)
	}
	if awards, _ = collegeGameAchievements(game, 2026, CollegeGameAchievementContext{}); len(awards) != 0 {
		t.Fatalf("unknown divisions awarded: %+v", awards)
	}
	ctx.TeamIsFBS[6] = true
	if awards, _ = collegeGameAchievements(game, 2026, ctx); len(awards) != 0 {
		t.Fatalf("FBS vs FBS awarded: %+v", awards)
	}

	vols := structs.CollegeGame{
		SeasonID: 3, GameComplete: true, HomeTeamID: 100, AwayTeamID: 6, HomeTeamRank: 5, AwayTeamRank: 0,
		HomeTeamCoach: "vol", AwayTeamCoach: "dog", HomeTeamScore: 3, AwayTeamScore: 7, AwayTeamWin: true,
	}
	if awards, _ = collegeGameAchievements(vols, 2026, CollegeGameAchievementContext{}); findGameAward(awards, "dog", 113) == nil {
		t.Fatalf("missing underdog award: %+v", awards)
	}
	vols.HomeTeamRank = 0
	if awards, _ = collegeGameAchievements(vols, 2026, CollegeGameAchievementContext{}); findGameAward(awards, "dog", 113) != nil {
		t.Fatalf("unranked Tennessee made winner an underdog: %+v", awards)
	}
}

func TestCollegeSweepAndNonD1(t *testing.T) {
	var games []structs.CollegeGame
	for i, opponent := range []int{13, 128, 91, 12} {
		g := structs.CollegeGame{
			SeasonID: 2, WeekID: i + 1, GameComplete: true, HomeTeamID: 1, AwayTeamID: opponent,
			HomeTeamCoach: "sweeper", HomeTeamScore: 7, AwayTeamScore: 0, HomeTeamWin: true,
		}
		g.ID = uint(i + 1)
		games = append(games, g)
	}
	awards := collegeSweepAchievementAwards(games)
	if len(awards) != 1 || findGameAward(awards, "sweeper", 158) == nil {
		t.Fatalf("incorrect sweep awards: %+v", awards)
	}
	standings := []structs.CollegeStandings{{TeamID: 268, SeasonID: 1}, {TeamID: 3, SeasonID: 1}}
	standings[0].Coach = "lore"
	standings[1].Coach = "other"
	if awards := nonD1Achievements(standings); len(awards) != 1 || findGameAward(awards, "lore", 119) == nil {
		t.Fatalf("incorrect non-D1 awards: %+v", awards)
	}
}

func TestCollegeRebuilder(t *testing.T) {
	var standings []structs.CollegeStandings
	var games []structs.CollegeGame
	for season := 1; season <= 5; season++ {
		for _, team := range []int{7, 8, 9, 10} {
			s := structs.CollegeStandings{TeamID: team, SeasonID: season, IsFBS: true}
			s.Coach = "builder"
			s.TotalWins = 5
			standings = append(standings, s)
		}
		g := structs.CollegeGame{
			SeasonID: season, WeekID: season * 10, HomeTeamID: 9, AwayTeamID: 10, GameComplete: true,
			IsPlayoffGame: true, IsNationalChampionship: true, HomeTeamCoach: "x", AwayTeamCoach: "y",
		}
		g.ID = uint(season)
		games = append(games, g)
	}
	rebuild := structs.CollegeGame{
		SeasonID: 5, WeekID: 51, HomeTeamID: 7, AwayTeamID: 8, GameComplete: true,
		IsPlayoffGame: true, HomeTeamCoach: "builder", AwayTeamCoach: "other",
	}
	rebuild.ID = 50
	recent := rebuild
	recent.ID, recent.SeasonID, recent.WeekID, recent.HomeTeamID, recent.AwayTeamID = 51, 3, 31, 8, 9
	awards := collegeRebuilderAchievements(standings, append(games, rebuild, recent), 5)
	if findGameAward(awards, "builder", 54) == nil || findGameAward(awards, "other", 54) != nil {
		t.Fatalf("incorrect rebuilder awards: %+v", awards)
	}
	if awards[0].award.SeasonID != 5 {
		t.Fatalf("rebuilder award has wrong season: %+v", awards)
	}
}
func TestJourneymanUsesFootballID(t *testing.T) {
	var standings []structs.CollegeStandings
	for team := 1; team <= 5; team++ {
		s := structs.CollegeStandings{TeamID: team, SeasonID: team}
		s.Coach = "traveler"
		standings = append(standings, s)
	}
	if awards := journeymanAchievements(standings); len(awards) != 1 || awards[0].award.AchievementTypeID != 48 {
		t.Fatalf("incorrect journeyman awards: %+v", awards)
	}
}

func TestAwardRecruitingAchievementsQBThreshold(t *testing.T) {
	qbs := func(n int) []structs.Recruit {
		var r []structs.Recruit
		for i := 0; i < n; i++ {
			rc := structs.Recruit{}
			rc.Position = "QB"
			rc.IsSigned = true
			r = append(r, rc)
		}
		return r
	}
	team := structs.CollegeTeam{}
	team.Coach = "human"
	if got := awardRecruitingAchievements(team, 5, qbs(11)); len(got) != 0 {
		t.Fatalf("11 QBs awarded %d", len(got))
	}
	if got := awardRecruitingAchievements(team, 5, qbs(12)); len(got) != 1 || got[0].award.AchievementTypeID != 170 {
		t.Fatalf("12 QBs = %v", got)
	}
}
