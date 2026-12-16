package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/jackc/pgx/v5"
)

func (api *apiServer) listRunPredictionsHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "run ID must be a positive integer")
		return
	}

	query := r.URL.Query()
	limit, skip, err := parsePage(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var flagged *bool
	if value := query.Get("is_flagged"); value != "" {
		parsedFlag, err := strconv.ParseBool(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid model flag filter")
			return
		}
		flagged = &parsedFlag
	}

	_, err = database.GetRunStatus(r.Context(), api.pool, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "prediction run not found")
		return
	}
	if err != nil {
		slog.Error("find prediction run", "err", err)
		writeError(w, http.StatusInternalServerError, "could not find prediction run")
		return
	}

	predictions, total_predictions, err := database.ListRunPredictions(r.Context(), api.pool, runID, flagged, skip, limit)
	if err != nil {
		slog.Error("list predictions", "run_id", runID, "err", err)
		writeError(w, http.StatusInternalServerError, "could not list predictions")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":            runID,
		"total_predictions": total_predictions,
		"predictions":       predictions,
	})
}
