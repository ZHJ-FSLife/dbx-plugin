package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync/atomic"
	"testing"
	"time"
)

// ---- histogram (engine-design §4: percentile error ≤5%) ----

func exactPercentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p/100*float64(len(sorted)) + 0.5)
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	if rank < 0 {
		rank = 0
	}
	return sorted[rank]
}

func assertWithinPercent(t *testing.T, name string, got, want, tolerancePct float64) {
	t.Helper()
	if want == 0 {
		return
	}
	diff := math.Abs(got-want) / want * 100
	if diff > tolerancePct {
		t.Errorf("%s = %.2fms, want %.2fms (error %.2f%% > %.0f%%)", name, got, want, diff, tolerancePct)
	}
}

func TestHistogramPercentileAccuracyUniform(t *testing.T) {
	h := newHistogram()
	sorted := make([]float64, 0, 100000)
	for i := 1; i <= 100000; i++ {
		v := float64(i%9999 + 1) // 1..9999ms uniform-ish
		h.record(v)
		sorted = append(sorted, v)
	}
	sort.Float64s(sorted)
	assertWithinPercent(t, "p50", h.percentile(50), exactPercentile(sorted, 50), 5)
	assertWithinPercent(t, "p95", h.percentile(95), exactPercentile(sorted, 95), 5)
	assertWithinPercent(t, "p99", h.percentile(99), exactPercentile(sorted, 99), 5)
	if h.min() != 1 || h.max() != 9999 {
		t.Errorf("min/max = %v/%v, want 1/9999", h.min(), h.max())
	}
}

func TestHistogramPercentileAccuracySkewed(t *testing.T) {
	h := newHistogram()
	sorted := make([]float64, 0, 50000)
	for i := 1; i <= 50000; i++ {
		// long-tail: most samples fast, occasional seconds
		v := math.Pow(float64(i)/50000, 6) * 3000
		h.record(v)
		sorted = append(sorted, v)
	}
	sort.Float64s(sorted)
	assertWithinPercent(t, "skewed p50", h.percentile(50), exactPercentile(sorted, 50), 5)
	assertWithinPercent(t, "skewed p95", h.percentile(95), exactPercentile(sorted, 95), 5)
	assertWithinPercent(t, "skewed p99", h.percentile(99), exactPercentile(sorted, 99), 5)
}

func TestHistogramEmpty(t *testing.T) {
	h := newHistogram()
	if h.percentile(95) != 0 || h.min() != 0 || h.avg() != 0 {
		t.Error("empty histogram must report zeros")
	}
}

// ---- profiles (engine-design §3) ----

func TestProfileFixed(t *testing.T) {
	phases, err := buildPhases("fixed", profileParams{}, 100, 60)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range []float64{0, 10, 30, 59.9} {
		if got := targetVU(phases, sec); got != 100 {
			t.Errorf("fixed targetVU(%v) = %d, want 100", sec, got)
		}
	}
}

func TestProfileRampUpMonotonic(t *testing.T) {
	phases, err := buildPhases("ramp-up", profileParams{BaseVU: 10}, 100, 60)
	if err != nil {
		t.Fatal(err)
	}
	prev := -1
	for sec := 0.0; sec <= 60; sec += 0.5 {
		got := targetVU(phases, sec)
		if got < prev {
			t.Fatalf("ramp-up not monotonic at t=%v: %d < %d", sec, got, prev)
		}
		prev = got
	}
	if first := targetVU(phases, 0); first != 10 {
		t.Errorf("ramp-up start = %d, want base 10", first)
	}
	if last := targetVU(phases, 59.9); last != 100 {
		t.Errorf("ramp-up end = %d, want peak 100", last)
	}
}

func TestProfileSpikeReturnsToBase(t *testing.T) {
	phases, err := buildPhases("spike", profileParams{BaseVU: 5, Segments: []int{5, 5, 5}}, 200, 60)
	if err != nil {
		t.Fatal(err)
	}
	mid := targetVU(phases, 7) // inside hold phase
	if mid != 200 {
		t.Errorf("spike hold = %d, want peak 200", mid)
	}
	end := targetVU(phases, 40) // after phases: back at base
	if end != 5 {
		t.Errorf("spike after phases = %d, want base 5", end)
	}
}

func TestProfilePeakTrapezoid(t *testing.T) {
	phases, err := buildPhases("peak", profileParams{BaseVU: 10}, 50, 60)
	if err != nil {
		t.Fatal(err)
	}
	if mid := targetVU(phases, 30); mid != 50 {
		t.Errorf("peak mid = %d, want 50", mid)
	}
	// default peak spreads phases across the whole duration, so the last
	// sample lands at/near base
	if end := targetVU(phases, 59.9); end > 20 {
		t.Errorf("peak end = %d, want near base", end)
	}
}

func TestProfileValidation(t *testing.T) {
	cases := []struct {
		name    string
		profile string
		pp      profileParams
		peak    int
		dur     int
	}{
		{"unknown profile", "turbo", profileParams{}, 10, 10},
		{"base above peak", "ramp-up", profileParams{BaseVU: 50}, 10, 10},
		{"negative base", "spike", profileParams{BaseVU: -1}, 10, 10},
		{"segments exceed duration", "spike", profileParams{Segments: []int{8, 8, 8}}, 10, 10},
		{"zero segment", "spike", profileParams{Segments: []int{0, 1, 1}}, 10, 10},
		{"too many segments", "ramp-up", profileParams{Segments: []int{1, 2, 3}}, 10, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildPhases(tc.profile, tc.pp, tc.peak, tc.dur); err == nil {
				t.Error("want error, got nil")
			}
		})
	}
}

// ---- start validation ----

func validParams() startParams {
	return startParams{
		Requests:    []loadRequest{{Method: "GET", URL: "http://127.0.0.1/"}},
		VU:          4,
		DurationSec: 2,
		Profile:     "fixed",
	}
}

func TestValidateStart(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*startParams)
	}{
		{"no requests", func(p *startParams) { p.Requests = nil }},
		{"empty url", func(p *startParams) { p.Requests[0].URL = "" }},
		{"empty method", func(p *startParams) { p.Requests[0].Method = "" }},
		{"vu zero", func(p *startParams) { p.VU = 0 }},
		{"vu over cap", func(p *startParams) { p.VU = maxVU + 1 }},
		{"duration zero", func(p *startParams) { p.DurationSec = 0 }},
		{"bad profile", func(p *startParams) { p.Profile = "nope" }},
		{"too many requests", func(p *startParams) {
			for i := 0; i < maxScenarioReqs; i++ {
				p.Requests = append(p.Requests, p.Requests[0])
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := validParams()
			tc.mutate(&params)
			if err := validateStart(params); err == nil {
				t.Error("want error, got nil")
			}
		})
	}
	if err := validateStart(validParams()); err != nil {
		t.Errorf("valid params rejected: %v", err)
	}
}

// ---- runner end-to-end ----

func waitSummary(t *testing.T, r *runner, timeout time.Duration) finishSummary {
	t.Helper()
	select {
	case summary := <-r.summaryCh:
		return summary
	case <-time.After(timeout):
		t.Fatal("summary not delivered in time")
		return finishSummary{}
	}
}

func TestRunnerEndToEndSuccess(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(2 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	params := validParams()
	params.Requests[0].URL = server.URL
	params.Profile = "ramp-up"
	params.ProfileParams = profileParams{Segments: []int{1}}
	r, err := newRunner(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.run()
	summary := waitSummary(t, r, 15*time.Second)

	if summary.Sent == 0 {
		t.Fatal("no requests completed")
	}
	if summary.Errors != 0 {
		t.Errorf("errors = %d, want 0 (breakdown %v)", summary.Errors, summary.ErrBreakdown)
	}
	if summary.StatusCounts["200"] == 0 {
		t.Errorf("statusCounts = %v, want 200 entries", summary.StatusCounts)
	}
	if summary.AvgRPS <= 0 {
		t.Errorf("avgRps = %v, want > 0", summary.AvgRPS)
	}
	if !summary.Thresholds.Pass {
		t.Error("no thresholds set, verdict must pass")
	}
	r.mu.Lock()
	histTotal := r.hist.total
	r.mu.Unlock()
	if histTotal != summary.Sent {
		t.Errorf("histogram total %d != sent %d", histTotal, summary.Sent)
	}
	if hits.Load() < int64(summary.Sent) {
		t.Errorf("server hits %d < sent %d", hits.Load(), summary.Sent)
	}
}

func TestRunnerClassifies5xxAndFailsThresholds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	p95 := 1.0
	errRate := 1.0
	params := validParams()
	params.Requests[0].URL = server.URL
	params.Thresholds = thresholdParams{P95Ms: &p95, ErrorRatePct: &errRate}
	r, err := newRunner(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.run()
	summary := waitSummary(t, r, 15*time.Second)

	if summary.Errors == 0 {
		t.Fatal("5xx responses must count as errors")
	}
	if summary.ErrBreakdown["5xx"] == 0 {
		t.Errorf("errBreakdown = %v, want 5xx entries", summary.ErrBreakdown)
	}
	if summary.StatusCounts["500"] == 0 {
		t.Errorf("statusCounts = %v, want 500 entries", summary.StatusCounts)
	}
	if summary.Thresholds.Pass {
		t.Error("100% error rate must fail the errorRate threshold")
	}
	if summary.Thresholds.ErrorRatePass == nil || *summary.Thresholds.ErrorRatePass {
		t.Error("errorRatePass must be false")
	}
}

func TestRunnerClassifiesConnectFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	deadURL := server.URL
	server.Close() // nothing listens on deadURL anymore

	params := validParams()
	params.Requests[0].URL = deadURL
	r, err := newRunner(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.run()
	summary := waitSummary(t, r, 15*time.Second)

	if summary.ErrBreakdown["connect"] == 0 {
		t.Errorf("errBreakdown = %v, want connect entries", summary.ErrBreakdown)
	}
	if summary.Sent != 0 {
		t.Errorf("sent = %d, want 0 (all requests failed at connect)", summary.Sent)
	}
}

// TestCapacitySmoke measures single-machine throughput against a local server
// so engine-design §8's capacity figure stays honest (M006: no RPS numbers in
// docs without a measurement). It is a measurement, not a benchmark gate:
// only "traffic flowed" is asserted.
func TestCapacitySmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping capacity smoke in -short mode")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, 1024))
	}))
	defer server.Close()
	params := startParams{
		Requests:    []loadRequest{{Method: "GET", URL: server.URL}},
		VU:          200,
		DurationSec: 3,
		Profile:     "fixed",
	}
	r, err := newRunner(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.run()
	summary := waitSummary(t, r, 30*time.Second)
	t.Logf("capacity smoke (vu=200, 3s, 1KiB): sent=%d avgRPS=%.0f p50=%.1fms p95=%.1fms errors=%d %v",
		summary.Sent, summary.AvgRPS, summary.P50, summary.P95, summary.Errors, summary.ErrBreakdown)
	if summary.Sent == 0 {
		t.Fatal("no requests completed")
	}
}

func TestRunnerStopEarly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	params := validParams()
	params.Requests[0].URL = server.URL
	params.DurationSec = 30 // would take 30s if stop is broken
	r, err := newRunner(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	go r.run()
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	r.cancel()
	summary := waitSummary(t, r, 5*time.Second)
	took := time.Since(start)
	if took > 3*time.Second {
		t.Errorf("stop took %v, want quick teardown", took)
	}
	if summary.ElapsedSec > 5 {
		t.Errorf("elapsedSec = %d, want < 5 (stopped early)", summary.ElapsedSec)
	}
}
