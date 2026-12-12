package managers

import (
	"testing"

	"github.com/CalebRose/SimFBA/structs"
)

func recordGame(id uint, season, week int, homeWin bool, mutate func(*structs.CollegeGame)) structs.CollegeGame {
	g := structs.CollegeGame{
		WeekID: week, SeasonID: season, HomeTeamID: 1, AwayTeamID: 2,
		HomeTeam: "ND", AwayTeam: "OPP", HomeTeamCoach: "irish", AwayTeamCoach: "AI",
		HomeTeamScore: 10, AwayTeamScore: 3, GameComplete: true, IsConference: true,
	}
	g.ID = id
	if !homeWin {
		g.HomeTeamScore, g.AwayTeamScore = 3, 10
	}
	if mutate != nil {
		mutate(&g)
	}
	return g
}

func TestCollegeRecordAchievementsLaddersAndStreaks(t *testing.T) {
	var games []structs.CollegeGame
	for i := 1; i <= 15; i++ {
		games = append(games, recordGame(uint(i), 1, i, true, nil))
	}
	// a tie breaks the streak but a later loss-free run continues the conference total
	games = append(games, recordGame(16, 2, 1, true, func(g *structs.CollegeGame) { g.HomeTeamScore, g.AwayTeamScore = 7, 7 }))
	games = append(games, recordGame(17, 2, 2, true, nil))
	standings := []structs.CollegeStandings{
		{SeasonID: 1, TeamID: 1, ConferenceID: 3, IsFBS: true},
		{SeasonID: 2, TeamID: 1, ConferenceID: 3, IsFBS: true},
	}
	awards := collegeRecordAchievements(games, standings)
	for _, id := range []int64{196, 197, 260} {
		if findGameAward(awards, "irish", id) == nil {
			t.Fatalf("missing %d: %+v", id, awards)
		}
	}
	for _, id := range []int64{198, 261, 247} {
		if findGameAward(awards, "irish", id) != nil {
			t.Fatalf("unexpected %d", id)
		}
	}
	if findGameAward(awards, "AI", 196) != nil {
		t.Fatal("AI coach must not be awarded")
	}
}

func TestCollegeRecordAchievementsFCSAndUndefeated(t *testing.T) {
	var games []structs.CollegeGame
	for i := 1; i <= 8; i++ {
		games = append(games, recordGame(uint(i), 1, i, true, func(g *structs.CollegeGame) {
			g.IsConference = false
			g.HomeTeam = "FCS U"
		}))
	}
	standings := []structs.CollegeStandings{{SeasonID: 1, TeamID: 1, IsFBS: false}}
	awards := collegeRecordAchievements(games, standings)
	for _, id := range []int64{247, 252, 255} {
		if findGameAward(awards, "irish", id) == nil {
			t.Fatalf("missing %d: %+v", id, awards)
		}
	}
	// A pending postseason game blocks the full-season award only.
	games = append(games, recordGame(9, 1, 9, true, func(g *structs.CollegeGame) {
		g.IsBowlGame, g.GameComplete = true, false
	}))
	awards = collegeRecordAchievements(games, standings)
	if findGameAward(awards, "irish", 252) == nil || findGameAward(awards, "irish", 255) != nil {
		t.Fatalf("incorrect awards with pending bowl: %+v", awards)
	}
	games[0].HomeTeamScore, games[0].AwayTeamScore = 0, 3
	if awards = collegeRecordAchievements(games, standings); findGameAward(awards, "irish", 252) != nil {
		t.Fatal("loss must block undefeated awards")
	}
}

func TestNFLUndefeatedAchievements(t *testing.T) {
	var games []structs.NFLGame
	for i := 1; i <= 17; i++ {
		g := structs.NFLGame{SeasonID: 3, WeekID: i, HomeTeamID: 5, AwayTeamID: 6, HomeTeamCoach: "coach",
			HomeTeamScore: 21, AwayTeamScore: 7, GameComplete: true}
		g.ID = uint(i)
		games = append(games, g)
	}
	staff := map[int][]string{5: {"coach", "gm"}}
	awards := nflUndefeatedAchievements(games, 3, staff)
	for _, user := range []string{"coach", "gm"} {
		if findGameAward(awards, user, 258) == nil || findGameAward(awards, user, 259) == nil {
			t.Fatalf("missing awards for %s: %+v", user, awards)
		}
	}
	if awards = nflUndefeatedAchievements(games, 2, staff); len(awards) != 0 {
		t.Fatalf("later season included: %+v", awards)
	}
}
