package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Transaction contains the database values needed for one prediction
type Transaction struct {
	ID                    int64
	TypeName              string
	Amount                float32
	OriginBalanceOld      float32
	DestinationBalanceOld float32
}

// NextTransactions reads up to limit transactions after afterID
func NextTransactions(ctx context.Context, pool *pgxpool.Pool, datasetID int64, afterID int64, limit int) ([]Transaction, error) {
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
