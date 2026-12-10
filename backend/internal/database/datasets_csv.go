package database

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// datasetImportBatchSize controls how many parsed CSV rows are buffered in memory
// before handing them off to the consumer callback.
const datasetImportBatchSize = 1000

// expectedHeaders defines the exact column layout of a standard 11-column PaySim CSV.
var expectedHeaders = []string{
	"step",
	"type",
	"amount",
	"nameOrig",
	"oldbalanceOrg",
	"newbalanceOrig",
	"nameDest",
	"oldbalanceDest",
	"newbalanceDest",
	"isFraud",
	"isFlaggedFraud",
}

// PaySimCSVRow represents a single validated transaction record parsed from a PaySim CSV.
// Note that isFlaggedFraud is validated during parsing but omitted here since it is not stored.
type PaySimCSVRow struct {
	Step                  int32
	TypeName              string
	Amount                float64
	OriginAccountID       string
	OriginBalanceOld      float64
	OriginBalanceNew      float64
	DestinationAccountID  string
	DestinationBalanceOld float64
	DestinationBalanceNew float64
	IsFraud               bool
}

// validatePaySimCSV checks that the first row matches expectedHeaders in count, order, and spelling.
// It strips any leading UTF-8 BOM and surrounding whitespace so files saved from Excel still pass.
func validatePaySimCSV(header []string) error {
	if len(header) != len(expectedHeaders) {
		return fmt.Errorf(
			"invalid csv header: expected %d , got %d",
			len(expectedHeaders),
			len(header),
		)
	}

	normalized := make([]string, len(expectedHeaders))
	for i := range expectedHeaders {
		col := strings.Trim(header[i], "\ufeff")
		normalized[i] = strings.TrimSpace(col)
	}

	if !slices.Equal(normalized, expectedHeaders) {
		return fmt.Errorf(
			"invalid csv header: expected %v, got %v",
			expectedHeaders,
			normalized,
		)
	}

	return nil
}

// validateNumeric19_4 ensures raw text fits PostgreSQL NUMERIC(19, 4) without rounding
// or overflow: plain non-negative decimal digits, at most 15 integer digits, and at most 4 decimal places.
func validateNumeric19_4(raw string) error {
	if raw == "" {
		return fmt.Errorf("empty value")
	}

	intPart, fracPart, hasDot := strings.Cut(raw, ".")
	if strings.Contains(fracPart, ".") {
		return fmt.Errorf("multiple decimal points")
	}
	if intPart == "" && fracPart == "" {
		return fmt.Errorf("missing digits")
	}

	for i := range intPart {
		if intPart[i] < '0' || intPart[i] > '9' {
			return fmt.Errorf("invalid integer part")
		}
	}

	for i := range fracPart {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return fmt.Errorf("invalid fractional part")
		}
	}

	trimmedInt := strings.TrimLeft(intPart, "0")
	if len(trimmedInt) > 15 {
		return fmt.Errorf("exceeds 15 integer digits for NUMERIC(19, 4)")
	}
	if hasDot && len(fracPart) > 4 {
		return fmt.Errorf("exceeds 4 decimal places for NUMERIC(19, 4)")
	}

	return nil

}

// ParsePaySimCSV streams a PaySim CSV from input, validates each row, and passes
// chunks of up to datasetImportBatchSize rows to consume.
//
// Streaming in fixed batches keeps memory usage flat regardless of file size.
// Each batch passed to consume gets a fresh backing slice so callers may safely
// retain it after consume returns.
func ParsePaySimCSV(
	input io.Reader,
	consume func(rows []PaySimCSVRow) error,
) error {
	if consume == nil {
		return fmt.Errorf("csv consumer is required")
	}

	reader := csv.NewReader(input)

	// Read and validate the header row (row 1 in the file) before streaming data rows.
	header, err := reader.Read()
	if err != nil {
		return fmt.Errorf("reading csv header: %w", err)
	}
	if err := validatePaySimCSV(header); err != nil {
		return err
	}

	batch := make([]PaySimCSVRow, 0, datasetImportBatchSize)
	rowNumber := 1 // Tracks the 1-based line number in the CSV for clear error messages.

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		rowNumber++
		if err != nil {
			return fmt.Errorf("csv row %d: %w", rowNumber, err)
		}

		// Step represents the simulated hour (1-based).
		step64, err := strconv.ParseInt(strings.TrimSpace(record[0]), 10, 32)
		if err != nil || step64 < 1 {
			return fmt.Errorf("csv row %d: step must be a positive integer", rowNumber)
		}
		step := int32(step64)

		// Ensure transaction type matches one of the 5 seeded lookup codes in transaction_type.
		typeName := strings.TrimSpace(record[1])
		switch typeName {
		case "CASH_IN", "CASH_OUT", "DEBIT", "PAYMENT", "TRANSFER":
		default:
			return fmt.Errorf("csv row %d: unsupported type %q", rowNumber, typeName)
		}

		// parseAmount parses a monetary column and rejects NaN, Inf, or negative values
		// that would fail PostgreSQL NUMERIC(19, 4) insertion.
		parseAmount := func(column int, name string) (float64, error) {
			raw := strings.TrimSpace(record[column])
			if err := validateNumeric19_4(raw); err != nil {
				return 0, fmt.Errorf("csv row %d: %s (%w)", rowNumber, name, err)
			}

			value, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
				return 0, fmt.Errorf("csv row %d: %s must be a finite non-negative number", rowNumber, name)
			}
			return value, nil
		}

		amount, err := parseAmount(2, "amount")
		if err != nil {
			return err
		}
		originOld, err := parseAmount(4, "oldBalanceOrg")
		if err != nil {
			return err
		}
		originNew, err := parseAmount(5, "newbalanceOrig")
		if err != nil {
			return err
		}
		destinationOld, err := parseAmount(7, "oldbalanceDest")
		if err != nil {
			return err
		}
		destinationNew, err := parseAmount(8, "newbalanceDest")
		if err != nil {
			return err
		}

		// Account IDs map to foreign keys in the account table and cannot be blank.
		originID := strings.TrimSpace(record[3])
		destinationID := strings.TrimSpace(record[6])
		if originID == "" || destinationID == "" {
			return fmt.Errorf("csv row %d: account ID cannot be empty", rowNumber)
		}

		// PaySim encodes boolean flags as 0 or 1 integers.
		fraud, err := strconv.Atoi(record[9])
		if err != nil || (fraud != 0 && fraud != 1) {
			return fmt.Errorf("csv row %d: isFraud must be 0 or 1", rowNumber)
		}

		flaggedFraud, err := strconv.Atoi(record[10])
		if err != nil || (flaggedFraud != 0 && flaggedFraud != 1) {
			return fmt.Errorf("csv row %d: isFlaggedFraud must be 0 or 1", rowNumber)
		}

		batch = append(batch, PaySimCSVRow{
			Step:                  step,
			TypeName:              typeName,
			Amount:                amount,
			OriginAccountID:       originID,
			OriginBalanceOld:      originOld,
			OriginBalanceNew:      originNew,
			DestinationAccountID:  destinationID,
			DestinationBalanceOld: destinationOld,
			DestinationBalanceNew: destinationNew,
			IsFraud:               fraud == 1,
		})

		// Flush full batches to the consumer and allocate a fresh slice for the next chunk.
		if len(batch) == datasetImportBatchSize {
			if err := consume(batch); err != nil {
				return fmt.Errorf("import csv ending at row %d: %w", rowNumber, err)
			}
			batch = make([]PaySimCSVRow, 0, datasetImportBatchSize)
		}
	}

	if rowNumber == 1 {
		return fmt.Errorf("csv contains no transaction rows")
	}

	// Flush any remaining rows that did not fill a complete batch before EOF.
	if len(batch) > 0 {
		if err := consume(batch); err != nil {
			return fmt.Errorf("import final csv batch: %w", err)
		}
	}

	return nil
}
