package main

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
)

func registerLeagueRosterRoutes(api *gin.RouterGroup, store database.LeagueRosterStore, frontend string) {
	const path = "/leagues/:id/roster"
	leagueID := func(c *gin.Context) (int64, bool) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a valid league ID"})
			return 0, false
		}
		if store == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Roster storage is unavailable"})
			return 0, false
		}
		return id, true
	}

	api.GET(path, func(c *gin.Context) {
		id, ok := leagueID(c)
		if !ok {
			return
		}
		players, err := store.Get(c.Request.Context(), id, c.GetString("userID"))
		if err != nil {
			respondRosterError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"playerIds": players})
	})

	api.PUT(path, func(c *gin.Context) {
		if !trustedBrowserRequest(c, frontend) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		id, ok := leagueID(c)
		if !ok {
			return
		}
		var input struct {
			PlayerIDs []string `json:"playerIds"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide playerIds as an array of player IDs"})
			return
		}
		if err := store.Save(c.Request.Context(), id, c.GetString("userID"), input.PlayerIDs); err != nil {
			respondRosterError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func respondRosterError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, database.ErrRosterNotMember):
		c.JSON(http.StatusNotFound, gin.H{"error": "Join this league before accessing its roster."})
	case errors.Is(err, database.ErrInvalidRoster):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose one to four different players."})
	case errors.Is(err, database.ErrUnknownPlayer):
		c.JSON(http.StatusBadRequest, gin.H{"error": "One or more players aren’t available to save."})
	default:
		log.Printf("Roster request failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not access your roster."})
	}
}
