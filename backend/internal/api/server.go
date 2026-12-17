package api

import (
	"net/http"
	"sync"

	reg "github.com/cER002/paysim-fraud-detection-system/backend/internal/registry"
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
	mux.HandleFunc("/", notFoundHandler)
	// middleware
	var handler http.Handler = mux
	handler = rateLimit(handler)
	handler = requestLogger(handler)

	return handler
}

// healthHandler reports that the API process is responding
func healthHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "unknown route")
}
