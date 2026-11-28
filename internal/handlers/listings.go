package handlers

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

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
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	listings := []listing{}
	for rows.Next() {
		var l listing
		if err := rows.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.City, &l.CreatedAt); err != nil {
			lh.logger.Error("scan failed", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		listings = append(listings, l)
	}

	if err := rows.Err(); err != nil {
		lh.logger.Error("rows iteration failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Respond with the listings
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(listings); err != nil {
		lh.logger.Error("failed to encode listings", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func (lh ListingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Handler logic for deleting a listing
	// Extract the listing ID from the URL path
	ctx := r.Context()
	requestId := middleware.GetRequestID(ctx)
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing listing ID", http.StatusBadRequest)
		return
	}

	// Delete the listing from the database
	_, err := lh.db.ExecContext(ctx, "DELETE FROM listings WHERE id = $1", id)
	if err != nil {
		lh.logger.Error("delete failed", "error", err, "listing_id", id, "request_id", requestId)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Respond with a success message
	w.WriteHeader(http.StatusNoContent)
}

