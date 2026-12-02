package database

import (
	"errors"
	"math"
)

type ScoringRules struct {
	WinPoints  float64
	LossPoints float64
	DrawPoints float64
}

func CalculateFantasyPoints(stats PlayerMatchStats, rules ScoringRules) (float64, error) {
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

	if math.IsNaN(points) || math.IsInf(points, 0) {
		return 0, errors.New("invalid fantasy points")
	}
	return math.Round(points*100) / 100, nil
}
