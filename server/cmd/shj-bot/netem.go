package main

import (
	"math/rand/v2"
	"time"
)

// delayLine models the weak network of SEC-004 on the bot's uplink: every
// frame arrives one latency later; a lost frame is retransmitted one round
// trip (2 × latency) later and, as on TCP, holds back the frames sent
// after it (head-of-line blocking), the same model as the A04 weak-network
// test. Not safe for concurrent use.
type delayLine struct {
	latency time.Duration
	lossBps int
	rng     *rand.Rand
	lost    int
	last    time.Time
}

func newDelayLine(latency time.Duration, lossBps int, seed uint64) *delayLine {
	return &delayLine{latency: latency, lossBps: lossBps, rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

// deliverAt is when a frame sent at sent reaches the server.
func (d *delayLine) deliverAt(sent time.Time) time.Time {
	at := sent.Add(d.latency)
	if d.lossBps > 0 && d.rng.IntN(10000) < d.lossBps {
		d.lost++
		at = at.Add(2 * d.latency)
	}
	if at.Before(d.last) {
		at = d.last
	}
	d.last = at
	return at
}
