package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// modelRegistry holds the loaded ONNX model sessions and the corresponding artifact ID
type modelRegistry map[int64]*onnx.FraudModel

// get returns the loaded FraudModel of the artifact ID
func (registry modelRegistry) get(artifactID int64) (*onnx.FraudModel, bool) {
	model, ok := registry[artifactID]
	return model, ok
}

// close destroys every ONNX model session in the registry
func (registry modelRegistry) close() error {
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

// loadModelRegistry registers discovered artifacts and laods their ONNX sessions
func loadModelRegistry(
	ctx context.Context,
	pool *pgxpool.Pool,
	modelsRoot string,
) (registry modelRegistry, err error) {
	artifacts, err := discoverArtifacts(modelsRoot)
	if err != nil {
		return nil, err
	}

	registry = make(modelRegistry, len(artifacts))

	// If any artifacts fails to load, close the session already loaded
	defer func() {
		if err != nil {
			err = errors.Join(err, registry.close())
			registry = nil
		}
	}()

	for _, artifact := range artifacts {
		artifactID, err := database.RegisterArtifact(ctx, pool, artifact)
		if err != nil {
			return nil, fmt.Errorf(
				"register artifact %q: %w",
				artifact.ArtifactPath,
				err,
			)
		}

		modelPath := filepath.Join(modelsRoot, artifact.ArtifactPath, "model.onnx")
		model, err := onnx.NewFraudModel(modelPath)
		if err != nil {
			return nil, fmt.Errorf(
				"load ONNX model for artifact %d from %q: %w",
				artifactID,
				modelPath,
				err,
			)
		}

		registry[artifactID] = model
		log.Printf("Loaded ONNX moedel for artifact %d (%s)", artifactID, artifact.ArtifactPath)
	}

	return registry, nil
}
