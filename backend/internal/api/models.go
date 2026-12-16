package api

import (
	"log/slog"
	"net/http"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
)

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
