package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/zrajesh/olx-backend/internal/config"
	"github.com/zrajesh/olx-backend/internal/db"
	"github.com/zrajesh/olx-backend/internal/handlers"
)

func main() {
	cfg := config.MustLoad()
	db, dbErr := db.Connect(cfg.DatabaseURL)
	if dbErr != nil {
		log.Fatalf("Database connection failed: %v", dbErr)
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
		Level:  slog.LevelInfo,
	})
	logger := slog.New(handler)
	slog.SetDefault(logger)
	lh := handlers.NewListingHandler(db, logger)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /listings", lh.Listings)
	mux.HandleFunc("DELETE /listings/{id}", lh.Delete)


	srv := http.Server{
		Addr:   ":" + cfg.Port,
		Handler: mux,
		ReadTimeout: time.Second * 10,
		WriteTimeout: time.Second * 30,
		IdleTimeout: time.Second * 60,
	}

	err := srv.ListenAndServe()
	if err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}