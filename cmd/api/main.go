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
	"github.com/zrajesh/olx-backend/internal/middleware"
)

func main() {
	cfg := config.MustLoad()
	db, dbErr := db.Connect(cfg.DatabaseURL)
	if dbErr != nil {
		log.Fatalf("Database connection failed: %v", dbErr)
	}

	logHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
		Level:  slog.LevelInfo,
	})
	logger := slog.New(logHandler)
	slog.SetDefault(logger)
	lh := handlers.NewListingHandler(db, logger)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /listings", lh.Listings)
	mux.HandleFunc("DELETE /listings/{id}", lh.Delete)
	mux.HandleFunc("POST /listings", lh.Create)


	handler := middleware.RequestID(mux)
	srv := http.Server{
		Addr:   ":" + cfg.Port,
		Handler: handler,
		ReadTimeout: time.Second * 10,
		WriteTimeout: time.Second * 30,
		IdleTimeout: time.Second * 60,
	}

	err := srv.ListenAndServe()
	if err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}