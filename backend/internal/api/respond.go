package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
)

// writeJSON sends a JSON response with the given HTTP status code
func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write JSON response", "err", err)
	}

}

// writeError sends a JSON error body with the given HTTP status code
func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]string{"error": message})
}

// parseID validates ID route parameters
func parseID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("ID must be a positive integer")
	}

	return id, nil
}

// parsePage validates the limit and the skip parameters, returns 20 and 0 if they aren't set
func parsePage(query url.Values) (limit, skip int, err error) {
	limit = 20

	if limitQuery := query.Get("limit"); limitQuery != "" {
		parsedLimit, err := strconv.Atoi(limitQuery)
		if err != nil || parsedLimit <= 0 || parsedLimit > 100 {
			return 0, 0, fmt.Errorf("limit must be an integer between 1 and 100")
		}
		limit = parsedLimit
	}

	if skipQuery := query.Get("skip"); skipQuery != "" {
		parsedSkip, err := strconv.Atoi(skipQuery)
		if err != nil || parsedSkip < 0 {
			return 0, 0, fmt.Errorf("skip must be a non-negative integer")
		}
		skip = parsedSkip
	}

	return limit, skip, nil
}
