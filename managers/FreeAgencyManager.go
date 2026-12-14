package managers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/CalebRose/SimFBA/dbprovider"
	fbsvc "github.com/CalebRose/SimFBA/firebase"
	"github.com/CalebRose/SimFBA/models"
	"github.com/CalebRose/SimFBA/repository"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/CalebRose/SimFBA/util"
	"gorm.io/gorm"
)

func GetAllFreeAgents() []structs.NFLPlayer {
	db := dbprovider.GetInstance().GetDB()

	fas := []structs.NFLPlayer{}

	db.Order("minimum_value desc").Where("is_free_agent = ?", true).Find(&fas)

	return fas
}

func GetContractMap() map[uint]structs.NFLContract {
	db := dbprovider.GetInstance().GetDB()

	contracts := []structs.NFLContract{}

	db.Where("is_active = ?", true).Find(&contracts)

	return MakeContractMap(contracts)
}

func GetExtensionMap() map[uint]structs.NFLExtensionOffer {
	db := dbprovider.GetInstance().GetDB()

	contracts := []structs.NFLExtensionOffer{}

	db.Where("is_active = ? OR is_accepted = ?", true, true).Find(&contracts)

	return MakeExtensionMap(contracts)
}

func GetAllWaiverWirePlayers() []structs.NFLPlayer {
	db := dbprovider.GetInstance().GetDB()

	fas := []structs.NFLPlayer{}

	db.Where("is_waived = ?", true).Find(&fas)

	return fas
}

func GetAllAvailableNFLPlayersViaChan(TeamID string, ch chan<- models.FreeAgencyResponse) {
	var wg sync.WaitGroup
	wg.Add(5)
	var (
		FAs           []models.FreeAgentResponse
		WaiverPlayers []models.WaiverWirePlayerResponse
		Offers        []structs.FreeAgencyOffer
		PracticeSquad []models.FreeAgentResponse
		roster        []structs.NFLPlayer
	)
	go func() {
		defer wg.Done()
		FAs = GetAllFreeAgentsWithOffers()
	}()
	go func() {
		defer wg.Done()
		WaiverPlayers = GetAllWaiverWirePlayersFAPage()
	}()
	go func() {
		defer wg.Done()
		Offers = GetFreeAgentOffersByTeamID(TeamID)
	}()
	go func() {
		defer wg.Done()
		PracticeSquad = GetAllPracticeSquadPlayersForFAPage()

	}()
	go func() {
		defer wg.Done()
		roster = GetNFLPlayersWithContractsByTeamID(TeamID)

	}()
	wg.Wait()

	count := 0

	for _, p := range roster {
		if p.IsPracticeSquad || p.InjuryReserve {
			continue
		}
		count += 1
	}

	ch <- models.FreeAgencyResponse{
		FreeAgents:    FAs,
		WaiverPlayers: WaiverPlayers,
		PracticeSquad: PracticeSquad,
		TeamOffers:    Offers,
		RosterCount:   uint(count),
	}
}

func GetAllAvailableNFLPlayers(TeamID string) models.FreeAgencyResponse {
	var wg sync.WaitGroup
	wg.Add(5)
	var (
		FAs           []models.FreeAgentResponse
		WaiverPlayers []models.WaiverWirePlayerResponse
		Offers        []structs.FreeAgencyOffer
		PracticeSquad []models.FreeAgentResponse
		roster        []structs.NFLPlayer
	)
	go func() {
		defer wg.Done()
		FAs = GetAllFreeAgentsWithOffers()
	}()
	go func() {
		defer wg.Done()
		WaiverPlayers = GetAllWaiverWirePlayersFAPage()
	}()
	go func() {
		defer wg.Done()
		Offers = GetFreeAgentOffersByTeamID(TeamID)
	}()
	go func() {
		defer wg.Done()
		PracticeSquad = GetAllPracticeSquadPlayersForFAPage()

	}()
	go func() {
		defer wg.Done()
		roster = GetNFLPlayersWithContractsByTeamID(TeamID)

	}()
	wg.Wait()

	count := 0

	for _, p := range roster {
		if p.IsPracticeSquad || p.InjuryReserve {
			continue
		}
		count += 1
	}

	return models.FreeAgencyResponse{
		FreeAgents:    FAs,
		WaiverPlayers: WaiverPlayers,
		PracticeSquad: PracticeSquad,
		TeamOffers:    Offers,
		RosterCount:   uint(count),
	}
}

// GetAllFreeAgentsWithOffers -- For Free Agency UI Page.
func GetAllFreeAgentsWithOffers() []models.FreeAgentResponse {
	ts := GetTimestamp()
	db := dbprovider.GetInstance().GetDB()

	fas := []structs.NFLPlayer{}

	seasonID := 0
	if !ts.IsNFLOffSeason {
		seasonID = ts.NFLSeasonID
	} else {
		seasonID = ts.NFLSeasonID - 1
	}
	seasonStr := strconv.Itoa(seasonID)
	db.Preload("Offers", func(db *gorm.DB) *gorm.DB {
		return db.Order("contract_value DESC").Where("is_active = true")
	}).Preload("SeasonStats", func(db *gorm.DB) *gorm.DB {
		return db.Where("season_id = ?", seasonStr)
	}).Order("overall desc").Where("is_free_agent = ? AND overall > ?", true, "48").Find(&fas)

	sort.Slice(fas[:], func(i, j int) bool {
		if fas[i].ShowLetterGrade {
			return true
		}
		if fas[j].ShowLetterGrade {
			return false
		}
		return fas[i].Overall > fas[j].Overall
	})

	faResponseList := make([]models.FreeAgentResponse, len(fas))

	for i, fa := range fas {
		offers := fa.Offers

		rand.Shuffle(len(offers), func(i, j int) {
			offers[i], offers[j] = offers[j], offers[i]
		})

		faResponseList[i] = models.FreeAgentResponse{
			ID:                fa.ID,
			PlayerID:          fa.PlayerID,
			TeamID:            fa.TeamID,
			College:           fa.College,
			TeamAbbr:          fa.TeamAbbr,
			FirstName:         fa.FirstName,
			LastName:          fa.LastName,
			Position:          fa.Position,
			PositionTwo:       fa.PositionTwo,
			ArchetypeTwo:      fa.ArchetypeTwo,
			Archetype:         fa.Archetype,
			Age:               int8(fa.Age),
			Overall:           int8(fa.Overall),
			Height:            int8(fa.Height),
			Weight:            int8(fa.Weight),
			FootballIQ:        int8(fa.FootballIQ),
			Speed:             int8(fa.Speed),
			Carrying:          int8(fa.Carrying),
			Agility:           int8(fa.Agility),
			Catching:          int8(fa.Catching),
			RouteRunning:      int8(fa.RouteRunning),
			ZoneCoverage:      int8(fa.ZoneCoverage),
			ManCoverage:       int8(fa.ManCoverage),
			Strength:          int8(fa.Strength),
			Tackle:            int8(fa.Tackle),
			PassBlock:         int8(fa.PassBlock),
			RunBlock:          int8(fa.RunBlock),
			PassRush:          int8(fa.PassRush),
			RunDefense:        int8(fa.RunDefense),
			ThrowPower:        int8(fa.ThrowPower),
			ThrowAccuracy:     int8(fa.ThrowAccuracy),
			KickAccuracy:      int8(fa.KickAccuracy),
			KickPower:         int8(fa.KickPower),
			PuntAccuracy:      int8(fa.PuntAccuracy),
			PuntPower:         int8(fa.PuntPower),
			InjuryRating:      int8(fa.Injury),
			Stamina:           int8(fa.Stamina),
			PotentialGrade:    fa.PotentialGrade,
			FreeAgency:        fa.FreeAgency,
			Personality:       fa.Personality,
			RecruitingBias:    fa.RecruitingBias,
			WorkEthic:         fa.WorkEthic,
			AcademicBias:      fa.AcademicBias,
			PreviousTeam:      fa.PreviousTeam,
			PreviousTeamID:    fa.PreviousTeamID,
			Shotgun:           fa.Shotgun,
			Experience:        fa.Experience,
			Hometown:          fa.Hometown,
			State:             fa.State,
			IsActive:          fa.IsActive,
			IsWaived:          fa.IsWaived,
			IsPracticeSquad:   fa.IsPracticeSquad,
			IsFreeAgent:       fa.IsFreeAgent,
			IsAcceptingOffers: fa.IsAcceptingOffers,
			IsNegotiating:     fa.IsNegotiating,
			MinimumValue:      fa.MinimumValue,
			DraftedTeam:       fa.DraftedTeam,
			ShowLetterGrade:   fa.ShowLetterGrade,
			SeasonStats:       fa.SeasonStats,
			Offers:            offers,
			AAV:               fa.AAV,
		}
	}

	return faResponseList
}

func GetAllWaiverWirePlayersFAPage() []models.WaiverWirePlayerResponse {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	WaivedPlayers := []structs.NFLPlayer{}
	seasonID := 0
	if !ts.IsNFLOffSeason {
		seasonID = ts.NFLSeasonID
	} else {
		seasonID = ts.NFLSeasonID - 1
	}
	seasonStr := strconv.Itoa(seasonID)
	db.Preload("WaiverOffers", func(db *gorm.DB) *gorm.DB {
		return db.Order("waiver_order asc").Where("is_active = true")
	}).Preload("Contract", func(db *gorm.DB) *gorm.DB {
		return db.Where("is_active = true")
	}).Preload("SeasonStats", func(db *gorm.DB) *gorm.DB {
		return db.Where("season_id = ?", seasonStr)
	}).Where("is_waived = ?", true).Find(&WaivedPlayers)

	sort.Slice(WaivedPlayers[:], func(i, j int) bool {
		if WaivedPlayers[i].ShowLetterGrade {
			return true
		}
		if WaivedPlayers[j].ShowLetterGrade {
			return false
		}
		return WaivedPlayers[i].Overall > WaivedPlayers[j].Overall
	})

	faResponseList := make([]models.WaiverWirePlayerResponse, len(WaivedPlayers))

	for i, fa := range WaivedPlayers {
		faResponseList[i] = models.WaiverWirePlayerResponse{
			ID:                fa.ID,
			PlayerID:          fa.PlayerID,
			TeamID:            fa.TeamID,
			College:           fa.College,
			TeamAbbr:          fa.TeamAbbr,
			BasePlayer:        fa.BasePlayer,
			Experience:        fa.Experience,
			Hometown:          fa.Hometown,
			State:             fa.State,
			IsActive:          fa.IsActive,
			IsWaived:          fa.IsWaived,
			IsPracticeSquad:   fa.IsPracticeSquad,
			IsFreeAgent:       fa.IsFreeAgent,
			IsAcceptingOffers: fa.IsAcceptingOffers,
			IsNegotiating:     fa.IsNegotiating,
			MinimumValue:      fa.MinimumValue,
			PreviousTeam:      fa.PreviousTeam,
			DraftedTeam:       fa.DraftedTeam,
			ShowLetterGrade:   fa.ShowLetterGrade,
			WaiverOffers:      fa.WaiverOffers,
			Contract:          fa.Contract,
		}
	}

	return faResponseList
}

func GetFreeAgentOffersByTeamID(TeamID string) []structs.FreeAgencyOffer {
	db := dbprovider.GetInstance().GetDB()

	offers := []structs.FreeAgencyOffer{}

	err := db.Where("team_id = ? AND is_active = ?", TeamID, true).Find(&offers).Error
	if err != nil {
		return offers
	}

	return offers
}

func GetFreeAgentOffersByPlayerID(PlayerID string) []structs.FreeAgencyOffer {
	db := dbprovider.GetInstance().GetDB()

	offers := []structs.FreeAgencyOffer{}

	err := db.Where("nfl_player_id = ? AND is_active = ?", PlayerID, true).Find(&offers).Error
	if err != nil {
		return offers
	}

	return offers
}

func GetFreeAgentOfferByOfferID(OfferID string) structs.FreeAgencyOffer {
	db := dbprovider.GetInstance().GetDB()

	offer := structs.FreeAgencyOffer{}

	err := db.Where("id = ?", OfferID).Find(&offer).Error
	if err != nil {
		return offer
	}

	return offer
}

func GetFreeAgentOfferByTeamIDAndPlayerID(playerID, teamID string) structs.FreeAgencyOffer {
	db := dbprovider.GetInstance().GetDB()

	offer := structs.FreeAgencyOffer{}

	err := db.Where("nfl_player_id = ? AND team_id = ?", playerID, teamID).Find(&offer).Error
	if err != nil {
		return offer
	}

	return offer
}

func CreateFAOffer(offer structs.FreeAgencyOfferDTO) structs.FreeAgencyOffer {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	playerID := strconv.Itoa(int(offer.NFLPlayerID))
	teamID := strconv.Itoa(int(offer.TeamID))
	freeAgentOffer := GetFreeAgentOfferByTeamIDAndPlayerID(playerID, teamID)
	player := GetNFLPlayerRecord(playerID)

	if freeAgentOffer.ID == 0 {
		id := GetLatestFreeAgentOfferInDB(db)
		freeAgentOffer.AssignID(id)
	}

	// if ts.IsFreeAgencyLocked {
	// 	return freeAgentOffer
	// }

	freeAgentOffer.CalculateOffer(offer)

	// If the owning team is sending an offer to a player
	if player.IsPracticeSquad && player.TeamID == int(offer.TeamID) {
		SignFreeAgent(freeAgentOffer, player, ts)
	} else {
		db.Save(&freeAgentOffer)
		fmt.Println("Creating offer!")
	}

	if player.IsPracticeSquad && player.TeamID != int(offer.TeamID) {
		nflTeam := GetNFLTeamByTeamID(strconv.Itoa(player.TeamID))
		offeringTeam := GetNFLTeamByTeamID(strconv.Itoa(int(offer.TeamID)))
		ctx := context.Background()
		var usernames []string
		if nflTeam.NFLOwnerName != "" && nflTeam.NFLOwnerName != "AI" {
			usernames = append(usernames, nflTeam.NFLOwnerName)
		}
		if nflTeam.NFLGMName != "" && nflTeam.NFLGMName != "AI" {
			usernames = append(usernames, nflTeam.NFLGMName)
		}
		if len(usernames) > 0 {
			uids := fbsvc.ResolveUIDsByUsernames(ctx, usernames)
			if len(uids) > 0 {
				eventKey := fbsvc.BuildSourceEventKey("practice_squad_offer", "nfl", strconv.Itoa(int(player.ID)), strconv.Itoa(int(offer.TeamID)))
				_ = fbsvc.NotifyPracticeSquadOffer(ctx, fbsvc.PracticeSquadOfferNotificationInput{
					OwnerTeamID:    uint(player.TeamID),
					OwnerTeamName:  nflTeam.TeamName,
					OwnerTeamAbbr:  nflTeam.TeamAbbr,
					OfferingTeam:   offeringTeam.TeamName,
					PlayerID:       uint(player.PlayerID),
					PlayerName:     player.FirstName + " " + player.LastName,
					Position:       player.Position,
					RecipientUIDs:  uids,
					SourceEventKey: eventKey,
				})
			}
		}
		message := offer.Team + " have placed an offer on " + player.TeamAbbr + " " + player.Position + " " + player.FirstName + " " + player.LastName + " to pick up from the practice squad."
		CreateNewsLog("NFL", message, "Free Agency", player.TeamID, ts)
	}

	return freeAgentOffer
}

func CancelOffer(offer structs.FreeAgencyOfferDTO) {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()
	if ts.IsFreeAgencyLocked {
		return
	}

	OfferID := strconv.Itoa(int(offer.ID))

	freeAgentOffer := GetFreeAgentOfferByOfferID(OfferID)

	freeAgentOffer.CancelOffer()

	db.Save(&freeAgentOffer)
}

func SignFreeAgent(offer structs.FreeAgencyOffer, FreeAgent structs.NFLPlayer, ts structs.Timestamp) {
	db := dbprovider.GetInstance().GetDB()

	NFLTeam := GetNFLTeamByTeamID(strconv.Itoa(int(offer.TeamID)))
	Contract := structs.NFLContract{}
	messageStart := "FA "
	if !FreeAgent.IsPracticeSquad {
		Contract = structs.NFLContract{
			PlayerID:       FreeAgent.PlayerID,
			NFLPlayerID:    FreeAgent.PlayerID,
			TeamID:         NFLTeam.ID,
			Team:           NFLTeam.TeamAbbr,
			OriginalTeamID: NFLTeam.ID,
			OriginalTeam:   NFLTeam.TeamAbbr,
			ContractLength: offer.ContractLength,
			Y1BaseSalary:   offer.Y1BaseSalary,
			Y1Bonus:        offer.Y1Bonus,
			Y2BaseSalary:   offer.Y2BaseSalary,
			Y2Bonus:        offer.Y2Bonus,
			Y3BaseSalary:   offer.Y3BaseSalary,
			Y3Bonus:        offer.Y3Bonus,
			Y4BaseSalary:   offer.Y4BaseSalary,
			Y4Bonus:        offer.Y4Bonus,
			Y5BaseSalary:   offer.Y5BaseSalary,
			Y5Bonus:        offer.Y5Bonus,
			ContractValue:  offer.ContractValue,
			SigningValue:   offer.ContractValue,
			IsActive:       true,
			IsComplete:     false,
			IsExtended:     false,
		}

		db.Create(&Contract)
	} else {
		Contract = GetContractByPlayerID(strconv.Itoa(int(FreeAgent.ID)))
		Contract.MapPracticeSquadOffer(offer)
		db.Save(&Contract)
		messageStart = "PS "
	}
	FreeAgent.SignPlayer(int(NFLTeam.ID), NFLTeam.TeamAbbr)
	db.Save(&FreeAgent)

	// News Log
	totalValue := offer.TotalSalary + offer.TotalBonus
	contractValue := offer.ContractValue
	years := offer.ContractLength
	message := messageStart + FreeAgent.Position + " " + FreeAgent.FirstName + " " + FreeAgent.LastName + " has signed with the " + NFLTeam.TeamName + ". Total: " + util.FormatDollarAmount(totalValue) + " CV: " + util.FormatDollarAmount(contractValue) + " Length: " + strconv.Itoa(years) + " years."
	CreateNewsLog("NFL", message, "Free Agency", int(offer.TeamID), ts)
}

func AttemptToDecreaseMinimumValues() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()

	DecreaseMinimumValues(db, ts)
}

func DecreaseMinimumValues(db *gorm.DB, ts structs.Timestamp) {
	if ts.NFLWeek < 10 && !ts.NFLSeasonOver && !ts.IsDraftTime {
		// Update all veteran players' minimum value requirements by 10%
		db.Model(&structs.NFLPlayer{}).
			Where(&structs.NFLPlayer{IsFreeAgent: true}).
			Where("age >= ? AND minimum_value >= ?", 24, 1).
			Updates(map[string]interface{}{
				"minimum_value": gorm.Expr("minimum_value * ?", 0.9),
				"aav":           gorm.Expr("aav * ?", 0.9),
			})
	}
}

func SyncFreeAgencyOffers() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()
	// Disable FA during the postseason
	if ts.NFLWeek > 18 {
		return
	}

	ts.ToggleFALock()
	repository.SaveTimestamp(ts, db)
	FreeAgents := GetAllFreeAgents()

	capsheetMap := getCapsheetMap()

	offers := repository.FindAllFreeAgentOffers(repository.FreeAgencyQuery{IsActive: true})
	offerMap := MakeFreeAgencyOfferMapByPlayer(offers)

	offersToRemove := []string{}

	for _, FA := range FreeAgents {
		// If the Free Agent is not available in off-season free agency anymore
		// Commenting out until friday
		// if !ts.PreDraftPhase && ts.IsDraftTime {
		// 	continue
		// }

		// Is Ready to Sign
		Offers := offerMap[FA.ID]
		if len(Offers) == 0 {
			continue
		}
		maxDay := 1000
		maxAllowed := 3
		if !ts.IsNFLOffSeason || ts.NFLWeek > 0 {
			maxDay = 1
			maxAllowed = 1
		}

		for _, offer := range Offers {
			if maxDay > int(offer.Syncs) && (!ts.IsNFLOffSeason || ts.NFLWeek > 0) {
				maxDay = int(offer.Syncs)
			}
		}
		if maxDay < maxAllowed {
			for _, offer := range Offers {
				offer.IncrementSyncs()
				repository.SaveFreeAgencyOfferRecord(offer, db)
			}
		} else {
			// Sort by highest contract value
			sort.Sort(structs.ByContractValue(Offers))

			WinningOffer := structs.FreeAgencyOffer{}
			competingTeams := []structs.FreeAgencyOffer{}
			highestContractValue := 0.0
			for _, offer := range Offers {
				capsheet := capsheetMap[offer.TeamID]
				if capsheet.ID == 0 {
					// Invalid!!
					continue
				}

				if offer.ContractValue > highestContractValue {
					highestContractValue = offer.ContractValue
					competingTeams = []structs.FreeAgencyOffer{offer}
				} else if offer.ContractValue == highestContractValue && highestContractValue > 0 {
					competingTeams = append(competingTeams, offer)
				} else {
					break
				}
			}
			idx := 0
			if len(competingTeams) > 1 {
				idx = util.GenerateIntFromRange(0, len(competingTeams)-1)
			}
			WinningOffer = competingTeams[idx]
			for _, offer := range Offers {
				capsheet := capsheetMap[offer.TeamID]
				if capsheet.ID == 0 {
					continue
				}
				id := strconv.Itoa(int(offer.ID))
				offersToRemove = append(offersToRemove, id)
				if offer.IsActive && offer.ID != WinningOffer.ID {
					offer.RejectOffer()
				} else if offer.IsActive && offer.ID == WinningOffer.ID {
					offer.DeactivateOffer()
				}

				repository.SaveFreeAgencyOfferRecord(offer, db)
			}

			if WinningOffer.ID > 0 {
				SignFreeAgent(WinningOffer, FA, ts)
			} else if ts.IsNFLOffSeason {
				FA.WaitUntilAfterDraft()
				repository.SaveNFLPlayerRecord(FA, db)
			}
		}
	}

	WaiverWirePlayers := GetAllWaiverWirePlayers()

	for _, w := range WaiverWirePlayers {
		if len(w.WaiverOffers) == 0 {
			// Deactivate Contract, convert to Free Agent
			w.ConvertWaivedPlayerToFA()
			contract := GetContractByPlayerID(strconv.Itoa(int(w.ID)))
			contract.DeactivateContract()
			db.Delete(&contract)
		} else {
			var winningOffer structs.NFLWaiverOffer
			offers := GetWaiverOffersByPlayerID(strconv.Itoa(int(w.ID)))
			contract := GetContractByPlayerID(strconv.Itoa(int(w.ID)))
			for _, Offer := range offers {
				// Calculate to see if team can afford to pay for contract in Y1
				capsheet := capsheetMap[Offer.TeamID]
				if capsheet.ID == 0 {
					// Invalid!!
					continue
				}
				y1CapSpace := ts.Y1Capspace - capsheet.Y1Bonus - capsheet.Y1Salary - capsheet.Y1CapHit
				y1Remaining := y1CapSpace - contract.Y1BaseSalary - contract.Y1Bonus
				if y1CapSpace < 0 || y1Remaining < 0 {
					continue
				}
				winningOffer = Offer
				break
			}
			if winningOffer.ID == 0 {
				continue
			}
			w.SignPlayer(int(winningOffer.TeamID), winningOffer.Team)
			contract.ReassignTeam(winningOffer.TeamID, winningOffer.Team)
			db.Save(&contract)

			message := w.Position + " " + w.FirstName + " " + w.LastName + " was picked up on the Waiver Wire by " + winningOffer.Team
			CreateNewsLog("NFL", message, "Free Agency", int(winningOffer.TeamID), ts)

			// Recalibrate winning team's remaining offers
			teamOffers := GetWaiverOffersByTeamID(strconv.Itoa(int(winningOffer.TeamID)))
			team := GetNFLTeamByTeamID(strconv.Itoa(int(winningOffer.TeamID)))

			team.AssignWaiverOrder(team.WaiverOrder + 32)
			db.Save(&team)

			for _, o := range teamOffers {
				o.AssignNewWaiverOrder(team.WaiverOrder + 32)
				db.Save(&o)
			}

			// Delete current waiver offers
			for _, o := range offers {
				db.Delete(&o)
			}
		}
		db.Save(&w)
	}

	practiceSquad := GetAllPracticeSquadPlayers()

	for _, p := range practiceSquad {
		Offers := offerMap[p.ID]
		if len(Offers) == 0 {
			continue
		}
		maxDay := 1000

		for _, offer := range Offers {
			if maxDay > int(offer.Syncs) {
				maxDay = int(offer.Syncs)
			}
		}
		if maxDay < 3 {
			for _, offer := range Offers {
				offer.IncrementSyncs()
				repository.SaveFreeAgencyOfferRecord(offer, db)
			}
		} else {
			ownerTeam := p.TeamID
			ownerOffer := structs.FreeAgencyOffer{}

			for _, o := range Offers {
				if int(o.TeamID) == ownerTeam && o.IsActive {
					ownerOffer = o
					break
				}
			}
			if ownerOffer.ID > 0 {
				SignFreeAgent(ownerOffer, p, ts)
				repository.SaveNFLPlayerRecord(p, db)
			} else {
				sort.Sort(structs.ByContractValue(Offers))

				WinningOffer := structs.FreeAgencyOffer{}

				for _, offer := range Offers {
					// Calculate to see if team can afford to pay for contract in Y1
					capsheet := capsheetMap[offer.TeamID]
					if capsheet.ID == 0 {
						// Invalid!!
						continue
					}
					id := strconv.Itoa(int(offer.ID))
					offersToRemove = append(offersToRemove, id)
					if offer.IsActive && WinningOffer.ID == 0 {
						WinningOffer = offer
					}
					if offer.IsActive {
						offer.CancelOffer()
					}

					repository.SaveFreeAgencyOfferRecord(offer, db)
				}

				if WinningOffer.ID > 0 {
					SignFreeAgent(WinningOffer, p, ts)
				} else if ts.IsNFLOffSeason {
					p.WaitUntilAfterDraft()
					repository.SaveNFLPlayerRecord(p, db)
				}
			}
		}
	}

	ts.ToggleFALock()
	ts.ToggleGMActions()

	if ts.NFLWeek < 10 && !ts.NFLSeasonOver && !ts.IsDraftTime {
		LowerFreeAgencyMinimums(db)
	}
	repository.MassDeleteFreeAgencyOffers(offersToRemove, db)
	repository.SaveTimestamp(ts, db)
}

func LowerFreeAgencyMinimums(db *gorm.DB) {
	freeAgents := GetAllFreeAgents()

	// Update all veteran players' minimum value requirements by 10%
	for _, fa := range freeAgents {
		if fa.Age < 24 || fa.MinimumValue < 1 {
			continue
		}
		previousMin := fa.MinimumValue
		fa.DecreaseMinimumValue()
		// If the minimum value was decreased, save the player record
		if previousMin != fa.MinimumValue {
			repository.SaveNFLPlayerRecord(fa, db)
		}
	}
}

func SyncExtensionOffers() {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	// seasonID := strconv.Itoa(ts.NFLSeasonID)

	nflTeams := GetAllNFLTeams()

	for _, team := range nflTeams {
		teamID := strconv.Itoa(int(team.ID))
		roster := GetNFLPlayersForRosterPage(teamID)

		for _, player := range roster {
			min := player.MinimumValue
			contract := player.Contract
			if contract.ContractLength == 1 && len(player.Extensions) > 0 {
				for _, e := range player.Extensions {
					if e.IsRejected || !e.IsActive {
						continue
					}
					minimumValueMultiplier := 1.0
					// validation := validateFreeAgencyPref(player, team, seasonID, e.ContractLength, idx)
					// // If the offer is valid and meets the player's free agency bias, reduce the minimum value required by 15%
					// if validation && player.FreeAgency != "Average" {
					// 	minimumValueMultiplier = 0.85
					// 	// If the offer does not meet the player's free agency bias, increase the minimum value required by 15%
					// } else if !validation && player.FreeAgency != "Average" {
					// 	minimumValueMultiplier = 1.15
					// }
					minValPercentage := ((e.ContractValue / (min * minimumValueMultiplier)) * 100)
					aavPercentage := ((e.AAV / (player.AAV * minimumValueMultiplier)) * 100)
					percentage := minValPercentage
					if aavPercentage > minValPercentage {
						percentage = aavPercentage
					}
					odds := getExtensionPercentageOdds(percentage)
					// Run Check on the Extension

					roll := util.GenerateFloatFromRange(1, 100)
					message := ""
					if odds == 0 || roll > odds {
						// Rejects offer
						e.DeclineOffer(ts.NFLWeek)
						player.DeclineOffer(ts.NFLWeek)
						totalValue := e.TotalSalary + e.TotalBonus
						contractValue := e.ContractValue
						years := e.ContractLength
						if e.IsRejected || player.Rejections > 2 {
							message = player.Position + " " + player.FirstName + " " + player.LastName + " has rejected an extension offer from " + e.Team + ". Total: " + util.FormatDollarAmount(totalValue) + " CV: " + util.FormatDollarAmount(contractValue) + " Length: " + strconv.Itoa(years) + " years, and is no longer negotiating."
						} else {
							message = player.Position + " " + player.FirstName + " " + player.LastName + " has declined an extension offer from " + e.Team + ". Total: " + util.FormatDollarAmount(totalValue) + " CV: " + util.FormatDollarAmount(contractValue) + " Length: " + strconv.Itoa(years) + " years, and is still negotiating."
						}
						CreateNewsLog("NFL", message, "Free Agency", int(e.TeamID), ts)
						db.Save(&player)
					} else {
						e.AcceptOffer()
						totalValue := e.TotalSalary + e.TotalBonus
						contractValue := e.ContractValue
						years := e.ContractLength
						message = player.Position + " " + player.FirstName + " " + player.LastName + " has accepted an extension offer from " + e.Team + ". Total: " + util.FormatDollarAmount(totalValue) + " CV: " + util.FormatDollarAmount(contractValue) + " Length: " + strconv.Itoa(years) + " years."
						CreateNewsLog("NFL", message, "Free Agency", int(e.TeamID), ts)
						db.Save(&team)
					}
					db.Save(&e)
				}
			}
		}
	}
}

func GetLatestFreeAgentOfferInDB(db *gorm.DB) uint {
	var latestOffer structs.FreeAgencyOffer

	err := db.Last(&latestOffer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 1
		}
		log.Fatalln("ERROR! Could not find latest record" + err.Error())
	}

	return latestOffer.ID + 1
}

func GetLatestExtensionOfferInDB(db *gorm.DB) uint {
	var latestOffer structs.NFLExtensionOffer

	err := db.Last(&latestOffer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 1
		}
		log.Fatalln("ERROR! Could not find latest record" + err.Error())
	}

	return latestOffer.ID + 1
}

func GetLatestWaiverOfferInDB(db *gorm.DB) uint {
	var latestOffer structs.NFLWaiverOffer

	err := db.Last(&latestOffer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 1
		}
		log.Fatalln("ERROR! Could not find latest record" + err.Error())
	}

	return latestOffer.ID + 1
}

func SetWaiverOrder() {
	db := dbprovider.GetInstance().GetDB()

	ts := GetTimestamp()

	nflTeams := GetAllNFLTeams()

	teamMap := make(map[uint]*structs.NFLTeam)

	for i := 0; i < len(nflTeams); i++ {
		teamMap[nflTeams[i].ID] = &nflTeams[i]
	}

	var nflStandings []structs.NFLStandings

	if ts.IsNFLOffSeason || ts.NFLWeek < 3 {
		nflStandings = GetNFLStandingsBySeasonID(strconv.Itoa(int(ts.NFLSeasonID - 1)))
	} else {
		nflStandings = GetNFLStandingsBySeasonID(strconv.Itoa(int(ts.NFLSeasonID)))
	}

	for idx, ns := range nflStandings {
		rank := len(nflStandings) - idx
		teamMap[ns.TeamID].AssignWaiverOrder(uint(rank))
	}

	for _, t := range nflTeams {
		db.Save(&t)
	}
}

func GetWaiverOfferByOfferID(OfferID string) structs.NFLWaiverOffer {
	db := dbprovider.GetInstance().GetDB()

	offer := structs.NFLWaiverOffer{}

	err := db.Where("id = ?", OfferID).Find(&offer).Error
	if err != nil {
		return offer
	}

	return offer
}

func GetWaiverOffersByPlayerID(playerID string) []structs.NFLWaiverOffer {
	db := dbprovider.GetInstance().GetDB()

	offers := []structs.NFLWaiverOffer{}

	err := db.Where("nfl_player_id = ?", playerID).Find(&offers).Error
	if err != nil {
		return offers
	}

	return offers
}

func GetWaiverOffersByTeamID(teamID string) []structs.NFLWaiverOffer {
	db := dbprovider.GetInstance().GetDB()

	offers := []structs.NFLWaiverOffer{}

	err := db.Where("team_id = ?", teamID).Find(&offers).Error
	if err != nil {
		return offers
	}

	return offers
}

func CreateWaiverOffer(offer structs.NFLWaiverOffDTO) structs.NFLWaiverOffer {
	db := dbprovider.GetInstance().GetDB()
	ts := GetTimestamp()
	waiverOffer := GetWaiverOfferByOfferID(strconv.Itoa(int(offer.ID)))

	if waiverOffer.ID == 0 {
		id := GetLatestWaiverOfferInDB(db)
		waiverOffer.AssignID(id)
	}

	if ts.IsFreeAgencyLocked {
		return waiverOffer
	}

	waiverOffer.Map(offer)

	db.Save(&waiverOffer)

	fmt.Println("Creating offer!")

	return waiverOffer
}

func CancelWaiverOffer(offer structs.NFLWaiverOffDTO) {
	db := dbprovider.GetInstance().GetDB()

	OfferID := strconv.Itoa(int(offer.ID))

	waiverOffer := GetWaiverOfferByOfferID(OfferID)

	db.Delete(&waiverOffer)
}

func TagPlayer(tagDTO structs.NFLTagDTO) {
	db := dbprovider.GetInstance().GetDB()
	playerID := strconv.Itoa(int(tagDTO.PlayerID))

	// Get the tag type
	tagTypeStr := "Basic"
	switch tagDTO.TagType {
	case 1:
		tagTypeStr = "Franchise"
	case 2:
		tagTypeStr = "Transition"
	case 3:
		tagTypeStr = "Playtime"
	}

	// Get the contract
	nflContract := GetContractByPlayerID(playerID)
	nflPlayerRecord := GetNFLPlayerRecord(playerID)
	nflPlayerRecord.AddTagType(tagDTO.TagType)

	// NFLTeam
	if tagDTO.TagType == 1 || tagDTO.TagType == 2 {
		nflTeam := GetNFLTeamByTeamID(strconv.Itoa(int(nflContract.TeamID)))
		if nflTeam.UsedTagThisSeason {
			return
		}
		nflTeam.ToggleTag()
		repository.SaveNFLTeam(nflTeam, db)
	}

	// Resolve player's position group and look up tag amounts from DB (falls back to JSON)
	playerGroup := getPositionGroup(nflPlayerRecord.Position, nflPlayerRecord.Archetype, nflPlayerRecord.Position)
	tagAmounts := GetTagAmountsForGroup(playerGroup)
	fifthYearSalary := 0.5
	var fifthYearBonus float64
	switch tagTypeStr {
	case "Franchise":
		fifthYearBonus = tagAmounts.Franchise
	case "Transition":
		fifthYearBonus = tagAmounts.Transition
	case "Playtime":
		fifthYearBonus = tagAmounts.Playtime
	default:
		fifthYearBonus = tagAmounts.Basic
	}

	// Overwrite any existing tag offer for this player instead of creating a duplicate
	existingOffers := GetExtensionOffersByPlayerID(playerID)
	var existingTagOffer structs.NFLExtensionOffer
	for _, o := range existingOffers {
		if o.IsTag {
			existingTagOffer = o
			break
		}
	}

	if existingTagOffer.ID > 0 {
		existingTagOffer.TeamID = nflContract.TeamID
		existingTagOffer.Team = nflContract.Team
		existingTagOffer.ContractLength = 1
		existingTagOffer.Y1BaseSalary = fifthYearSalary
		existingTagOffer.Y1Bonus = fifthYearBonus
		existingTagOffer.IsAccepted = true
		existingTagOffer.IsActive = true
		existingTagOffer.IsRejected = false
		existingTagOffer.IsTag = true
		repository.SaveNFLExtensionOffer(existingTagOffer, db)
	} else {
		extensionOffer := structs.NFLExtensionOffer{
			NFLPlayerID:    nflPlayerRecord.ID,
			TeamID:         nflContract.TeamID,
			Team:           nflContract.Team,
			ContractLength: 1,
			Y1BaseSalary:   fifthYearSalary,
			Y1Bonus:        fifthYearBonus,
			IsAccepted:     true,
			IsActive:       true,
			IsTag:          true,
		}
		repository.CreateNFLExtensionOffer(extensionOffer, db)
	}

	repository.SaveNFLPlayerRecord(nflPlayerRecord, db)
}

func getExtensionPercentageOdds(percentage float64) float64 {
	if percentage >= 100 {
		return 100
	} else if percentage >= 90 {
		return 75
	} else if percentage >= 80 {
		return 50
	} else if percentage >= 70 {
		return 25
	}
	return 0
}

func ValidateFreeAgencyPref(playerRecord structs.NFLPlayer, team structs.NFLTeam, seasonID string, offerLength int, offerIdx int) bool {
	preference := playerRecord.FreeAgency

	if preference == "Average" {
		return true
	}
	if preference == "Drafted team discount" && playerRecord.DraftedTeamID == team.ID {
		return true
	}
	if preference == "Loyal" && (playerRecord.PreviousTeamID == team.ID || playerRecord.TeamID == int(team.ID)) {
		return true
	}

	if preference == "Hometown Hero" && playerRecord.State == team.State {
		return true
	}
	if preference == "Adversarial" && playerRecord.PreviousTeamID != team.ID && playerRecord.DraftedTeamID != team.ID {
		return true
	}

	if preference == "I'm the starter" {
		depthChart := GetNFLDepthchartByTeamID(strconv.Itoa(int(team.ID)))
		dc := depthChart.DepthChartPlayers
		depthChartByPosition := []structs.NFLDepthChartPosition{}

		for _, dcp := range dc {
			if dcp.Position == playerRecord.Position {
				depthChartByPosition = append(depthChartByPosition, dcp)
			}
		}

		sort.Slice(depthChartByPosition, func(i, j int) bool {
			iNum := util.ConvertStringToInt(depthChartByPosition[i].PositionLevel)
			jNum := util.ConvertStringToInt(depthChartByPosition[j].PositionLevel)
			return iNum > jNum
		})
		for idx, p := range depthChartByPosition {
			if idx > 3 {
				return false
			}
			if playerRecord.Overall >= p.NFLPlayer.Overall {
				return true
			}
		}
	}
	if preference == "Market-driven" && offerLength < 3 {
		return true
	}
	if preference == "Wants Extension" && offerLength > 2 {
		return true
	}
	if preference == "Money motivated" {
		return false
	}
	if preference == "Highest bidder" && offerIdx == 0 {
		return true
	}
	if preference == "Championship seeking" {
		standings := GetNFLStandingsByTeamIDAndSeasonID(strconv.Itoa(int(team.ID)), seasonID)
		if standings.TotalWins > standings.TotalLosses {
			return true
		}
	}

	hateBias := strings.Fields(preference)
	if hateBias[0] == "Hates" {
		check := hateCheck(hateBias[1:], team.TeamName)
		return check
	}

	return false
}

// func checkMarketCity(city string) bool {
// 	return city == "Los Angeles" || city == "New York" || city == "New Jersey" || city == "Chicago" || city == "Philadelphia" || city == "Boston" || city == "Dallas" || city == "San Francisco" || city == "Atlanta" || city == "Houston" || city == "Washington"
// }

func hateCheck(bias []string, teamName string) bool {
	joinedBias := strings.Join(bias, " ")
	return joinedBias != teamName
}

func GetRetiredContracts() []structs.NFLContract {
	db := dbprovider.GetInstance().GetDB()

	contracts := []structs.NFLContract{}

	db.Where("player_retired = ?", true).Find(&contracts)

	return contracts
}

func getCapsheetMap() map[uint]structs.NFLCapsheet {
	var mu sync.Mutex

	capsheetMap := make(map[uint]structs.NFLCapsheet)
	capsheets := repository.FindAllNFLCapsheets()

	for _, cs := range capsheets {
		mu.Lock()
		capsheetMap[cs.NFLTeamID] = cs
		mu.Unlock()
	}

	return capsheetMap
}
