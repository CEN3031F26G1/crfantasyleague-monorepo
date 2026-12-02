package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"crfantasyleague/backend/data"
	"crfantasyleague/backend/database"

	"github.com/joho/godotenv"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("Usage: go run ./cmd/import_players data/players.json")
	}
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("Load .env: ", err)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal("Read player catalog: ", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := database.Connect(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	count, err := data.ImportPlayers(ctx, db, raw)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Successfully imported %d players!\n", count)
}
