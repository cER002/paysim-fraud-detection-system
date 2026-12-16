package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/paysim"
)

// listDatasetsHandler responds with all available datasets (built-in first, then uploads)
// wrapped in a JSON object under the "datasets" key.
func (api *apiServer) listDatasetsHandler(w http.ResponseWriter, r *http.Request) {
	datasets, err := database.ListDatasets(r.Context(), api.pool)
	if err != nil {
		slog.Error("list datasets", "err", err)
		writeError(w, http.StatusInternalServerError, "could not list datasets")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"datasets": datasets,
	})
}

// maxDatasetUploadBytes caps incoming CSV uploads at 50 MB (50 * 2^20 bytes).
const maxDatasetUploadBytes int64 = 50 << 20

// uploadDatasetHandler accepts a multipart/form-data request containing a "file" CSV field,
// validates its headers and rows before opening a database transaction, and imports it into PostgreSQL.
func (api *apiServer) uploadDatasetHandler(w http.ResponseWriter, r *http.Request) {
	// Enforce a hard upper bound on the request body size before reading from the network.
	r.Body = http.MaxBytesReader(w, r.Body, maxDatasetUploadBytes)

	// Buffer up to 8 MB of the upload in RAM and spill anything larger to a temporary file on disk.
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "CSV upload exceeds 50MB limit")
			return
		}

		writeError(w, http.StatusBadRequest, "expected multipart form with a CSV file")
		return
	}

	// Clean up any temporary files written to disk if the upload exceeded the 8 MB RAM threshold.
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "choose a CSV file")
		return
	}
	defer file.Close()

	// Strip any client-supplied directory paths so only the base filename is stored.
	filename := filepath.Base(header.Filename)
	if filename == "." || filename == "" {
		writeError(w, http.StatusBadRequest, "CSV filename is required")
		return
	}

	// Pass 1: Dry-run validation over the entire CSV so malformed files return 400 Bad Request
	// without opening a database transaction or writing uncommitted rows.
	if err := paysim.ParseCSV(file, func(rows []paysim.Row) error { return nil }); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "CSV upload exceeds the 50 MB limit")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Rewind the file reader back to byte 0 after Pass 1 reached EOF.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		slog.Error("rewind validated dataset csv", "err", err)
		writeError(w, http.StatusInternalServerError, "could not process CSV")
		return
	}

	// Pass 2: Stream the validated CSV into PostgreSQL inside a single atomic transaction.
	dataset, err := database.ImportPaySimDataset(r.Context(), api.pool, filename, file)
	if err != nil {
		slog.Error("import dataset", "filename", filename, "err", err)
		writeError(w, http.StatusInternalServerError, "could not import dataset")
		return
	}

	writeJSON(w, http.StatusCreated, dataset)
}
