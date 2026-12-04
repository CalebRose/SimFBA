package controller

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/CalebRose/SimFBA/managers"
	"github.com/CalebRose/SimFBA/structs"
	"github.com/gorilla/mux"
)

// GetNFLTrainingCampData returns a team's training camp plan, player drills, and results.
func GetNFLTrainingCampData(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	teamIDStr := vars["teamID"]
	teamID, err := strconv.ParseUint(teamIDStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid teamID", http.StatusBadRequest)
		return
	}

	res, err := managers.GetNFLTrainingCampData(uint(teamID))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// SaveNFLTrainingCampPlan saves a team's team drill and per-player position drills.
func SaveNFLTrainingCampPlan(w http.ResponseWriter, r *http.Request) {
	var dto structs.SaveNFLTrainingCampPlanDTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := managers.SaveNFLTrainingCampPlan(dto); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode("Training Camp Plan Saved")
}

// RunTrainingCamps executes NFL training camps.
func RunTrainingCamps(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	year := vars["year"]
	err := managers.RunTrainingCamps(year)

	if err != nil {
		json.NewEncoder(w).Encode(err.Error())
	} else {
		json.NewEncoder(w).Encode("Training Camp Complete")
	}
}
