package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"time"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// processPredictionRun predicts and saves a bounded set of transactions for a run.
func processPredictionRun(
	ctx context.Context,
	pool *pgxpool.Pool,
	model *onnx.FraudModel,
	runID int64,
	threshold float32,
) (err error) {
	if err := database.StartRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("start prediction run: %w", err)
	}

	slog.Info("started prediction run", "run_id", runID)

	runCompleted := false
	defer func() {
		if runCompleted {
			return
		}

		failCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err = errors.Join(err, database.FailRun(failCtx, pool, runID))
	}()

	const pageSize = 100
	var afterID int64
	totalProcessed := 0

	for page := 0; ; page++ {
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
				IsFlagged:     prediction.Class1Probability >= threshold,
				Confidence:    prediction.Class1Probability,
			}
		}

		if err := database.SavePredictions(ctx, pool, runID, results); err != nil {
			return fmt.Errorf("save predictions for page %d: %w", page+1, err)
		}

		totalProcessed += len(transactions)

		if (page+1)%100 == 0 {
			slog.Info(
				"prediction progress",
				"run_id", runID,
				"transactions_processed", totalProcessed,
			)
		}

		afterID = transactions[len(transactions)-1].ID
	}

	if err := database.CompleteRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("complete prediction run: %w", err)
	}

	runCompleted = true
	slog.Info("Compeleted prediction run",
		"run_id", runID,
		"transactions_processed", totalProcessed,
	)
	return nil
}
