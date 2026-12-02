package main

import (
	"errors"
	"log"
	"net/http"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func registerPlayerStats(r *gin.Engine, db *pgxpool.Pool) {
	r.GET("/api/players/:id/stats", func(c *gin.Context) {
		if db == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Player stats are unavailable."})
			return
		}
		stats, err := database.GetWorldFinalsPlayerStats(c.Request.Context(), db, c.Param("id"))
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Player not found."})
			return
		}
		if err != nil {
			log.Printf("Load World Finals player stats: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load player stats."})
			return
		}
		c.JSON(http.StatusOK, stats)
	})
}
