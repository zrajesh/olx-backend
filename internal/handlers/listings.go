package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type listing struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	City        string    `json:"city"`
	CreatedAt   time.Time `json:"created_at"`
}

func Listings(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Handler logic for listings
		rows, err := db.Query(`
			SELECT id, title, description, price, city, created_at
			FROM listings 
			ORDER BY created_at DESC 
			LIMIT 100
		`)
		if err != nil {
			log.Printf("query failed: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		listings := []listing{}
		for rows.Next() {
			var l listing
			if err := rows.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.City, &l.CreatedAt); err != nil {
				log.Printf("scan failed: %v", err)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			listings = append(listings, l)
		}

		if err := rows.Err(); err != nil {
			log.Printf("rows iteration failed: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// Respond with the listings
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(listings); err != nil {
			log.Printf("failed to encode listings: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}
}
