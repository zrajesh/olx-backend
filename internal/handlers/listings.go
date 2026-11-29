package handlers

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/zrajesh/olx-backend/internal/httpx"
	"github.com/zrajesh/olx-backend/internal/middleware"
)

type listing struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	City        string    `json:"city"`
	CreatedAt   time.Time `json:"created_at"`
}

type ListingHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewListingHandler(db *sql.DB, logger *slog.Logger) *ListingHandler {
	return &ListingHandler{
		db:     db,
		logger: logger,
	}
}

func (lh ListingHandler) Listings(w http.ResponseWriter, r *http.Request) {
	// Handler logic for listings
	ctx := r.Context()
	rows, err := lh.db.QueryContext(ctx, `
		SELECT id, title, description, price, city, created_at
		FROM listings 
		ORDER BY created_at DESC 
		LIMIT 100
	`)
	if err != nil {
		lh.logger.Error("query failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	defer rows.Close()

	listings := []listing{}
	for rows.Next() {
		var l listing
		if err := rows.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.City, &l.CreatedAt); err != nil {
			lh.logger.Error("scan failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
			return
		}
		listings = append(listings, l)
	}

	if err := rows.Err(); err != nil {
		lh.logger.Error("rows iteration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}

	// Respond with the listings
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(listings); err != nil {
		lh.logger.Error("failed to encode listings", "error", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
	}
}

func (lh ListingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Handler logic for deleting a listing
	// Extract the listing ID from the URL path
	ctx := r.Context()
	requestId := middleware.GetRequestID(ctx)
	id := r.PathValue("id")
	if id == "" {
		httpx.Error(w, http.StatusBadRequest, "missing listing ID", httpx.CodeMissingID)
		return
	}

	// Delete the listing from the database
	_, err := lh.db.ExecContext(ctx, "DELETE FROM listings WHERE id = $1", id)
	if err != nil {
		lh.logger.Error("delete failed", "error", err, "listing_id", id, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}

	// Respond with a success message
	w.WriteHeader(http.StatusNoContent)
}

func (lh ListingHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Handler logic for creating a listing
	ctx := r.Context()
	requestId := middleware.GetRequestID(ctx)

	var req listing
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		lh.logger.Error("failed to decode request body", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusBadRequest, "invalid body", httpx.CodeMalformedJSON)
		return
	}

	// Insert the new listing into the database
	var id string
	row := lh.db.QueryRowContext(ctx, `
		INSERT INTO listings (title, description, price, city)
		VALUES ($1, $2, $3, $4) RETURNING id
	`, req.Title, req.Description, req.Price, req.City)

	if err := row.Scan(&id); err != nil {
		lh.logger.Error("insert failed", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]string{"id": id}); err != nil {
		lh.logger.Error("failed to encode response", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
	}
}
