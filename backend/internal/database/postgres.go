package database

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Config contains the info needed to connect to PostgreSQL
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

// ArtifactMetrics contains model details loaded from metrics.json
type ArtifactMetrics struct {
	ModelType       string          `json:"model_type"`
	ModelParameters json.RawMessage `json:"model_parameters"`
	FeatureSet      string          `json:"feature_set"`
	ModelAccuracy   float32         `json:"model_accuracy"`
	ModelPrecision  float32         `json:"model_precision"`
	ModelRecall     float32         `json:"model_recall"`
	ModelF1         float32         `json:"model_f1"`
	ModelPRAUC      float32         `json:"model_pr_auc"`
	ArtifactPath    string          `json:"artifact_path"`
	TrainedAt       time.Time       `json:"trained_at"`
}

// Transaction contains the database values needed for one prediction
type Transaction struct {
	ID                    int64
	TypeName              string
	Amount                float32
	OriginBalanceOld      float32
	DestinationBalanceOld float32
}

// PredictionResult contains one transaction's prediction values for saving later
type PredictionResult struct {
	TransactionID int64
	IsFlagged     bool
	Confidence    float32
}

// Open creates a PostgreSQL connection pool and checks if it can connect
func Open(ctx context.Context, config Config) (*pgxpool.Pool, error) {
	if config.Host == "" || config.Port == "" || config.User == "" || config.Database == "" {
		return nil, fmt.Errorf("database host, port, user, and database are required")
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(config.User, config.Password),
		Host:   net.JoinHostPort(config.Host, config.Port),
		Path:   "/" + config.Database,
	}

	pool, err := pgxpool.New(ctx, connectionURL.String())
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	return pool, nil
}

// NextTransactions reads up to limit transactions after afterID
func NextTransactions(ctx context.Context, pool *pgxpool.Pool, afterID int64, limit int) ([]Transaction, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("transaction limit must be positive")
	}

	rows, err := pool.Query(ctx, `
		SELECT
            t.transaction_id,
            tt.type_name,
            t.amount::real,
            t.origin_balance_old::real,
            t.destination_balance_old::real
        FROM transaction_ AS t
        JOIN transaction_type AS tt ON tt.type_code = t.type_code
        WHERE t.transaction_id > $1
        ORDER BY t.transaction_id
        LIMIT $2
	`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("query transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]Transaction, 0, limit)

	for rows.Next() {
		var transaction Transaction

		err := rows.Scan(
			&transaction.ID,
			&transaction.TypeName,
			&transaction.Amount,
			&transaction.OriginBalanceOld,
			&transaction.DestinationBalanceOld,
		)
		if err != nil {
			return nil, fmt.Errorf("read transaction row: %w", err)
		}

		transactions = append(transactions, transaction)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transaction rows: %w", err)
	}

	return transactions, nil
}

// RegisterArtifact stores model metadata and returns its database ID
func RegisterArtifact(
	ctx context.Context,
	pool *pgxpool.Pool,
	metrics ArtifactMetrics,
) (int64, error) {
	var artifactID int64

	err := pool.QueryRow(ctx, `
		INSERT INTO model_artifact (
			model_type,
			model_parameters,
            feature_set,
            model_accuracy,
            model_precision,
            model_recall,
            model_f1,
            model_pr_auc,
            artifact_path,
            trained_at
		)
		VALUES ($1, $2::jsonb, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (artifact_path)
		DO UPDATE SET artifact_path = EXCLUDED.artifact_path
		RETURNING artifact_id
	`,
		metrics.ModelType,
		string(metrics.ModelParameters),
		metrics.FeatureSet,
		metrics.ModelAccuracy,
		metrics.ModelPrecision,
		metrics.ModelRecall,
		metrics.ModelF1,
		metrics.ModelPRAUC,
		metrics.ArtifactPath,
		metrics.TrainedAt,
	).Scan(&artifactID)
	if err != nil {
		return 0, fmt.Errorf("register model artifact: %w", err)
	}

	return artifactID, nil
}

// CreateRun adds a queued predictions run for an artifact and returns its ID
func CreateRun(
	ctx context.Context,
	pool *pgxpool.Pool,
	artifactID int64,
) (int64, error) {
	var runID int64

	err := pool.QueryRow(ctx, `
		INSERT INTO model_run (artifact_id)
		VALUES ($1)
		RETURNING run_id
	`, artifactID).Scan(&runID)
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

// CompleteRun marks a running prediction as completed
func CompleteRun(ctx context.Context, pool *pgxpool.Pool, runID int64) error {
	result, err := pool.Exec(ctx, `
		UPDATE model_run
		SET status = 'completed', completed_at = now()
		WHERE run_id = $1 AND status = 'running'
	`, runID)
	if err != nil {
		return fmt.Errorf("complete prediction run: %w", err)
	}

	if result.RowsAffected() != 1 {
		return fmt.Errorf("prediction run %d was not running", runID)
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
