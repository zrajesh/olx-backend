package server

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/zrajesh/olx-backend/internal/handlers"
	"github.com/zrajesh/olx-backend/internal/httpx"
	"github.com/zrajesh/olx-backend/internal/middleware"
)

// New builds the full HTTP handler: routes wrapped in the middleware chain.
func New(conn *sql.DB, logger *slog.Logger) http.Handler {
	lh := handlers.NewListingHandler(conn, logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /listings", lh.Listings)
	mux.HandleFunc("POST /listings", lh.Create)
	mux.HandleFunc("DELETE /listings/{id}", lh.Delete)
	mux.HandleFunc("/listings", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/listings/{id}", methodNotAllowed("DELETE"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "route not found", httpx.CodeNotFound)
	})

	// Outermost first: request ID, then logging, then panic recovery.
	var h http.Handler = mux
	h = middleware.SecureHeaders(h)
	h = middleware.Recover(logger)(h)
	h = middleware.Logging(logger)(h)
	h = middleware.RequestID(h)
	return h
}

// methodNotAllowed answers any method that is not routed explicitly for a known path.
func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		httpx.Error(w, http.StatusMethodNotAllowed, "method not allowed", httpx.CodeMethodNotAllowed)
	}
}
