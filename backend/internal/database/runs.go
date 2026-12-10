package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RunStatus contains the identifier and current status of a model run.
type RunStatus struct {
	ArtifactID      int64    `json:"artifact_id"`
	RunID           int64    `json:"run_id"`
	DatasetID       int64    `json:"dataset_id"`
	Status          string   `json:"status"`
	PredictionCount int64    `json:"prediction_count"`
	Threshold       float32  `json:"threshold"`
	Accuracy        *float32 `json:"accuracy"`
	Precision       *float32 `json:"precision"`
	Recall          *float32 `json:"recall"`
	F1              *float32 `json:"f1"`
}

// CreateRun adds a queued predictions run for an artifact and returns its ID
func CreateRun(
	ctx context.Context,
	pool *pgxpool.Pool,
	artifactID int64,
	datasetID int64,
	threshold float32,
) (int64, error) {
	var runID int64

	err := pool.QueryRow(ctx, `
		INSERT INTO model_run (artifact_id, dataset_id, decision_threshold)
		VALUES ($1, $2, $3)
		RETURNING run_id
	`, artifactID, datasetID, threshold).Scan(&runID)
	if err != nil {
		return 0, fmt.Errorf("create prediction run: %w", err)
	}

	return runID, nil
}

// StartRun marks a queued prediction run as running
func StartRun(ctx context.Context, pool *pgxpool.Pool, runID int64) error {
	result, err := pool.Exec(ctx, `
		UPDATE model_run
		SET status = 'running', started_at = now()
		WHERE run_id = $1 AND status = 'queued'
	`, runID)
	if err != nil {
		return fmt.Errorf("start prediction run: %w", err)
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("prediction run %d was not queued", runID)
	}

	return nil
}

// CompleteRun marks a running prediction as completed
func CompleteRun(ctx context.Context, pool *pgxpool.Pool, runID int64) error {
	result, err := pool.Exec(ctx, `
		WITH counts AS (
			SELECT
				count(*) AS total,
				count(*) FILTER (WHERE p.is_flagged AND t.is_fraud) AS tp,
				count(*) FILTER (WHERE p.is_flagged AND NOT t.is_fraud) AS fp,
				count(*) FILTER (WHERE NOT p.is_flagged AND t.is_fraud) AS fn,
				count(*) FILTER (WHERE NOT p.is_flagged AND NOT t.is_fraud) AS tn
			FROM prediction p
			JOIN transaction_ t ON t.transaction_id = p.transaction_id
			JOIN model_run r ON r.run_id = p.run_id
			WHERE p.run_id = $1
				AND t.dataset_id = r.dataset_id
		)
		UPDATE model_run AS r
		SET status = 'completed',
			completed_at = now(),
			model_accuracy = (counts.tp + counts.tn)::real / NULLIF(counts.total, 0),
			model_precision = counts.tp::real / NULLIF(counts.tp + counts.fp, 0),
			model_recall = counts.tp::real / NULLIF(counts.tp + counts.fn, 0),
			model_f1 = (2 * counts.tp)::real
				/ NULLIF(2 * counts.tp + counts.fp + counts.fn, 0)
		FROM counts
		WHERE r.run_id = $1 AND r.status = 'running'
	`, runID)
	if err != nil {
		return fmt.Errorf("complete prediction run: %w", err)
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("prediction run %d was not running", runID)
	}

	return nil
}

// FailRun marks a running prediction run as failed
func FailRun(ctx context.Context, pool *pgxpool.Pool, runID int64) error {
	result, err := pool.Exec(ctx, `
        UPDATE model_run
        SET status = 'failed', completed_at = now()
        WHERE run_id = $1 AND status IN ('running', 'queued')
    `, runID)
	if err != nil {
		return fmt.Errorf("fail prediction run: %w", err)
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("prediction run %d was not running", runID)
	}

	return nil
}

// DeleteRunPredictions removes any partial predictions inserted by a failed run.
func DeleteRunPredictions(
	ctx context.Context,
	pool *pgxpool.Pool,
	runID int64,
) error {
	if _, err := pool.Exec(ctx, `
		DELETE FROM prediction
		WHERE run_id = $1
	`, runID); err != nil {
		return fmt.Errorf("delete run %d predictions: %w", runID, err)
	}

	return nil
}

// GetRunStatus retrieves a model run's current status
func GetRunStatus(ctx context.Context, pool *pgxpool.Pool, runID int64) (RunStatus, error) {
	var status RunStatus

	err := pool.QueryRow(ctx, `
		SELECT
			r.artifact_id,
			r.run_id,
			r.dataset_id,
			r.status,
			(SELECT count(*) FROM prediction p WHERE p.run_id = r.run_id),
			r.decision_threshold,
			r.model_accuracy,
			r.model_precision,
			r.model_recall,
			r.model_f1
		FROM model_run AS r
		WHERE r.run_id = $1
	`, runID).Scan(
		&status.ArtifactID,
		&status.RunID,
		&status.DatasetID,
		&status.Status,
		&status.PredictionCount,
		&status.Threshold,
		&status.Accuracy,
		&status.Precision,
		&status.Recall,
		&status.F1,
	)

	if err != nil {
		return RunStatus{}, fmt.Errorf("get prediction run %d: %w", runID, err)
	}

	return status, nil
}

// ListRunStatuses retrieves a page of runs, newest first, and returns the total run count
func ListRunStatuses(
	ctx context.Context,
	pool *pgxpool.Pool,
	skip int,
	limit int,
) ([]RunStatus, int64, error) {
	if skip < 0 {
		return nil, 0, fmt.Errorf("run skip cannot be negative")
	}
	if limit <= 0 || limit > 100 {
		return nil, 0, fmt.Errorf("run page size must be between 1 and 100")
	}

	var totalRuns int64
	err := pool.QueryRow(ctx, `
        SELECT count(*)
        FROM model_run
    `).Scan(&totalRuns)
	if err != nil {
		return nil, 0, fmt.Errorf("count prediction runs: %w", err)
	}

	rows, err := pool.Query(ctx, `
        SELECT
			r.artifact_id,
            r.run_id,
			r.dataset_id,
            r.status,
            (SELECT count(*) FROM prediction p WHERE p.run_id = r.run_id),
			r.decision_threshold,
            r.model_accuracy,
            r.model_precision,
            r.model_recall,
            r.model_f1
        FROM model_run AS r
        ORDER BY r.run_id DESC
        LIMIT $1
        OFFSET $2
    `, limit, skip)
	if err != nil {
		return nil, 0, fmt.Errorf("list prediction runs: %w", err)
	}
	defer rows.Close()

	runs := make([]RunStatus, 0, limit)
	for rows.Next() {
		var run RunStatus
		if err := rows.Scan(
			&run.ArtifactID,
			&run.RunID,
			&run.DatasetID,
			&run.Status,
			&run.PredictionCount,
			&run.Threshold,
			&run.Accuracy,
			&run.Precision,
			&run.Recall,
			&run.F1,
		); err != nil {
			return nil, 0, fmt.Errorf("read prediction run: %w", err)
		}
		runs = append(runs, run)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate prediction runs: %w", err)
	}

	return runs, totalRuns, nil
}
