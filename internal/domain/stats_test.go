package domain

import (
	"testing"
	"time"
)

func TestSummarizeEmpty(t *testing.T) {
	if got := Summarize(nil); got != (Summary{}) {
		t.Errorf("Summarize(nil) = %+v, want zero Summary", got)
	}
}

func TestSummarizeCountsAndDurations(t *testing.T) {
	results := []RunResult{
		{ID: 1, Success: true, Duration: 30 * time.Millisecond},
		{ID: 2, Success: false, Duration: 10 * time.Millisecond},
		{ID: 3, Success: true, Duration: 20 * time.Millisecond},
	}
	got := Summarize(results)

	want := Summary{
		Runs:      3,
		Succeeded: 2,
		Failed:    1,
		Min:       10 * time.Millisecond,
		Max:       30 * time.Millisecond,
		Avg:       20 * time.Millisecond,
		P95:       30 * time.Millisecond,
	}
	if got != want {
		t.Errorf("Summarize = %+v, want %+v", got, want)
	}
}

func TestSummarizeP95NearestRank(t *testing.T) {
	// 20 runs of 1ms..20ms. The nearest-rank 95th percentile is the 19th value.
	var results []RunResult
	for i := 20; i >= 1; i-- {
		results = append(results, RunResult{Success: true, Duration: time.Duration(i) * time.Millisecond})
	}
	if got, want := Summarize(results).P95, 19*time.Millisecond; got != want {
		t.Errorf("P95 = %v, want %v", got, want)
	}
}

func TestSummarizeSingleRun(t *testing.T) {
	got := Summarize([]RunResult{{Success: false, Duration: 5 * time.Millisecond}})
	if got.Min != got.Max || got.Max != got.Avg || got.Avg != got.P95 || got.P95 != 5*time.Millisecond {
		t.Errorf("single run durations differ: %+v", got)
	}
	if got.Failed != 1 || got.Runs != 1 {
		t.Errorf("counts wrong: %+v", got)
	}
}
