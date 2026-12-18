package api

import (
	"log/slog"
	"net/http"
	"time"
)

// statusRecorder captures the response status and forwards
// the write operations to the original ResponseWriter
// It wraps the real writer so requestLogger can observe
// the status while the handler writes the response normally
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader records and forwards only the first status code
func (w *statusRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Write records the implicit 200 status before forwarding the response body
// Writing a body without an explicit status sends 200 OK
func (w *statusRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(body)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// http logger middleware, it logs request metadata and elapsed time after the handler finishes
// the path avoids logging query values
func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(recorder, r)

		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}

		slog.Info("HTTP request",
			"protocol", r.Proto,
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration", time.Since(start),
			"remote_addr", clientIP(r),
			"user_agent", r.UserAgent(),
		)
	})
}
