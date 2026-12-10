package prediction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BatchRun predicts and saves predictions for the whole dataset.
// onStarted runs after the run has been marked as running in the database.
func BatchRun(
	ctx context.Context,
	pool *pgxpool.Pool,
	model *onnx.FraudModel,
	runID int64,
	datasetID int64,
	threshold float32,
	onStarted func(),
) (err error) {
	if err := database.StartRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("start prediction run: %w", err)
	}

	slog.Info("started prediction run", "run_id", runID)
	onStarted()

	runCompleted := false
	defer func() {
		if runCompleted {
			return
		}

		failCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err = errors.Join(err,
			database.DeleteRunPredictions(failCtx, pool, runID),
			database.FailRun(failCtx, pool, runID))
	}()

	const pageSize = 1000
	var afterID int64
	totalProcessed := 0

	for page := 0; ; page++ {
		transactions, err := database.NextTransactions(ctx, pool, datasetID, afterID, pageSize)
		if err != nil {
			return fmt.Errorf("read transaction page %d: %w", page+1, err)
		}

		if len(transactions) == 0 {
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

		afterID = transactions[len(transactions)-1].ID
	}

	if err := database.CompleteRun(ctx, pool, runID); err != nil {
		return fmt.Errorf("complete prediction run: %w", err)
	}

	runCompleted = true
	slog.Info("Completed prediction run",
		"run_id", runID,
		"decision_threshold", threshold,
		"transactions_processed", totalProcessed,
	)
	return nil
}
