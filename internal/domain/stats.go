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
	s.P95 = percentileOf(durations, 95)
	return s
}

// Percentile returns the nearest-rank p-th percentile (0 < p <= 100) of the
// run durations in results. It returns 0 when results is empty.
func Percentile(results []RunResult, p float64) time.Duration {
	if len(results) == 0 {
		return 0
	}
	durations := make([]time.Duration, 0, len(results))
	for _, r := range results {
		durations = append(durations, r.Duration)
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	return percentileOf(durations, p)
}

// percentileOf expects durations sorted ascending and non-empty.
func percentileOf(durations []time.Duration, p float64) time.Duration {
	rank := int(math.Ceil(p/100*float64(len(durations)))) - 1
	return durations[max(0, min(rank, len(durations)-1))]
}
