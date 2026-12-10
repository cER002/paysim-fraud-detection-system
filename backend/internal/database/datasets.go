package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Dataset represents a transaction dataset stored in PostgreSQL, either seeded at
// startup ("builtin") or uploaded by a user ("upload").
type Dataset struct {
	DatasetID        int64     `json:"dataset_id"`
	DatasetName      string    `json:"dataset_name"`
	SourceType       string    `json:"source_type"`
	OriginalFileName *string   `json:"original_filename"`
	RowCount         int64     `json:"row_count"`
	CreatedAt        time.Time `json:"created_at"`
}

// ListDatasets returns all available datasets, pinning the built-in dataset first
// followed by user uploads ordered from newest to oldest.
func ListDatasets(ctx context.Context, pool *pgxpool.Pool) ([]Dataset, error) {
	rows, err := pool.Query(ctx, `
	SELECT
		dataset_id,
		dataset_name,
		source_type,
		original_filename,
		row_count,
		created_at
	FROM dataset
	ORDER BY
		CASE source_type WHEN 'builtin' THEN 0 ELSE 1 END,
		created_at DESC,
		dataset_id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list datasets: %w", err)
	}
	defer rows.Close()

	// Initialize an empty slice so empty results serialize to [] in JSON rather than null.
	datasets := make([]Dataset, 0)
	for rows.Next() {
		var dataset Dataset
		if err := rows.Scan(
			&dataset.DatasetID,
			&dataset.DatasetName,
			&dataset.SourceType,
			&dataset.OriginalFileName,
			&dataset.RowCount,
			&dataset.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("read dataset: %w", err)
		}

		datasets = append(datasets, dataset)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate datasets: %w", err)
	}

	return datasets, nil
}

// ImportPaySimDataset streams a PaySim CSV from input into PostgreSQL inside a single
// transaction, creating the parent dataset record, upserting referenced accounts, and
// bulk-copying transactions in batches. If any step fails, the entire import rolls back.
func ImportPaySimDataset(
	ctx context.Context,
	pool *pgxpool.Pool,
	filename string,
	input io.Reader,
) (dataset Dataset, err error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return Dataset{}, fmt.Errorf("dataset filename is required")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Dataset{}, fmt.Errorf("begin dataset import: %w", err)
	}

	// Ensure uncommitted changes are rolled back on any early error return.
	// Uses context.Background() so cleanup still succeeds if the caller's ctx was canceled.
	committed := false
	defer func() {
		if committed {
			return
		}

		if rollBackErr := tx.Rollback(context.Background()); rollBackErr != nil && !errors.Is(rollBackErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback dataset import: %w", rollBackErr))
		}
	}()

	dataset.DatasetName = filename
	dataset.SourceType = "upload"
	dataset.OriginalFileName = &filename

	// Insert the parent dataset row first so child transaction_ rows can reference dataset_id.
	// row_count starts at 0 and is updated once all streamed batches finish.
	err = tx.QueryRow(ctx, `
		INSERT INTO dataset (dataset_name, source_type, original_filename)
		VALUES ($1, 'upload', $1)
		RETURNING dataset_id, created_at
	`, filename).Scan(&dataset.DatasetID, &dataset.CreatedAt)
	if err != nil {
		return Dataset{}, fmt.Errorf("create dataset record: %w", err)
	}

	var rowCount int64
	err = ParsePaySimCSV(input, func(rows []PaySimCSVRow) error {
		if err := importPaySimBatch(ctx, tx, dataset.DatasetID, rows); err != nil {
			return err
		}
		rowCount += int64(len(rows))
		return nil
	})
	if err != nil {
		return Dataset{}, fmt.Errorf("parse/import PaySim CSV: %w", err)
	}
	if rowCount == 0 {
		return Dataset{}, fmt.Errorf("csv contains no transaction rows")
	}

	_, err = tx.Exec(ctx,
		`UPDATE dataset SET row_count = $2 WHERE dataset_id = $1`,
		dataset.DatasetID,
		rowCount,
	)
	if err != nil {
		return Dataset{}, fmt.Errorf("update dataset row count: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Dataset{}, fmt.Errorf("commit dataset import: %w", err)
	}

	committed = true
	dataset.RowCount = rowCount
	return dataset, nil
}

// importPaySimBatch inserts a single chunk of parsed PaySim rows into Postgres by first
// ensuring all referenced account IDs exist, then streaming the transactions over binary COPY.
func importPaySimBatch(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	rows []PaySimCSVRow,
) error {
	// Maps CSV transaction type strings to their seeded primary keys in transaction_type.
	typeCodes := map[string]int32{
		"CASH_IN":  0,
		"CASH_OUT": 1,
		"DEBIT":    2,
		"PAYMENT":  3,
		"TRANSFER": 4,
	}

	// Collect all origin and destination accounts so we can bulk-insert new ones in one round-trip
	// before inserting transactions that reference them via foreign keys.
	accountIDs := make([]string, 0, len(rows)*2)
	for _, row := range rows {
		accountIDs = append(accountIDs, row.OriginAccountID, row.DestinationAccountID)
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO account (account_id)
		SELECT DISTINCT account_id
		FROM unnest($1::text[]) AS accounts(account_id)
		ON CONFLICT (account_id) DO NOTHING
	`, accountIDs)
	if err != nil {
		return fmt.Errorf("insert account IDs: %w", err)
	}

	// Stream rows directly into transaction_ using PostgreSQL's binary COPY protocol.
	copyRows := pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
		row := rows[i]
		typeCode, ok := typeCodes[row.TypeName]
		if !ok {
			return nil, fmt.Errorf("unsupported transaction type %q", row.TypeName)
		}

		return []any{
			datasetID,
			typeCode,
			row.OriginAccountID,
			row.OriginBalanceOld,
			row.OriginBalanceNew,
			row.DestinationAccountID,
			row.DestinationBalanceOld,
			row.DestinationBalanceNew,
			row.Amount,
			row.Step,
			row.IsFraud,
		}, nil
	})

	copied, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"transaction_"},
		[]string{
			"dataset_id",
			"type_code",
			"origin_account_id",
			"origin_balance_old",
			"origin_balance_new",
			"destination_account_id",
			"destination_balance_old",
			"destination_balance_new",
			"amount",
			"step",
			"is_fraud",
		},
		copyRows,
	)
	if err != nil {
		return fmt.Errorf("copy transaction batch: %w", err)
	}
	if copied != int64(len(rows)) {
		return fmt.Errorf("copied %d transaction rows; expected %d", copied, len(rows))
	}

	return nil
}
