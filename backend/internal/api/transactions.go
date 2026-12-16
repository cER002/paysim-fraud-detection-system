package api

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
)

func (api *apiServer) getTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "dataset ID must be a positive integer")
		return
	}

	query := r.URL.Query()
	limit, skip, err := parsePage(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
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
			writeError(w, http.StatusBadRequest, "invalid transaction type filter")
			return
		}
		typeName = value
	}

	var fraud *bool
	if value := query.Get("is_fraud"); value != "" {
		parsedBool, err := strconv.ParseBool(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid transaction fraud filter")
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
		writeError(w, http.StatusInternalServerError, "could not list dataset transactions")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions":       transactions,
		"total_transactions": totalTransactions,
		"limit":              limit,
		"skip":               skip,
	})
}
