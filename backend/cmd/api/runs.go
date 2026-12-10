package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/prediction"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// runUpdateHub is an in-memory notification board.
// When a run changes status, it notifies open browser connections to re-read the database.
type runUpdateHub struct {
	// mu is a lock. Go maps crash if two goroutines read/write them at the same time,
	// so we lock before touching subscribers and unlock right after.
	mu sync.Mutex

	// Maps a runID -> a set of active listener channels.
	// struct{}{} uses 0 bytes of memory; using it as a map value is Go's way of making a Set.
	subscribers map[int64]map[chan struct{}]struct{}
}

func newRunUpdateHub() *runUpdateHub {
	return &runUpdateHub{
		subscribers: make(map[int64]map[chan struct{}]struct{}),
	}
}

// subscribe registers one HTTP request to listen for updates on a specific runID.
// It returns:
// 1. A read-only channel (<-chan struct{}) that receives a ping when the run changes.
// 2. A cleanup function (func()) that removes this listener when the browser disconnects.
func (h *runUpdateHub) subscribe(runID int64) (<-chan struct{}, func()) {
	// Capacity 1 means: if an update fires right before we start listening,
	// that 1 ping sits safely in the buffer instead of being dropped.
	updates := make(chan struct{}, 1)

	h.mu.Lock()
	// If nobody is watching this runID yet, create its inner set first.
	if h.subscribers[runID] == nil {
		h.subscribers[runID] = make(map[chan struct{}]struct{})
	}

	// Add our channel to the set of listeners for this runID.
	h.subscribers[runID][updates] = struct{}{}
	h.mu.Unlock()

	// sync.Once guarantees the cleanup code inside only runs once,
	// even if unsubscribe() is accidentally called multiple times.
	var unsubscribeOnce sync.Once
	unsubscribe := func() {
		unsubscribeOnce.Do(func() {
			h.mu.Lock()
			delete(h.subscribers[runID], updates)
			// If no listeners remain for this runID, remove the empty map to avoid memory leaks.
			if len(h.subscribers[runID]) == 0 {
				delete(h.subscribers, runID)
			}
			h.mu.Unlock()
		})
	}

	return updates, unsubscribe
}

// publish wakes up every browser currently listening to `runID`.
func (h *runUpdateHub) publish(runID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for updates := range h.subscribers[runID] {
		// Non-blocking send: if the channel already has a pending ping in its 1-slot buffer,
		// skip it (default) instead of freezing the background worker.
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}

// writeRunStatusEvent formats one SSE message (event: ...\ndata: ...\n\n) and flushes it over the network.
func writeRunStatusEvent(
	w http.ResponseWriter,
	controller *http.ResponseController,
	status database.RunStatus,
) error {
	payload, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("encode run status event: %w", err)
	}

	if _, err := fmt.Fprintf(w, "event: run-status\ndata: %s\n\n", payload); err != nil {
		return fmt.Errorf("write run status event: %w", err)
	}

	if err := controller.Flush(); err != nil {
		return fmt.Errorf("flush run status event: %w", err)
	}

	return nil
}

func isTerminalRunStatus(status string) bool {
	return status == "completed" || status == "failed"
}

// runEventsHandler keeps an HTTP connection open and pushes Server-Sent Events (SSE)
// whenever the run's status updates in Postgres.
func (api *apiServer) runEventsHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || runID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "run ID must be a positive integer",
		})
		return
	}

	// Start listening BEFORE querying the database.
	// If the run finishes while our database query is in flight, the buffered channel
	// catches the ping so we never miss the completion event.
	updates, unsubscribe := api.runUpdates.subscribe(runID)
	defer unsubscribe() // Automatically clean up when this handler exits.

	status, err := database.GetRunStatus(r.Context(), api.pool, runID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "prediction run not found",
			})
			return
		}

		slog.Error("get run status for event stream", "run_id", runID, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not get prediction run status",
		})
		return
	}

	// Tell the browser and any reverse proxy (Vite/Nginx) that this is a live event stream
	// and chunks must be sent immediately without waiting for the response to finish.
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	// ResponseController unwraps our logging middleware to reach the real network writer
	// so we can flush bytes to the browser immediately.
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})

	// Send the current status right away so the UI doesn't wait blankly.
	if err := writeRunStatusEvent(w, controller, status); err != nil {
		slog.Error("write initial run status event", "run_id", runID, "err", err)
		return
	}

	// If the run is already finished, close the stream immediately.
	if isTerminalRunStatus(status.Status) {
		return
	}

	// Send a harmless SSE comment every 15 seconds so proxies/browsers don't drop an idle connection.
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	// Wait in an infinite loop until one of three things happens:
	for {
		select {
		// 1. The user closed the browser tab or navigated away.
		case <-r.Context().Done():
			return

		// 2. 15 seconds passed with no updates -> send a keepalive ping.
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				slog.Error("write run event stream keepalive", "run_id", runID, "err", err)
				return
			}
			if err := controller.Flush(); err != nil {
				slog.Error("flush run event stream keepalive", "run_id", runID, "err", err)
				return
			}

		// 3. The background worker called publish(runID) -> fetch fresh status from Postgres and push it.
		case <-updates:
			status, err := database.GetRunStatus(r.Context(), api.pool, runID)
			if err != nil {
				slog.Error("refresh run status for event stream", "run_id", runID, "err", err)
				return
			}

			if err := writeRunStatusEvent(w, controller, status); err != nil {
				slog.Error("write updated run status event", "run_id", runID, "err", err)
				return
			}

			// Once the run completes or fails, exit the loop and close the HTTP stream.
			if isTerminalRunStatus(status.Status) {
				return
			}
		}
	}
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
		DatasetID  int64    `json:"dataset_id"`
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

	if request.DatasetID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "dataset id must be a positive integer",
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

	runID, err := database.CreateRun(r.Context(), api.pool, request.ArtifactID, request.DatasetID, threshold)
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "dataset not found",
			})
			return
		}

		slog.Error("create prediction run", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not create prediction run",
		})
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
