package main

import "math"

// Log-bucket histogram for latency distribution.
//
// Buckets are geometric from 1ms to 60s with ratio 1.05 (~226 buckets), plus
// an implicit overflow bucket for values above 60s. The 5% relative bucket
// width bounds percentile interpolation error well under the 5% acceptance
// defined in .pi/skills/api-load-test/references/engine-design.md §4.
// Exact min/max/avg are tracked separately so the summary never lies about
// the extremes even when they fall outside the bucketed range.
//
// Not thread-safe: the runner guards it with its own mutex.
type histogram struct {
	counts []uint64
	total  uint64
	sumMs  float64
	minMs  float64
	maxMs  float64
}

const (
	histMinMs = 1.0
	histMaxMs = 60000.0
	histRatio = 1.05
)

func newHistogram() *histogram {
	buckets := int(math.Ceil(math.Log(histMaxMs/histMinMs)/math.Log(histRatio))) + 1
	return &histogram{
		counts: make([]uint64, buckets),
		minMs:  math.Inf(1),
	}
}

func (h *histogram) bucketIndex(ms float64) int {
	if ms <= histMinMs {
		return 0
	}
	index := int(math.Log(ms/histMinMs) / math.Log(histRatio))
	if index < 0 {
		return 0
	}
	if index >= len(h.counts) {
		return len(h.counts) - 1
	}
	return index
}

func (h *histogram) record(ms float64) {
	h.total++
	h.sumMs += ms
	if ms < h.minMs {
		h.minMs = ms
	}
	if ms > h.maxMs {
		h.maxMs = ms
	}
	h.counts[h.bucketIndex(ms)]++
}

// percentile returns the interpolated p-th percentile (0..100) in milliseconds.
func (h *histogram) percentile(p float64) float64 {
	if h.total == 0 {
		return 0
	}
	rank := p / 100 * float64(h.total)
	cumulative := 0.0
	for index, count := range h.counts {
		if count == 0 {
			continue
		}
		previous := cumulative
		cumulative += float64(count)
		if cumulative < rank {
			continue
		}
		lo := histMinMs * math.Pow(histRatio, float64(index))
		if index == len(h.counts)-1 {
			// Overflow bucket: interpolate between its floor and the exact max.
			hi := math.Max(h.maxMs, lo)
			frac := (rank - previous) / float64(count)
			return lo + frac*(hi-lo)
		}
		hi := lo * histRatio
		frac := (rank - previous) / float64(count)
		return lo + frac*(hi-lo)
	}
	return h.maxMs
}

func (h *histogram) min() float64 {
	if h.total == 0 {
		return 0
	}
	return h.minMs
}

func (h *histogram) max() float64 {
	return h.maxMs
}

func (h *histogram) avg() float64 {
	if h.total == 0 {
		return 0
	}
	return h.sumMs / float64(h.total)
}

// bucketsSnapshot renders the distribution for the result page histogram:
// one row per non-empty bucket with its upper edge in milliseconds.
type histBucket struct {
	UpperMs float64 `json:"upperMs"`
	Count   uint64  `json:"count"`
}

func (h *histogram) bucketsSnapshot() []histBucket {
	out := make([]histBucket, 0, len(h.counts))
	for index, count := range h.counts {
		if count == 0 {
			continue
		}
		upper := histMinMs * math.Pow(histRatio, float64(index+1))
		if index == len(h.counts)-1 {
			upper = math.Max(h.maxMs, upper)
		}
		out = append(out, histBucket{UpperMs: round1(upper), Count: count})
	}
	return out
}

func round1(value float64) float64 {
	return math.Round(value*10) / 10
}
