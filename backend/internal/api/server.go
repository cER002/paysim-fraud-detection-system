package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	reg "github.com/cER002/paysim-fraud-detection-system/backend/internal/registry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiServer struct {
	pool       *pgxpool.Pool
	models     reg.ModelRegistry
	wg         *sync.WaitGroup
	runUpdates *runUpdateHub
}

// NewHandler returns the API's routes wrapped in its middleware
func NewHandler(pool *pgxpool.Pool, models reg.ModelRegistry, wg *sync.WaitGroup) http.Handler {
	api := &apiServer{
		pool:       pool,
		models:     models,
		wg:         wg,
		runUpdates: newRunUpdateHub(),
	}

	// request handlers
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/ping", healthHandler)
	mux.HandleFunc("GET /api/v1/runs", api.listRunsHandler)
	mux.HandleFunc("POST /api/v1/runs", api.createRunHandler)
	mux.HandleFunc("GET /api/v1/runs/{id}", api.getRunStatusHandler)
	mux.HandleFunc("GET /api/v1/runs/{id}/predictions", api.listRunPredictionsHandler)
	mux.HandleFunc("GET /api/v1/runs/{id}/events", api.runEventsHandler)
	mux.HandleFunc("GET /api/v1/models", api.listModelsHandler)
	mux.HandleFunc("GET /api/v1/datasets", api.listDatasetsHandler)
	mux.HandleFunc("GET /api/v1/datasets/{id}/transactions", api.getTransactionsHandler)
	mux.HandleFunc("POST /api/v1/datasets", api.uploadDatasetHandler)
	// middleware
	var handler http.Handler = mux
	handler = rateLimit(handler)
	handler = requestLogger(handler)

	return handler
}

// writeJSON sends a JSON response with the given HTTP status code
func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write JSON response", "err", err)
	}

}

// statusRecorder captures the response status and forwards
// the write operations to the original ResponseWriter
// It wraps the real writer so requestLogger can observe
// the status while the handler writes the response normally
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader records and forwards only the first status code
func (w *statusRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Write records the implicit 200 status before forwarding the response body
// Writing a body without an explicit status sends 200 OK
func (w *statusRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(body)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// http logger middleware, it logs request metadata and elapsed time after the handler finishes
// the path avoids logging query values
func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(recorder, r)

		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}

		slog.Info("HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration", time.Since(start),
			"remote_addr", clientIP(r),
			"user_agent", r.UserAgent(),
		)
	})
}

// healthHandler reports that the API process is responding
func healthHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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

// listDatasetsHandler responds with all available datasets (built-in first, then uploads)
// wrapped in a JSON object under the "datasets" key.
func (api *apiServer) listDatasetsHandler(w http.ResponseWriter, r *http.Request) {
	datasets, err := database.ListDatasets(r.Context(), api.pool)
	if err != nil {
		slog.Error("list datasets", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list datasets",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"datasets": datasets,
	})
}

// maxDatasetUploadBytes caps incoming CSV uploads at 50 MB (50 * 2^20 bytes).
const maxDatasetUploadBytes int64 = 50 << 20

// uploadDatasetHandler accepts a multipart/form-data request containing a "file" CSV field,
// validates its headers and rows before opening a database transaction, and imports it into PostgreSQL.
func (api *apiServer) uploadDatasetHandler(w http.ResponseWriter, r *http.Request) {
	// Enforce a hard upper bound on the request body size before reading from the network.
	r.Body = http.MaxBytesReader(w, r.Body, maxDatasetUploadBytes)

	// Buffer up to 8 MB of the upload in RAM and spill anything larger to a temporary file on disk.
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
				"error": "CSV upload exceeds 50MB limit",
			})
			return
		}

		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "expected multipart form with a CSV file",
		})
		return
	}

	// Clean up any temporary files written to disk if the upload exceeded the 8 MB RAM threshold.
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "choose a CSV file"})
		return
	}
	defer file.Close()

	// Strip any client-supplied directory paths so only the base filename is stored.
	filename := filepath.Base(header.Filename)
	if filename == "." || filename == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "CSV filename is required",
		})
		return
	}

	// Pass 1: Dry-run validation over the entire CSV so malformed files return 400 Bad Request
	// without opening a database transaction or writing uncommitted rows.
	if err := database.ParsePaySimCSV(file, func(rows []database.PaySimCSVRow) error { return nil }); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
				"error": "CSV upload exceeds the 50 MB limit",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		})
		return
	}

	// Rewind the file reader back to byte 0 after Pass 1 reached EOF.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		slog.Error("rewind validated dataset csv", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not process CSV",
		})
		return
	}

	// Pass 2: Stream the validated CSV into PostgreSQL inside a single atomic transaction.
	dataset, err := database.ImportPaySimDataset(r.Context(), api.pool, filename, file)
	if err != nil {
		slog.Error("import dataset", "filename", filename, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not import dataset",
		})
		return
	}

	writeJSON(w, http.StatusCreated, dataset)
}

func (api *apiServer) getTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if datasetID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "dataset ID must be positive integer",
		})
		return
	}

	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "dataset ID must be a positive integer",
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

	validTypes := map[string]struct{}{
		"CASH_IN":  {},
		"CASH_OUT": {},
		"DEBIT":    {},
		"PAYMENT":  {},
		"TRANSFER": {},
	}

	typeName := ""
	if value := query.Get("type_name"); value != "" {
		if _, ok := validTypes[value]; !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid transaction type filter",
			})
			return
		}
		typeName = value
	}

	var fraud *bool
	if value := query.Get("is_fraud"); value != "" {
		parsedBool, err := strconv.ParseBool(value)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid transaction fraud filter",
			})
			return
		}
		fraud = &parsedBool
	}

	filter := database.TransactionFilter{
		TypeName: typeName,
		Fraud:    fraud,
	}

	transactions, totalTransactions, err := database.ListTransactions(
		r.Context(),
		api.pool,
		datasetID,
		filter,
		skip,
		limit,
	)
	if err != nil {
		slog.Error("list dataset transactions", "dataset_id", datasetID, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list dataset transactions",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions":       transactions,
		"total_transactions": totalTransactions,
		"limit":              limit,
		"skip":               skip,
	})
}
