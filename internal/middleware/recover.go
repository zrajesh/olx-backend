package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/zrajesh/olx-backend/internal/httpx"
)

// Recover turns a panic in a handler into a 500 response instead of a dropped connection.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				logger.Error("panic recovered",
					"panic", rec,
					"stack", string(debug.Stack()),
					"request_id", GetRequestID(r.Context()),
				)
				httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
			}()
			next.ServeHTTP(w, r)
		})
	}
}
