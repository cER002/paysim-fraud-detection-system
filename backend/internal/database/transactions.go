package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TransactionFeatures contains the database values needed for one prediction
type TransactionFeatures struct {
	ID                    int64
	TypeName              string
	Amount                float32
	OriginBalanceOld      float32
	DestinationBalanceOld float32
}

// NextTransactions reads up to limit transactions after afterID
func NextTransactions(ctx context.Context, pool *pgxpool.Pool, datasetID int64, afterID int64, limit int) ([]TransactionFeatures, error) {
	if datasetID <= 0 {
		return nil, fmt.Errorf("dataset id must be positive")
	}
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
        WHERE t.transaction_id > $1 AND t.dataset_id = $2
        ORDER BY t.transaction_id
        LIMIT $3
	`, afterID, datasetID, limit)
	if err != nil {
		return nil, fmt.Errorf("query transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]TransactionFeatures, 0, limit)

	for rows.Next() {
		var transaction TransactionFeatures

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

// TransactionFilter narrows the transaction list; zero values mean "no filter"
type TransactionFilter struct {
	TypeName string // "" means every type
	Fraud    *bool  // nil means fraud and legitimate
}

// TransactionRow is one transaction as shown in the browse table
type TransactionRow struct {
	TransactionID      int64   `json:"transaction_id"`
	Step               int32   `json:"step"`
	TypeName           string  `json:"type_name"`
	Amount             float64 `json:"amount"`
	OriginAccount      string  `json:"origin_account_id"`
	DestinationAccount string  `json:"destination_account_id"`
	IsFraud            bool    `json:"is_fraud"`
}

// transactionWher builds the WHERE clause and its arguments from the filter
func transactionWhere(datasetID int64, filter TransactionFilter) (string, []any) {
	conditions := []string{"t.dataset_id = $1"}
	args := []any{datasetID}

	if filter.TypeName != "" {
		conditions = append(conditions, fmt.Sprintf("tt.type_name = $%d", len(conditions)+1))
		args = append(args, filter.TypeName)
	}

	if filter.Fraud != nil {
		conditions = append(conditions, fmt.Sprintf("t.is_fraud = $%d", len(conditions)+1))
		args = append(args, *filter.Fraud)
	}

	return strings.Join(conditions, " AND "), args
}

// ListTransactions returns one page of a dataset's transactions and the total match count
func ListTransactions(
	ctx context.Context,
	pool *pgxpool.Pool,
	datasetID int64,
	filter TransactionFilter,
	skip int,
	limit int,
) ([]TransactionRow, int64, error) {
	if datasetID <= 0 {
		return nil, 0, fmt.Errorf("dataset id must be positive")
	}

	if skip < 0 {
		return nil, 0, fmt.Errorf("skip cannot be negative")
	}

	if limit <= 0 || limit > 100 {
		return nil, 0, fmt.Errorf("page size must be between 1 and 100")
	}

	where, args := transactionWhere(datasetID, filter)
	from := `
		FROM transaction_ AS t
		JOIN transaction_type AS tt ON tt.type_code = t.type_code
		WHERE ` + where

	var total int64
	if err := pool.QueryRow(ctx, "SELECT count(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count transactions: %w", err)
	}

	page := fmt.Sprintf(" ORDER BY t.transaction_id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := pool.Query(ctx, `
		SELECT
			t.transaction_id,
			t.step,
			tt.type_name,
			t.amount::float8,
			t.origin_account_id,
			t.destination_account_id,
			t.is_fraud`+from+page, append(args, limit, skip)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]TransactionRow, 0, limit)
	for rows.Next() {
		var transaction TransactionRow
		if err := rows.Scan(
			&transaction.TransactionID,
			&transaction.Step,
			&transaction.TypeName,
			&transaction.Amount,
			&transaction.OriginAccount,
			&transaction.DestinationAccount,
			&transaction.IsFraud,
		); err != nil {
			return nil, 0, fmt.Errorf("read transaction row: %w", err)
		}
		transactions = append(transactions, transaction)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate transaction rows: %w", err)
	}

	return transactions, total, nil
}
