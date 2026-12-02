package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"crfantasyleague/backend/database"

	"github.com/joho/godotenv"
)

func main() {
	var rules database.ScoringRules
	flag.Float64Var(&rules.WinPoints, "win", 10, "points per series win (demo default)")
	flag.Float64Var(&rules.LossPoints, "loss", 0, "points per series loss (demo default)")
	flag.Float64Var(&rules.DrawPoints, "draw", 3, "points per series draw (demo default)")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("Usage: go run ./cmd/score_world_finals [-win 10] [-loss 0] [-draw 3]")
	}

	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("Load .env: ", err)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := database.Connect(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	count, err := database.ScoreWorldFinals(ctx, db, rules)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Scored %d World Finals player results (win: %g, loss: %g, draw: %g).\n",
		count, rules.WinPoints, rules.LossPoints, rules.DrawPoints)
}
