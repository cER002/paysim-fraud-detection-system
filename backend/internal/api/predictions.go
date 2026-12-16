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
	runID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || runID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "run ID must be a positive integer",
		})
		return
	}
	query := r.URL.Query()
	limit := 20

	if value := query.Get("limit"); value != "" {
		parsedLimit, err := strconv.Atoi(value)
		if err != nil || parsedLimit <= 0 || parsedLimit > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "limit must be an integer between 1 and 100",
			})
			return
		}
		limit = parsedLimit
	}

	skip := 0
	if value := query.Get("skip"); value != "" {
		parsedSkip, err := strconv.Atoi(value)
		if err != nil || parsedSkip < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "skip must be an non-negative integer",
			})
			return
		}
		skip = parsedSkip
	}

	var flagged *bool
	if value := query.Get("is_flagged"); value != "" {
		parsedFlag, err := strconv.ParseBool(value)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid model flag filter",
			})
			return
		}
		flagged = &parsedFlag
	}

	_, err = database.GetRunStatus(r.Context(), api.pool, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "prediction run not found",
		})
		return
	}
	if err != nil {
		slog.Error("find prediction run", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not find prediction run",
		})
		return
	}

	predictions, total_predictions, err := database.ListRunPredictions(r.Context(), api.pool, runID, flagged, skip, limit)
	if err != nil {
		slog.Error("list predictions", "run_id", runID, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list predictions",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":            runID,
		"total_predictions": total_predictions,
		"predictions":       predictions,
	})
}
