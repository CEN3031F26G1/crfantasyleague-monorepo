package database

import (
	"errors"
	"math"
)

type ScoringRules struct {
	WinPoints            float64
	LossPoints           float64
	DrawPoints           float64
	TowerDestroyedPoints float64
	TowerLostPoints      float64
}

func CalculateFantasyPoints(stats PlayerMatchStats, rules ScoringRules) (float64, error) {

	if stats.TowersDestroyed < 0 {
		return 0, errors.New("invalid towers destroyed")
	}

	if stats.TowersLost < 0 {
		return 0, errors.New("invalid towers lost")
	}

	var points float64

	switch stats.Result {
	case "win":
		points = rules.WinPoints

	case "loss":
		points = rules.LossPoints

	case "draw":
		points = rules.DrawPoints

	default:
		return 0, errors.New("invalid match result")
	}

	points += float64(stats.TowersDestroyed) * rules.TowerDestroyedPoints

	points += float64(stats.TowersLost) * rules.TowerLostPoints

	if math.IsNaN(points) || math.IsInf(points, 0) {
		return 0, errors.New("invalid fantasy points")
	}

	points = math.Round(points*100) / 100

	return points, nil
}