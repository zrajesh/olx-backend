package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/zrajesh/olx-backend/internal/config"
	"github.com/zrajesh/olx-backend/internal/db"
)

func main() {
	cfg := config.MustLoad()
	if strings.EqualFold(cfg.Env, "production") {
		log.Fatal("refusing to seed when ENV=production")
	}

	conn, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var count int
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM listings").Scan(&count); err != nil {
		log.Fatalf("count listings: %v", err)
	}
	if count > 0 {
		log.Fatalf("listings already has %d rows, refusing to seed again", count)
	}

	sqlBytes, err := os.ReadFile("seeds/listings.sql")
	if err != nil {
		log.Fatalf("read seed file: %v", err)
	}

	if _, err := conn.ExecContext(ctx, string(sqlBytes)); err != nil {
		log.Fatalf("seed listings: %v", err)
	}
	log.Println("seeded listings")
}
