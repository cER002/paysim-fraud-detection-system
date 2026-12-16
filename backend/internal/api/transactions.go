package api

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
)

func (api *apiServer) getTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if datasetID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "dataset ID must be positive integer",
		})
		return
	}

	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "dataset ID must be a positive integer",
		})
		return
	}
	query := r.URL.Query()
	limit := 20

	if value := query.Get("limit"); value != "" {
		parsedLimit, err := strconv.Atoi(value)
		if err != nil || parsedLimit <= 0 || parsedLimit > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "limit must be an integer between 1 and 100",
			})
			return
		}
		limit = parsedLimit
	}

	skip := 0
	if value := query.Get("skip"); value != "" {
		parsedSkip, err := strconv.Atoi(value)
		if err != nil || parsedSkip < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "skip must be an non-negative integer",
			})
			return
		}
		skip = parsedSkip
	}

	validTypes := map[string]struct{}{
		"CASH_IN":  {},
		"CASH_OUT": {},
		"DEBIT":    {},
		"PAYMENT":  {},
		"TRANSFER": {},
	}

	typeName := ""
	if value := query.Get("type_name"); value != "" {
		if _, ok := validTypes[value]; !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid transaction type filter",
			})
			return
		}
		typeName = value
	}

	var fraud *bool
	if value := query.Get("is_fraud"); value != "" {
		parsedBool, err := strconv.ParseBool(value)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid transaction fraud filter",
			})
			return
		}
		fraud = &parsedBool
	}

	filter := database.TransactionFilter{
		TypeName: typeName,
		Fraud:    fraud,
	}

	transactions, totalTransactions, err := database.ListTransactions(
		r.Context(),
		api.pool,
		datasetID,
		filter,
		skip,
		limit,
	)
	if err != nil {
		slog.Error("list dataset transactions", "dataset_id", datasetID, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not list dataset transactions",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions":       transactions,
		"total_transactions": totalTransactions,
		"limit":              limit,
		"skip":               skip,
	})
}
