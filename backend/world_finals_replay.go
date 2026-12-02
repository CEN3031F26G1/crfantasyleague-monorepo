package main

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func registerWorldFinalsReplay(api *gin.RouterGroup, db *pgxpool.Pool) {
	api.GET("/leagues/:id/world-finals-replay", func(c *gin.Context) {
		leagueID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || leagueID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a valid league ID."})
			return
		}
		if db == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Replay standings are unavailable."})
			return
		}
		userID := c.GetString("userID")
		rows, err := database.GetWorldFinalsReplayStandings(c.Request.Context(), db, leagueID, userID)
		if errors.Is(err, database.ErrRosterNotMember) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Join this league to see its standings."})
			return
		}
		if err != nil {
			log.Printf("Load World Finals replay standings: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load replay standings."})
			return
		}
		type standing struct {
			TeamID     string  `json:"teamId"`
			TeamName   string  `json:"teamName"`
			Position   int64   `json:"position"`
			Points     float64 `json:"points"`
			IsYourTeam bool    `json:"isYourTeam"`
		}
		response := make([]standing, 0, len(rows))
		for _, row := range rows {
			response = append(response, standing{
				TeamID: strconv.FormatInt(row.TeamID, 10), TeamName: row.TeamName,
				Position: row.Rank, Points: row.TotalPoints, IsYourTeam: row.OwnerID == userID,
			})
		}
		c.JSON(http.StatusOK, response)
	})
}
