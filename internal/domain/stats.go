package domain

import (
	"math"
	"sort"
	"time"
)

// Summary aggregates the outcome of a batch of runs.
type Summary struct {
	Runs      int           `json:"runs"`
	Succeeded int           `json:"succeeded"`
	Failed    int           `json:"failed"`
	Min       time.Duration `json:"-"`
	Max       time.Duration `json:"-"`
	Avg       time.Duration `json:"-"`
	P95       time.Duration `json:"-"`
}

// Summarize computes counts and duration statistics for results. Durations
// use the nearest-rank method for the 95th percentile. An empty slice gives
// the zero Summary.
func Summarize(results []RunResult) Summary {
	var s Summary
	if len(results) == 0 {
		return s
	}

	durations := make([]time.Duration, 0, len(results))
	var total time.Duration
	for _, r := range results {
		s.Runs++
		if r.Success {
			s.Succeeded++
		} else {
			s.Failed++
		}
		durations = append(durations, r.Duration)
		total += r.Duration
	}

	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	s.Min = durations[0]
	s.Max = durations[len(durations)-1]
	s.Avg = total / time.Duration(len(durations))
	rank := int(math.Ceil(0.95*float64(len(durations)))) - 1
	s.P95 = durations[max(0, rank)]
	return s
}
