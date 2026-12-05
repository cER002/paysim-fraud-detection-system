package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ModelRegistry holds the loaded ONNX model sessions and the corresponding artifact ID
type ModelRegistry map[int64]*onnx.FraudModel

// Get returns the loaded FraudModel of the artifact ID
func (registry ModelRegistry) Get(artifactID int64) (*onnx.FraudModel, bool) {
	model, ok := registry[artifactID]
	return model, ok
}

// Close destroys every ONNX model session in the registry
func (registry ModelRegistry) Close() error {
	var err error

	for artifactID, model := range registry {
		if closeErr := model.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf(
				"close model for artifact %d: %w",
				artifactID,
				closeErr,
			))
		}
	}
	return err
}

// InitializeRegistry registers discovered artifacts and loads their ONNX sessions
func InitializeRegistry(
	ctx context.Context,
	pool *pgxpool.Pool,
	modelsRoot string,
) (registry ModelRegistry, err error) {
	artifacts, err := discoverArtifacts(modelsRoot)
	if err != nil {
		return nil, err
	}

	registry = make(ModelRegistry, len(artifacts))

	// If any artifacts fails to load, close the session already loaded
	defer func() {
		if err != nil {
			err = errors.Join(err, registry.Close())
			registry = nil
		}
	}()

	for _, artifact := range artifacts {
		var artifactID int64
		artifactID, err = database.RegisterArtifact(ctx, pool, artifact)
		if err != nil {
			return nil, fmt.Errorf(
				"register artifact %q: %w",
				artifact.ArtifactPath,
				err,
			)
		}

		modelPath := filepath.Join(modelsRoot, artifact.ArtifactPath, "model.onnx")
		var model *onnx.FraudModel
		model, err = onnx.NewFraudModel(modelPath)
		if err != nil {
			return nil, fmt.Errorf(
				"load ONNX model for artifact %d from %q: %w",
				artifactID,
				modelPath,
				err,
			)
		}

		registry[artifactID] = model
		slog.Info("loaded ONNX model for artifact", "artifact_id", artifactID, "artifact_path", modelPath)
	}

	return registry, nil
}

// discoverArtifacts searches the models root folder for directories that contain a model.onnx and metrics.json
// and returns an array of found models
func discoverArtifacts(modelsRoot string) ([]database.ArtifactMetrics, error) {
	entries, err := os.ReadDir(modelsRoot)
	if err != nil {
		return nil, fmt.Errorf("read models directory %q: %w", modelsRoot, err)
	}

	artifacts := make([]database.ArtifactMetrics, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		artifactDir := filepath.Join(modelsRoot, entry.Name())
		metricsPath := filepath.Join(artifactDir, "metrics.json")
		modelPath := filepath.Join(artifactDir, "model.onnx")

		if _, err := os.Stat(modelPath); err != nil {
			return nil, fmt.Errorf("check model file %q: %w", modelPath, err)
		}

		metricsJSON, err := os.ReadFile(metricsPath)
		if err != nil {
			return nil, fmt.Errorf("read model metrics %q: %w", metricsPath, err)
		}

		var metrics database.ArtifactMetrics
		if err := json.Unmarshal(metricsJSON, &metrics); err != nil {
			return nil, fmt.Errorf("parse model metrics %q: %w", metricsPath, err)
		}

		if metrics.ArtifactPath != entry.Name() {
			return nil, fmt.Errorf(
				"artifact path %q in %q must match its folder name %q",
				metrics.ArtifactPath,
				metricsPath,
				entry.Name(),
			)
		}

		artifacts = append(artifacts, metrics)
	}

	if len(artifacts) == 0 {
		return nil, fmt.Errorf("no complete model artifacts found in %q", modelsRoot)
	}

	return artifacts, nil
}
