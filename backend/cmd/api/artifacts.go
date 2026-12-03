package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
)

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
