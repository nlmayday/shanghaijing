package main

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Intent classes whose acceptance latency the bot measures (NFR-LAT-001).
const (
	classMove  = "move"
	classSkill = "skill"
)

// hist keeps raw latency samples; a 10-minute run of one bot is a few
// thousand samples, so exact quantiles are cheap.
type hist struct {
	samples []time.Duration
	sorted  bool
}

func (h *hist) add(d time.Duration) {
	h.samples = append(h.samples, d)
	h.sorted = false
}

func (h *hist) merge(o *hist) {
	h.samples = append(h.samples, o.samples...)
	h.sorted = false
}

func (h *hist) count() int { return len(h.samples) }

// percentile is the nearest-rank p-th percentile (0 < p ≤ 100).
func (h *hist) percentile(p float64) time.Duration {
	n := len(h.samples)
	if n == 0 {
		return 0
	}
	if !h.sorted {
		sort.Slice(h.samples, func(i, j int) bool { return h.samples[i] < h.samples[j] })
		h.sorted = true
	}
	rank := int(math.Ceil(p / 100 * float64(n)))
	rank = min(max(rank, 1), n)
	return h.samples[rank-1]
}

// quantiles is one latency line of the run output.
type quantiles struct {
	Count int     `json:"count"`
	P50Ms float64 `json:"p50_ms"`
	P95Ms float64 `json:"p95_ms"`
	P99Ms float64 `json:"p99_ms"`
	MaxMs float64 `json:"max_ms"`
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (h *hist) quantiles() quantiles {
	return quantiles{Count: h.count(), P50Ms: ms(h.percentile(50)), P95Ms: ms(h.percentile(95)),
		P99Ms: ms(h.percentile(99)), MaxMs: ms(h.percentile(100))}
}

// summary is one bot's (or the whole run's) output.
type summary struct {
	Latency  map[string]quantiles `json:"latency"`
	Counters map[string]int64     `json:"counters"`
	Errors   int64                `json:"errors"`
	// TickRatePPM is the trend of world frame offsets against the bot's
	// clock, in parts per million: positive means ticks fall behind (a loop
	// backlog), negative that the server's loop clock runs fast.
	TickRatePPM float64 `json:"tick_rate_ppm"`
}

// tickSample is one world frame: when it arrived and its arrival minus
// its tick's slot.
type tickSample struct{ at, offset int64 }

// tickFrame records a world frame of tick, interval apart (1/tick_hz).
func (s *stats) tickFrame(tick uint64, interval time.Duration, at time.Time) {
	s.ticks = append(s.ticks, tickSample{at: at.UnixNano(), offset: at.UnixNano() - int64(tick)*int64(interval)})
}

// tickLateness fills TickRatePPM and the tick_late quantiles. The trend
// is taken from the medians of the first and last tenth (robust to slow
// ticks); tick_late is the offset minus the trend, minus its minimum.
func (s *stats) tickLateness(out *summary) {
	if len(s.ticks) == 0 {
		return
	}
	ts := append([]tickSample(nil), s.ticks...)
	sort.Slice(ts, func(i, j int) bool { return ts[i].at < ts[j].at })
	tenth := max(len(ts)/10, 1)
	at0, off0 := median(ts[:tenth])
	at1, off1 := median(ts[len(ts)-tenth:])
	rate := 0.0
	if at1 > at0 {
		rate = float64(off1-off0) / float64(at1-at0)
	}
	out.TickRatePPM = math.Round(rate * 1e6)
	res := make([]int64, len(ts))
	low := int64(math.MaxInt64)
	for i, t := range ts {
		res[i] = t.offset - int64(math.Round(rate*float64(t.at-at0)))
		low = min(low, res[i])
	}
	var h hist
	for _, r := range res {
		h.add(time.Duration(r - low))
	}
	out.Latency["tick_late"] = h.quantiles()
}

// median returns the median arrival time and the median offset.
func median(ts []tickSample) (at, offset int64) {
	var a, o hist
	for _, t := range ts {
		a.add(time.Duration(t.at))
		o.add(time.Duration(t.offset))
	}
	return int64(a.percentile(50)), int64(o.percentile(50))
}

// stats is one bot's measurements. Not safe for concurrent use; each bot
// owns one and the runner merges them after the bots stop.
type stats struct {
	lat      map[string]*hist
	counters map[string]int64
	ticks    []tickSample
}

func newStats() *stats {
	return &stats{lat: map[string]*hist{}, counters: map[string]int64{}}
}

func (s *stats) latency(class string, d time.Duration) {
	h := s.lat[class]
	if h == nil {
		h = &hist{}
		s.lat[class] = h
	}
	h.add(d)
}

// count adds one to a counter. Counters named error.* are errors: the
// run's "no errors" verdict sums them.
func (s *stats) count(name string) { s.counters[name]++ }

// merge adds o's samples and counters into s.
func (s *stats) merge(o *stats) {
	for k, h := range o.lat {
		dst := s.lat[k]
		if dst == nil {
			dst = &hist{}
			s.lat[k] = dst
		}
		dst.merge(h)
	}
	for k, v := range o.counters {
		s.counters[k] += v
	}
	s.ticks = append(s.ticks, o.ticks...)
}

func (s *stats) summary() summary {
	out := summary{Latency: map[string]quantiles{}, Counters: map[string]int64{}}
	for k, h := range s.lat {
		out.Latency[k] = h.quantiles()
	}
	for k, v := range s.counters {
		out.Counters[k] = v
		if strings.HasPrefix(k, "error.") {
			out.Errors += v
		}
	}
	s.tickLateness(&out)
	return out
}
