package database

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const datasetImportBatchSize = 25000
const maxAmount = 1e15

var expectedHeaders = []string{
	"step", "type", "amount",
	"nameOrig", "oldbalanceOrg", "newbalanceOrig",
	"nameDest", "oldbalanceDest", "newbalanceDest",
	"isFraud", "isFlaggedFraud",
}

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

func ParsePaySimCSV(input io.Reader, consume func(rows []PaySimCSVRow) error) error {
	reader := csv.NewReader(bufio.NewReaderSize(input, 64*1024))
	reader.ReuseRecord = true

	header, err := reader.Read()
	if err != nil {
		return fmt.Errorf("reading csv header: %w", err)
	}
	if err := checkHeader(header); err != nil {
		return err
	}

	rowCount := 0
	batch := make([]PaySimCSVRow, 0, datasetImportBatchSize)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read csv file: %w", err)
		}

		line, _ := reader.FieldPos(0)

		row, err := parseRow(record)
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		batch = append(batch, row)

		if len(batch) == datasetImportBatchSize {
			if err := consume(batch); err != nil {
				return fmt.Errorf("consuming csv batch: %w", err)
			}
			batch = batch[:0]
		}

		rowCount++
	}

	if len(batch) != 0 {
		if err := consume(batch); err != nil {
			return fmt.Errorf("consuming csv batch: %w", err)
		}
	}

	if rowCount == 0 {
		return fmt.Errorf("csv file is header-only")
	}

	return nil
}

func checkHeader(header []string) error {
	if len(header) != len(expectedHeaders) {
		return fmt.Errorf("invalid csv header: expected %d, got %d", len(expectedHeaders), len(header))
	}

	// in case excel inserted this into the first column
	header[0] = strings.TrimPrefix(header[0], "\ufeff")

	for i := range expectedHeaders {
		col := header[i]
		if strings.TrimSpace(col) != expectedHeaders[i] {
			return fmt.Errorf("invalid csv header at column %d: expected %q, got %q", i+1, expectedHeaders[i], strings.TrimSpace(col))
		}
	}

	return nil
}

func parseRow(record []string) (PaySimCSVRow, error) {
	var row PaySimCSVRow

	step, err := strconv.ParseInt(strings.TrimSpace(record[0]), 10, 32)
	if err != nil || step < 1 {
		return row, fmt.Errorf("step must be a positive integer, got %q", record[0])
	}
	row.Step = int32(step)

	row.TypeName = strings.TrimSpace(record[1])
	if _, ok := typeCodes[row.TypeName]; !ok {
		return row, fmt.Errorf("unsupported type %q", row.TypeName)
	}

	row.OriginAccountID = strings.TrimSpace(record[3])
	row.DestinationAccountID = strings.TrimSpace(record[6])
	if row.OriginAccountID == "" || row.DestinationAccountID == "" {
		return row, fmt.Errorf("account ID cannot be empty")
	}

	row.Amount, err = parseAmount(record[2], "amount")
	if err != nil {
		return row, err
	}
	row.OriginBalanceOld, err = parseAmount(record[4], "oldbalanceOrg")
	if err != nil {
		return row, err
	}
	row.OriginBalanceNew, err = parseAmount(record[5], "newbalanceOrig")
	if err != nil {
		return row, err
	}
	row.DestinationBalanceOld, err = parseAmount(record[7], "oldbalanceDest")
	if err != nil {
		return row, err
	}
	row.DestinationBalanceNew, err = parseAmount(record[8], "newbalanceDest")
	if err != nil {
		return row, err
	}

	switch record[9] {
	case "0":
	case "1":
		row.IsFraud = true
	default:
		return row, fmt.Errorf("is Fraud must be 0 or 1, got %q", record[9])
	}

	return row, nil
}

func parseAmount(text, name string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, fmt.Errorf("%s is not a number: %q", name, text)
	}
	if value >= maxAmount || value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, fmt.Errorf("%s must be a number from 0 to below 1e15, got %q", name, text)
	}

	return value, nil
}
