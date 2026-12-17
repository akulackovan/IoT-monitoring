package analytics

import (
	"math"
)

func calculateZScoreFromSums(
	sum, sumSq float64,
	n int,
	value float64,
) (float64, bool) {
	if n < windowSize {
		return 0, false
	}
	mean := sum / float64(n)
	variance := math.Max(0, sumSq/float64(n)-mean*mean)
	stddev := math.Sqrt(variance)
	if stddev < 0.5 {
		return 0, false
	}
	score := (value - mean) / stddev
	return score, math.Abs(score) > anomalyThreshold
}
