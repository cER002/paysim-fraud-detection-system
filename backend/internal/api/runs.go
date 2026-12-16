package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/prediction"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// getRunStatusHandler returns the current status of the run named in the URL
func (api *apiServer) getRunStatusHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "run ID must be a positive integer")
		return
	}

	status, err := database.GetRunStatus(r.Context(), api.pool, runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "prediction not found")
			return
		}

		slog.Error("get prediction run status", "run_id", runID, "err", err)
		writeError(w, http.StatusInternalServerError, "could not get prediction run status")
		return
	}

	writeJSON(w, http.StatusOK, status)
}

// createRunHandler creates a prediction run and starts processing it in the background
func (api *apiServer) createRunHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ArtifactID int64    `json:"artifact_id"`
		DatasetID  int64    `json:"dataset_id"`
		Threshold  *float32 `json:"threshold"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "request body must contain a valid artifact ID and an optional decision threshold")
		return
	}

	if request.ArtifactID <= 0 {
		writeError(w, http.StatusBadRequest, "artifact id must be a positive integer")
		return
	}

	if request.DatasetID <= 0 {
		writeError(w, http.StatusBadRequest, "dataset id must be a positive integer")
		return
	}

	threshold := float32(0.5)
	if request.Threshold != nil {
		if *request.Threshold < 0 || *request.Threshold > 1 {
			writeError(w, http.StatusBadRequest, "threshold must be a float between 0 and 1")
			return
		}
		threshold = *request.Threshold
	}

	model, loaded := api.models.Get(request.ArtifactID)
	if !loaded {
		writeError(w, http.StatusNotFound, "model artifact is not loaded")
		return
	}

	runID, err := database.CreateRun(r.Context(), api.pool, request.ArtifactID, request.DatasetID, threshold)
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
			writeError(w, http.StatusNotFound, "dataset not found")
			return
		}

		slog.Error("create prediction run", "err", err)
		writeError(w, http.StatusInternalServerError, "could not create prediction run")
		return
	}

	api.wg.Go(func() {
		jobCtx := context.Background()

		if err := prediction.BatchRun(
			jobCtx,
			api.pool,
			model,
			runID,
			request.DatasetID,
			threshold,
			func() { api.runUpdates.publish(runID) },
		); err != nil {
			slog.Error("process prediction run", "run_id", runID, "err", err)
		}

		api.runUpdates.publish(runID)
	})

	writeJSON(w, http.StatusAccepted, map[string]int64{"run_id": runID})
}

// listRunsHandler returns one page of predcition runs, newest being first
func (api *apiServer) listRunsHandler(w http.ResponseWriter, r *http.Request) {
	limit, skip, err := parsePage(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	runs, totalRuns, err := database.ListRunStatuses(
		r.Context(),
		api.pool,
		skip,
		limit,
	)
	if err != nil {
		slog.Error("list prediction runs", "err", err)
		writeError(w, http.StatusInternalServerError, "could not list prediction runs")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"runs":       runs,
		"total_runs": totalRuns,
		"limit":      limit,
		"skip":       skip,
	})
}
