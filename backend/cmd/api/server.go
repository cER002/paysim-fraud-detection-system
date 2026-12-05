package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/prediction"
	reg "github.com/cER002/paysim-fraud-detection-system/backend/internal/registry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiServer struct {
	pool   *pgxpool.Pool
	models reg.ModelRegistry
	wg     *sync.WaitGroup
}

// newRouter registers the API endpoints and returns their HTTP handler
func newRouter(api *apiServer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/ping", healthHandler)
	mux.HandleFunc("GET /api/v1/runs", api.listRunsHandler)
	mux.HandleFunc("POST /api/v1/runs", api.createRunHandler)
	mux.HandleFunc("GET /api/v1/runs/{id}", api.getRunStatusHandler)
	mux.HandleFunc("GET /api/v1/runs/{id}/predictions", api.listRunPredictionsHandler)
	mux.HandleFunc("GET /api/v1/models", api.listModelsHandler)
	return mux
}

// writeJSON sends a JSON response with the given HTTP status code
func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write JSON response", "err", err)
	}
}

// healthHandler reports that the API process is responding
func healthHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// getRunStatusHandler returns the current status of the run named in the URL
func (api *apiServer) getRunStatusHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || runID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "run ID must be a positive integer",
		})
		return
	}

	status, err := database.GetRunStatus(r.Context(), api.pool, runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "prediction not found",
			})
			return
		}

		slog.Error("get prediction run status", "run_id", runID, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not get prediction run status",
		})
		return
	}

	writeJSON(w, http.StatusOK, status)
}

// createRunHandler creates a prediction run and starts processing it in the background
func (api *apiServer) createRunHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ArtifactID int64    `json:"artifact_id"`
		Threshold  *float32 `json:"threshold"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "request body must contain a valid artifact ID and an optional decision threshold",
		})
		return
	}

	if request.ArtifactID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "artifact id must be a positive integer",
		})
		return
	}

	threshold := float32(0.5)
	if request.Threshold != nil {
		if *request.Threshold < 0 || *request.Threshold > 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "threshold must be a float between 0 and 1",
			})
			return
		}
		threshold = *request.Threshold
	}

	model, loaded := api.models.Get(request.ArtifactID)
	if !loaded {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "model artifact is not loaded",
		})
		return
	}

	runID, err := database.CreateRun(r.Context(), api.pool, request.ArtifactID, threshold)
	if err != nil {
		slog.Error("create prediction run", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not create prediction run",
		})
		return
	}

	api.wg.Go(func() {
		jobCtx := context.Background()
		if err := prediction.BatchRun(jobCtx, api.pool, model, runID, threshold); err != nil {
			slog.Error("process prediction run", "run_id", runID, "err", err)
		}
	})

	writeJSON(w, http.StatusAccepted, map[string]int64{"run_id": runID})
}

// lisrRunsHandler returns one page of predcition runs, newest being first
func (api *apiServer) listRunsHandler(w http.ResponseWriter, r *http.Request) {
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
				"error": "skip must be a non-negative integer",
			})
			return
		}
		skip = parsedSkip
	}

	runs, totalRuns, err := database.ListRunStatuses(
		r.Context(),
		api.pool,
		skip,
		limit,
	)
	if err != nil {
		slog.Error("list prediction runs", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list prediction runs",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"runs":       runs,
		"total_runs": totalRuns,
		"limit":      limit,
		"skip":       skip,
	})
}

func (api *apiServer) listModelsHandler(w http.ResponseWriter, r *http.Request) {
	artifacts, err := database.ListModelArtifacts(r.Context(), api.pool)
	if err != nil {
		slog.Error("list model artifacts", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list model artifacts",
		})
		return
	}

	loadedArtifacts := make([]database.ModelArtifact, 0, len(artifacts))
	for _, artifact := range artifacts {
		if _, loaded := api.models.Get(artifact.ArtifactID); loaded {
			loadedArtifacts = append(loadedArtifacts, artifact)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"models": loadedArtifacts,
	})
}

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

	predictions, total_predictions, err := database.ListRunPredictions(r.Context(), api.pool, runID, skip, limit)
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
