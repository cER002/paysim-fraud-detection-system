package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TransactionPrediction contains a transaction's ground truth and prediction for a run
type TransactionPrediction struct {
	TransactionID int64    `json:"transaction_id"`
	IsFraud       bool     `json:"is_fraud"`
	IsFlagged     bool     `json:"is_flagged"`
	Confidence    *float32 `json:"confidence"`
}

// PredictionResult contains one transaction's prediction values for saving later
type PredictionResult struct {
	TransactionID int64
	IsFlagged     bool
	Confidence    float32
}

// SavePrediction stores one transaction's prediction for a run
func SavePrediction(
	ctx context.Context,
	pool *pgxpool.Pool,
	runID int64,
	transactionID int64,
	isFlagged bool,
	confidence float32,
) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO prediction (
		run_id,
		transaction_id,
		is_flagged,
		model_confidence
		)
		VALUES ($1, $2, $3, $4)
	`,
		runID,
		transactionID,
		isFlagged,
		confidence)
	if err != nil {
		return fmt.Errorf("save prediction for transaction %d: %w", transactionID, err)
	}

	return nil
}

// SavePredictions saves all prediction results for one page
func SavePredictions(
	ctx context.Context,
	pool *pgxpool.Pool,
	runID int64,
	predictions []PredictionResult,
) error {
	if len(predictions) == 0 {
		return nil
	}

	rows := pgx.CopyFromSlice(len(predictions), func(i int) ([]any, error) {
		prediction := predictions[i]
		return []any{
			runID,
			prediction.TransactionID,
			prediction.IsFlagged,
			prediction.Confidence,
		}, nil
	})

	copied, err := pool.CopyFrom(
		ctx,
		pgx.Identifier{"prediction"},
		[]string{"run_id", "transaction_id", "is_flagged", "model_confidence"},
		rows,
	)
	if err != nil {
		return fmt.Errorf("save prediction page: %w", err)
	}

	if copied != int64(len(predictions)) {
		return fmt.Errorf("saved %d predictions, expected %d", copied, len(predictions))
	}

	return nil
}

const runPredictionsWhere = `
	WHERE p.run_id = $1
		AND ($2::boolean IS NULL OR p.is_flagged = $2)
`

// ListRunPredictions retrieves a page of predictions for one run and returns their total count
func ListRunPredictions(
	ctx context.Context,
	pool *pgxpool.Pool,
	runID int64,
	flagged *bool,
	skip int,
	limit int,
) ([]TransactionPrediction, int64, error) {
	if runID <= 0 {
		return nil, 0, fmt.Errorf("run ID must be positive")
	}
	if skip < 0 {
		return nil, 0, fmt.Errorf("prediction skip cannot be negative")
	}
	if limit <= 0 || limit > 100 {
		return nil, 0, fmt.Errorf("prediction page size must be between 1 and 100")
	}

	var total int64
	err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM prediction AS p`+runPredictionsWhere,
		runID, flagged).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count predictions for run %d: %w", runID, err)
	}

	rows, err := pool.Query(ctx, `
		SELECT
			t.transaction_id,
			t.is_fraud,
			p.is_flagged,
			p.model_confidence
		FROM prediction AS p
		JOIN transaction_ AS t ON t.transaction_id = p.transaction_id`+runPredictionsWhere+`
		ORDER BY t.transaction_id
		LIMIT $3
		OFFSET $4
	`, runID, flagged, limit, skip)
	if err != nil {
		return nil, 0, fmt.Errorf("list predictions for run %d: %w", runID, err)
	}
	defer rows.Close()

	predictions := make([]TransactionPrediction, 0, limit)
	for rows.Next() {
		var prediction TransactionPrediction
		if err := rows.Scan(
			&prediction.TransactionID,
			&prediction.IsFraud,
			&prediction.IsFlagged,
			&prediction.Confidence,
		); err != nil {
			return nil, 0, fmt.Errorf("read prediction for run %d: %w", runID, err)
		}
		predictions = append(predictions, prediction)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate predictions for run %d: %w", runID, err)
	}

	return predictions, total, nil
}
