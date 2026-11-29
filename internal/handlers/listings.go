package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/zrajesh/olx-backend/internal/httpx"
	"github.com/zrajesh/olx-backend/internal/middleware"
)

// dbTimeout bounds every database call made on behalf of a request.
const dbTimeout = 2 * time.Second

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
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	requestId := middleware.GetRequestID(ctx)
	rows, err := lh.db.QueryContext(ctx, `
		SELECT id, title, description, price, city, created_at
		FROM listings 
		ORDER BY created_at DESC 
		LIMIT 100
	`)
	if err != nil {
		lh.logger.Error("query failed", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	defer rows.Close()

	listings := []listingResponse{}
	for rows.Next() {
		var l listingResponse
		if err := rows.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.City, &l.CreatedAt); err != nil {
			lh.logger.Error("scan failed", "error", err, "request_id", requestId)
			httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
			return
		}
		listings = append(listings, l)
	}

	if err := rows.Err(); err != nil {
		lh.logger.Error("rows iteration failed", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}

	// Respond with the listings
	body, err := json.Marshal(listings)
	if err != nil {
		lh.logger.Error("failed to encode listings", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

func (lh ListingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Handler logic for deleting a listing
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	requestId := middleware.GetRequestID(ctx)

	rawID := r.PathValue("id")
	if rawID == "" {
		httpx.Error(w, http.StatusBadRequest, "missing listing ID", httpx.CodeMissingID)
		return
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "listing ID must be a valid UUID", httpx.CodeInvalidID)
		return
	}

	// Delete the listing from the database
	result, err := lh.db.ExecContext(ctx, "DELETE FROM listings WHERE id = $1", id.String())
	if err != nil {
		lh.logger.Error("delete failed", "error", err, "listing_id", id.String(), "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		lh.logger.Error("delete rows affected failed", "error", err, "listing_id", id.String(), "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	if deleted == 0 {
		httpx.Error(w, http.StatusNotFound, "listing not found", httpx.CodeNotFound)
		return
	}

	// Respond with a success message
	w.WriteHeader(http.StatusNoContent)
}

func (lh ListingHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Handler logic for creating a listing
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	requestId := middleware.GetRequestID(ctx)

	var req createListingRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		lh.logger.Warn("failed to decode request body", "error", err, "request_id", requestId)
		return
	}

	req.normalize()
	if details := req.validate(); len(details) > 0 {
		httpx.ValidationError(w, details)
		return
	}

	// Insert the new listing into the database
	var created listingResponse
	err := lh.db.QueryRowContext(ctx, `
		INSERT INTO listings (title, description, price, city)
		VALUES ($1, $2, $3, $4)
		RETURNING id, title, description, price, city, created_at
	`, req.Title, req.Description, req.Price, req.City).Scan(
		&created.ID, &created.Title, &created.Description, &created.Price, &created.City, &created.CreatedAt,
	)
	if err != nil {
		lh.logger.Error("insert failed", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}

	body, err := json.Marshal(created)
	if err != nil {
		lh.logger.Error("failed to encode response", "error", err, "request_id", requestId)
		httpx.Error(w, http.StatusInternalServerError, "internal error", httpx.CodeInternalError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	w.Write(body)
}
