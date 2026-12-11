package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Load-test engine: VU workers + piecewise load profiles + aggregated metrics.
// Design contract: .pi/skills/api-load-test/references/engine-design.md
// (§2 RPC/events, §3 profiles, §4 metrics, §5 HTTP tuning).
//
// Hard rules encoded here:
//   - metrics are aggregated in-process and pushed at 1Hz only (never per request);
//   - requests run against the user-supplied target only — no defaults, no retries;
//   - stopping (duration end or apiload/stop) cancels in-flight requests via ctx
//     and those aborted requests are not counted as traffic.
const (
	maxVU           = 10000
	maxDurationSec  = 3600
	maxScenarioReqs = 20
	controlInterval = 200 * time.Millisecond
	tickInterval    = time.Second
	requestTimeout  = 30 * time.Second
	maxBodySample   = 512
	maxDrainBytes   = 1 << 20 // read up to 1 MiB of the body for timing realism
	topSlowCap      = 10
	topFailCap      = 10
)

type loadRequest struct {
	Method   string            `json:"method"`
	URL      string            `json:"url"`
	Headers  map[string]string `json:"headers,omitempty"`
	Body     string            `json:"body,omitempty"`
	Insecure bool              `json:"insecure,omitempty"`
}

type profileParams struct {
	// BaseVU is the floor for ramp-up/spike/peak profiles (0 = start at zero).
	BaseVU int `json:"baseVU,omitempty"`
	// Segments are phase lengths in seconds; semantics per profile (engine-design §3).
	Segments []int `json:"segments,omitempty"`
}

type thresholdParams struct {
	P95Ms        *float64 `json:"p95Ms,omitempty"`
	ErrorRatePct *float64 `json:"errorRatePct,omitempty"`
}

type startParams struct {
	Requests      []loadRequest   `json:"requests"`
	VU            int             `json:"vu"` // peak virtual users
	DurationSec   int             `json:"durationSec"`
	Profile       string          `json:"profile"`
	ProfileParams profileParams   `json:"profileParams"`
	Thresholds    thresholdParams `json:"thresholds"`
}

type sample struct {
	OffsetMs    int64   `json:"offsetMs"`
	Method      string  `json:"method"`
	URL         string  `json:"url"`
	Status      int     `json:"status,omitempty"`
	DurMs       float64 `json:"durMs"`
	Err         string  `json:"err,omitempty"`
	BodyExcerpt string  `json:"bodyExcerpt,omitempty"`
}

type tickPayload struct {
	RunID        string            `json:"runId"`
	ElapsedSec   int64             `json:"elapsedSec"`
	VU           int64             `json:"vu"`
	Sent         uint64            `json:"sent"`
	Errors       uint64            `json:"errors"`
	RPS          float64           `json:"rps"`
	AvgMs        float64           `json:"avgMs"`
	P50          float64           `json:"p50"`
	P95          float64           `json:"p95"`
	P99          float64           `json:"p99"`
	ErrBreakdown map[string]uint64 `json:"errBreakdown"`
}

type thresholdVerdict struct {
	P95MsGiven        float64 `json:"p95MsGiven,omitempty"`
	P95Pass           *bool   `json:"p95Pass,omitempty"`
	ErrorRatePctGiven float64 `json:"errorRatePctGiven,omitempty"`
	ErrorRatePass     *bool   `json:"errorRatePass,omitempty"`
	Pass              bool    `json:"pass"`
}

type finishSummary struct {
	RunID        string            `json:"runId"`
	Profile      string            `json:"profile"`
	PeakVU       int               `json:"peakVU"`
	DurationSec  int               `json:"durationSec"`
	ElapsedSec   int64             `json:"elapsedSec"`
	Sent         uint64            `json:"sent"`
	Errors       uint64            `json:"errors"`
	AvgRPS       float64           `json:"avgRps"`
	MinMs        float64           `json:"minMs"`
	AvgMs        float64           `json:"avgMs"`
	P50          float64           `json:"p50"`
	P90          float64           `json:"p90"`
	P95          float64           `json:"p95"`
	P99          float64           `json:"p99"`
	MaxMs        float64           `json:"maxMs"`
	ErrBreakdown map[string]uint64 `json:"errBreakdown"`
	StatusCounts map[string]int    `json:"statusCounts"`
	Histogram    []histBucket      `json:"histogram"`
	TopSlow      []sample          `json:"topSlow"`
	TopFail      []sample          `json:"topFail"`
	Thresholds   thresholdVerdict  `json:"thresholds"`
}

type workerHandle struct {
	retire atomic.Bool
}

type runner struct {
	params startParams
	phases []phase
	runID  string
	// emit adapts the SDK emitter; nil in unit tests.
	emit func(method string, params any)

	clientSecure   *http.Client
	clientInsecure *http.Client

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu         sync.Mutex // guards hist, tops, statusCounts, workers, prevSent
	hist       *histogram
	topSlow    []sample
	topFail    []sample
	status     map[int]int
	workers    []*workerHandle
	reqSeq     atomic.Uint64
	runningVU  atomic.Int64
	sent       atomic.Uint64
	errs       atomic.Uint64
	errTimeout atomic.Uint64
	errConnect atomic.Uint64
	err4xx     atomic.Uint64
	err5xx     atomic.Uint64
	errOther   atomic.Uint64
	prevSent   uint64

	startedAt  time.Time
	lastTickAt time.Time
	done       chan struct{}
	summaryCh  chan finishSummary
}

// ---- load profiles (engine-design §3) ----

type phase struct {
	sec    int
	fromVU int
	toVU   int
}

// buildPhases converts a profile + params into piecewise-linear VU phases
// covering the whole duration. Anything after the last phase stays at its
// end value (spike/peak return to base, ramp-up holds peak).
func buildPhases(profile string, pp profileParams, peak, durSec int) ([]phase, error) {
	base := pp.BaseVU
	if base < 0 || base > peak {
		return nil, errors.New("profileParams.baseVU must be between 0 and vu")
	}
	seg := pp.Segments
	segSum := func(values []int) int {
		total := 0
		for _, v := range values {
			if v < 1 {
				return -1
			}
			total += v
		}
		return total
	}
	switch profile {
	case "fixed":
		return []phase{{sec: durSec, fromVU: peak, toVU: peak}}, nil
	case "ramp-up":
		up := durSec
		if len(seg) > 0 {
			if len(seg) > 2 {
				return nil, errors.New("ramp-up accepts at most 2 segments [ramp, hold]")
			}
			if total := segSum(seg); total < 0 || total > durSec {
				return nil, errors.New("ramp-up segments must be >=1s and sum <= durationSec")
			}
			up = seg[0]
		}
		phases := []phase{{sec: up, fromVU: base, toVU: peak}}
		if rest := durSec - up; rest > 0 {
			phases = append(phases, phase{sec: rest, fromVU: peak, toVU: peak})
		}
		return phases, nil
	case "spike", "peak":
		if len(seg) > 3 {
			return nil, errors.New(profile + " accepts at most 3 segments [up, hold, down]")
		}
		if len(seg) > 0 {
			if total := segSum(seg); total < 0 || total > durSec {
				return nil, errors.New(profile + " segments must be >=1s and sum <= durationSec")
			}
		}
		var up, hold, down int
		switch {
		case len(seg) == 3:
			up, hold, down = seg[0], seg[1], seg[2]
		case len(seg) == 2:
			up, hold, down = seg[0], seg[1], seg[0]
		case len(seg) == 1:
			up, hold, down = seg[0], seg[0], seg[0]
		case profile == "spike":
			// default: sharp excursion near the start, then back at base
			up = maxInt(1, durSec/10)
			hold = maxInt(1, durSec/20)
			down = maxInt(1, durSec/10)
			if up+hold+down > durSec {
				up, hold, down = 1, maxInt(1, durSec-2), 1
			}
		default: // peak default: trapezoid spread over the whole run
			up = maxInt(1, durSec/4)
			down = maxInt(1, durSec/4)
			hold = maxInt(1, durSec-up-down)
		}
		phases := []phase{
			{sec: up, fromVU: base, toVU: peak},
			{sec: hold, fromVU: peak, toVU: peak},
			{sec: down, fromVU: peak, toVU: base},
		}
		if rest := durSec - (up + hold + down); rest > 0 {
			phases = append(phases, phase{sec: rest, fromVU: base, toVU: base})
		}
		return phases, nil
	default:
		return nil, errors.New("profile must be one of fixed, ramp-up, spike, peak")
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// targetVU evaluates the piecewise profile at the given elapsed seconds.
func targetVU(phases []phase, elapsedSec float64) int {
	offset := elapsedSec
	for _, p := range phases {
		if offset < float64(p.sec) {
			if p.sec == 0 || p.fromVU == p.toVU {
				return p.toVU
			}
			frac := offset / float64(p.sec)
			return p.fromVU + int(frac*float64(p.toVU-p.fromVU)+0.5)
		}
		offset -= float64(p.sec)
	}
	return phases[len(phases)-1].toVU
}

// ---- validation ----

func validateStart(params startParams) error {
	if len(params.Requests) == 0 {
		return errors.New("requests must not be empty")
	}
	if len(params.Requests) > maxScenarioReqs {
		return errors.New("requests exceeds scenario limit")
	}
	for _, req := range params.Requests {
		if req.URL == "" {
			return errors.New("requests url must not be empty")
		}
		if len(req.URL) > 4096 {
			return errors.New("requests url too long")
		}
		if req.Method == "" {
			return errors.New("requests method must not be empty")
		}
	}
	if params.VU < 1 || params.VU > maxVU {
		return errors.New("vu must be between 1 and 10000")
	}
	if params.DurationSec < 1 || params.DurationSec > maxDurationSec {
		return errors.New("durationSec must be between 1 and 3600")
	}
	if _, err := buildPhases(params.Profile, params.ProfileParams, params.VU, params.DurationSec); err != nil {
		return err
	}
	if params.Thresholds.P95Ms != nil && *params.Thresholds.P95Ms <= 0 {
		return errors.New("thresholds.p95Ms must be > 0")
	}
	if params.Thresholds.ErrorRatePct != nil && (*params.Thresholds.ErrorRatePct < 0 || *params.Thresholds.ErrorRatePct > 100) {
		return errors.New("thresholds.errorRatePct must be between 0 and 100")
	}
	return nil
}

// ---- runner ----

func newRunner(params startParams, emit func(method string, params any)) (*runner, error) {
	if err := validateStart(params); err != nil {
		return nil, err
	}
	phases, err := buildPhases(params.Profile, params.ProfileParams, params.VU, params.DurationSec)
	if err != nil {
		return nil, err
	}
	secure := &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			MaxIdleConns:        params.VU * 2,
			MaxIdleConnsPerHost: params.VU,
			IdleConnTimeout:     30 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}
	insecure := &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			MaxIdleConns:        params.VU * 2,
			MaxIdleConnsPerHost: params.VU,
			IdleConnTimeout:     30 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // explicit user opt-in (-k)
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	return &runner{
		params:         params,
		phases:         phases,
		runID:          newRunID(),
		emit:           emit,
		clientSecure:   secure,
		clientInsecure: insecure,
		ctx:            ctx,
		cancel:         cancel,
		hist:           newHistogram(),
		status:         map[int]int{},
		startedAt:      now,
		lastTickAt:     now,
		done:           make(chan struct{}),
		summaryCh:      make(chan finishSummary, 1),
	}, nil
}

func newRunID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "run-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf)
}

// run drives the control loop until duration elapses or stop cancels the
// context, then tears down workers and publishes the summary.
func (r *runner) run() {
	defer close(r.done)
	// startedAt/lastTickAt are initialized at construction so apiload/status
	// can read them before this goroutine is scheduled.

	control := time.NewTicker(controlInterval)
	ticks := time.NewTicker(tickInterval)
	defer control.Stop()
	defer ticks.Stop()

loop:
	for {
		if time.Since(r.startedAt) >= time.Duration(r.params.DurationSec)*time.Second {
			break loop
		}
		select {
		case <-r.ctx.Done():
			break loop
		case now := <-control.C:
			target := targetVU(r.phases, now.Sub(r.startedAt).Seconds())
			r.adjustWorkers(target)
		case <-ticks.C:
			r.emitTick()
		}
	}

	r.cancel() // abort in-flight requests; they are not counted
	r.adjustWorkers(0)
	r.wg.Wait()
	summary := r.buildSummary()
	if r.emit != nil {
		r.emit("apiload.finished", summary)
	}
	r.summaryCh <- summary
}

// adjustWorkers grows or retires the worker pool to match target VU.
// Retired workers exit after their current request finishes.
func (r *runner) adjustWorkers(target int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := len(r.workers)
	switch {
	case target > current:
		for i := current; i < target; i++ {
			handle := &workerHandle{}
			r.workers = append(r.workers, handle)
			r.runningVU.Add(1)
			r.wg.Add(1)
			go r.worker(handle)
		}
	case target < current:
		for i := current - 1; i >= target; i-- {
			r.workers[i].retire.Store(true)
		}
		r.workers = r.workers[:target]
	}
}

func (r *runner) worker(handle *workerHandle) {
	defer r.wg.Done()
	defer r.runningVU.Add(-1)
	for {
		if handle.retire.Load() {
			return
		}
		select {
		case <-r.ctx.Done():
			return
		default:
		}
		seq := r.reqSeq.Add(1)
		req := r.params.Requests[(seq-1)%uint64(len(r.params.Requests))]
		r.execute(req)
	}
}

func (r *runner) execute(req loadRequest) {
	var body io.Reader
	if req.Body != "" {
		body = bytes.NewReader([]byte(req.Body))
	}
	httpReq, err := http.NewRequestWithContext(r.ctx, req.Method, req.URL, body)
	if err != nil {
		r.recordTransportFailure(req, "connect", 0)
		return
	}
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", "com.zhjfs.apiload/1.0")
	}
	client := r.clientSecure
	if req.Insecure {
		client = r.clientInsecure
	}
	start := time.Now()
	resp, err := client.Do(httpReq)
	if err != nil {
		if r.ctx.Err() != nil {
			return // aborted by stop/shutdown: not traffic
		}
		r.recordTransportFailure(req, classifyTransport(err), time.Since(start))
		return
	}
	// Read the body (capped) so duration reflects a completed response and the
	// connection can be reused; keep a short excerpt for failure diagnosis.
	excerpt := ""
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		buf := make([]byte, maxBodySample)
		n, _ := io.ReadFull(resp.Body, buf)
		excerpt = string(buf[:n])
		_, _ = io.Copy(io.Discard, resp.Body)
	} else {
		_, _ = io.CopyN(io.Discard, resp.Body, maxDrainBytes)
	}
	_ = resp.Body.Close()
	duration := time.Since(start)

	r.sent.Add(1)
	r.mu.Lock()
	r.hist.record(duration.Seconds() * 1000)
	r.status[resp.StatusCode]++
	r.mu.Unlock()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		r.trackSlow(req, resp.StatusCode, duration)
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		r.err4xx.Add(1)
		r.errs.Add(1)
		r.recordFailSample(req, resp.StatusCode, duration, "4xx", excerpt)
	case resp.StatusCode >= 500:
		r.err5xx.Add(1)
		r.errs.Add(1)
		r.recordFailSample(req, resp.StatusCode, duration, "5xx", excerpt)
	default: // 1xx/3xx-final: unexpected for a completed exchange
		r.errOther.Add(1)
		r.errs.Add(1)
		r.recordFailSample(req, resp.StatusCode, duration, "other", excerpt)
	}
}

func classifyTransport(err error) string {
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	return "connect"
}

func (r *runner) recordTransportFailure(req loadRequest, kind string, dur time.Duration) {
	switch kind {
	case "timeout":
		r.errTimeout.Add(1)
	default:
		r.errConnect.Add(1)
	}
	r.errs.Add(1)
	r.recordFailSample(req, 0, dur, kind, "")
}

func (r *runner) trackSlow(req loadRequest, status int, dur time.Duration) {
	s := sample{
		OffsetMs: time.Since(r.startedAt).Milliseconds(),
		Method:   req.Method,
		URL:      req.URL,
		Status:   status,
		DurMs:    round1(dur.Seconds() * 1000),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.topSlow) < topSlowCap {
		r.topSlow = append(r.topSlow, s)
		sort.Slice(r.topSlow, func(i, j int) bool { return r.topSlow[i].DurMs > r.topSlow[j].DurMs })
		return
	}
	if s.DurMs > r.topSlow[len(r.topSlow)-1].DurMs {
		r.topSlow[len(r.topSlow)-1] = s
		sort.Slice(r.topSlow, func(i, j int) bool { return r.topSlow[i].DurMs > r.topSlow[j].DurMs })
	}
}

func (r *runner) recordFailSample(req loadRequest, status int, dur time.Duration, kind, excerpt string) {
	s := sample{
		OffsetMs:    time.Since(r.startedAt).Milliseconds(),
		Method:      req.Method,
		URL:         req.URL,
		Status:      status,
		DurMs:       round1(dur.Seconds() * 1000),
		Err:         kind,
		BodyExcerpt: excerpt,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.topFail) < topFailCap {
		r.topFail = append(r.topFail, s)
	}
}

// emitTick pushes one aggregated snapshot per second (never per request).
func (r *runner) emitTick() {
	payload := r.snapshotTick()
	if r.emit != nil {
		r.emit("apiload.tick", payload)
	}
}

func (r *runner) snapshotTick() tickPayload {
	now := time.Now()
	elapsed := now.Sub(r.startedAt)
	sent := r.sent.Load()
	r.mu.Lock()
	window := now.Sub(r.lastTickAt).Seconds()
	if window <= 0 {
		window = 1
	}
	payload := tickPayload{
		RunID:        r.runID,
		ElapsedSec:   int64(elapsed.Seconds()),
		VU:           r.runningVU.Load(),
		Sent:         sent,
		Errors:       r.errs.Load(),
		RPS:          round1(float64(sent-r.prevSent) / window),
		AvgMs:        r.hist.avg(),
		P50:          r.hist.percentile(50),
		P95:          r.hist.percentile(95),
		P99:          r.hist.percentile(99),
		ErrBreakdown: r.errBreakdownLocked(),
	}
	r.prevSent = sent
	r.lastTickAt = now
	r.mu.Unlock()
	return payload
}

func (r *runner) errBreakdownLocked() map[string]uint64 {
	return map[string]uint64{
		"timeout": r.errTimeout.Load(),
		"connect": r.errConnect.Load(),
		"4xx":     r.err4xx.Load(),
		"5xx":     r.err5xx.Load(),
		"other":   r.errOther.Load(),
	}
}

func (r *runner) buildSummary() finishSummary {
	elapsed := time.Since(r.startedAt)
	sent := r.sent.Load()
	errCount := r.errs.Load()
	r.mu.Lock()
	summary := finishSummary{
		RunID:        r.runID,
		Profile:      r.params.Profile,
		PeakVU:       r.params.VU,
		DurationSec:  r.params.DurationSec,
		ElapsedSec:   int64(elapsed.Seconds()),
		Sent:         sent,
		Errors:       errCount,
		MinMs:        round1(r.hist.min()),
		AvgMs:        round1(r.hist.avg()),
		P50:          round1(r.hist.percentile(50)),
		P90:          round1(r.hist.percentile(90)),
		P95:          round1(r.hist.percentile(95)),
		P99:          round1(r.hist.percentile(99)),
		MaxMs:        round1(r.hist.max()),
		ErrBreakdown: r.errBreakdownLocked(),
		StatusCounts: map[string]int{},
		Histogram:    r.hist.bucketsSnapshot(),
		TopSlow:      append([]sample{}, r.topSlow...),
		TopFail:      append([]sample{}, r.topFail...),
	}
	for code, count := range r.status {
		summary.StatusCounts[strconv.Itoa(code)] = count
	}
	r.mu.Unlock()
	if elapsed.Seconds() > 0 {
		summary.AvgRPS = round1(float64(sent) / elapsed.Seconds())
	}
	summary.Thresholds = r.verdict(summary)
	return summary
}

func (r *runner) verdict(summary finishSummary) thresholdVerdict {
	verdict := thresholdVerdict{Pass: true}
	if given := r.params.Thresholds.P95Ms; given != nil {
		pass := summary.P95 <= *given
		verdict.P95MsGiven = *given
		verdict.P95Pass = &pass
		if !pass {
			verdict.Pass = false
		}
	}
	if given := r.params.Thresholds.ErrorRatePct; given != nil {
		rate := 0.0
		if summary.Sent > 0 {
			rate = float64(summary.Errors) / float64(summary.Sent) * 100
		}
		pass := rate <= *given
		verdict.ErrorRatePctGiven = *given
		verdict.ErrorRatePass = &pass
		if !pass {
			verdict.Pass = false
		}
	}
	return verdict
}

// statusSnapshot is used by apiload/status for reconnecting UIs.
func (r *runner) statusSnapshot() tickPayload {
	return r.snapshotTick()
}
