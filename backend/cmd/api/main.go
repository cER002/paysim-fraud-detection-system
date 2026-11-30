package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	runtimePath, ok := os.LookupEnv("ONNXRUNTIME_LIB")
	if !ok || runtimePath == "" {
		return fmt.Errorf("ONNXRUNTIME_LIB must be set to the ONNX Runtime shared-library path")
	}

	modelPath, ok := os.LookupEnv("ONNX_MODEL_PATH")
	if !ok || modelPath == "" {
		return fmt.Errorf("ONNX_MODEL_PATH must be set to the ONNX model file path")
	}

	metricsPath := filepath.Join(filepath.Dir(modelPath), "metrics.json")

	metricsJSON, err := os.ReadFile(metricsPath)
	if err != nil {
		return fmt.Errorf("read model metrics %q: %w", metricsPath, err)
	}

	var artifactMetrics database.ArtifactMetrics
	if err := json.Unmarshal(metricsJSON, &artifactMetrics); err != nil {
		return fmt.Errorf("parse model metrics %q: %w", metricsPath, err)
	}

	log.Printf("Loaded model metadata: type=%s artifact=%s",
		artifactMetrics.ModelType,
		artifactMetrics.ArtifactPath,
	)

	ctx := context.Background()

	pool, err := database.Open(ctx, database.Config{
		Host:     os.Getenv("DB_HOST"),
		Port:     os.Getenv("DB_PORT"),
		User:     os.Getenv("POSTGRES_USER"),
		Password: os.Getenv("POSTGRES_PASSWORD"),
		Database: os.Getenv("POSTGRES_DB"),
	})
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()

	log.Println("Connected to PostgreSQL")

	artifactID, err := database.RegisterArtifact(ctx, pool, artifactMetrics)
	if err != nil {
		return fmt.Errorf("register model artifact: %w", err)
	}

	log.Printf("Model artifact is registered with ID %d", artifactID)

	runID, err := database.CreateRun(ctx, pool, artifactID)
	if err != nil {
		return fmt.Errorf("create prediction run: %w", err)
	}

	log.Printf("Created prediction run with ID %d", runID)

	if err := onnx.InitializeRuntime(runtimePath); err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, onnx.ShutdownRuntime())
	}()

	model, err := onnx.NewFraudModel(modelPath)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, model.Close())
	}()

	if err := database.StartRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("start prediction run: %w", err)
	}

	log.Printf("Started prediction run %d", runID)

	const (
		pageSize = 100
		maxPages = 10
	)
	var afterID int64

	for page := range maxPages {
		transactions, err := database.NextTransactions(ctx, pool, afterID, pageSize)
		if err != nil {
			return fmt.Errorf("read transaction page %d: %w", page+1, err)
		}
		if len(transactions) == 0 {
			log.Println("No more transactions to read")
			break
		}

		features := make([]onnx.TransactionFeatures, len(transactions))
		for i, transaction := range transactions {
			features[i] = onnx.TransactionFeatures{
				TypeName:              transaction.TypeName,
				Amount:                transaction.Amount,
				OriginBalanceOld:      transaction.OriginBalanceOld,
				DestinationBalanceOld: transaction.DestinationBalanceOld,
			}
		}

		predictions, err := model.BatchPredict(features)
		if err != nil {
			return fmt.Errorf("predict transaction page %d: %w", page+1, err)
		}

		results := make([]database.PredictionResult, len(predictions))

		for i, prediction := range predictions {
			results[i] = database.PredictionResult{
				TransactionID: transactions[i].ID,
				IsFlagged:     prediction.Class1Probability >= 0.5,
				Confidence:    prediction.Class1Probability,
			}
		}

		if err := database.SavePredictions(ctx, pool, runID, results); err != nil {
			return fmt.Errorf("save predictions for page %d: %w", page+1, err)
		}

		for i, prediction := range predictions {
			log.Printf(
				"Prediction for transaction %d: label=%d class-1 probability=%.6f",
				transactions[i].ID,
				prediction.Label,
				prediction.Class1Probability,
			)
		}

		afterID = transactions[len(transactions)-1].ID
	}

	if err := database.CompleteRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("complete prediction run: %w", err)
	}

	log.Printf("Completed prediction run %d", runID)

	return nil
}
