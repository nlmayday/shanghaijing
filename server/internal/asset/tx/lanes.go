package tx

import (
	"context"
	"sync"
)

// laneKey is one initiator: its commands commit one after another.
type laneKey struct {
	scope Scope
	actor int64
}

// lanes serializes the commands of one initiator in arrival order
// (character_asset_seq, 05_technology/02 §1.1); different initiators run
// in parallel.
type lanes struct {
	mu sync.Mutex
	m  map[laneKey]*lane
}

type lane struct {
	tail chan struct{} // closed when the last queued command is done
	seq  uint64
	refs int
}

func newLanes() *lanes { return &lanes{m: map[laneKey]*lane{}} }

// acquire queues behind the initiator's previous command and waits for it.
// It returns the command's sequence number and the release function. When
// ctx ends first the place is still released in order, after the
// predecessor, so later commands keep their order.
func (ls *lanes) acquire(ctx context.Context, k laneKey) (uint64, func(), error) {
	ls.mu.Lock()
	l, ok := ls.m[k]
	if !ok {
		done := make(chan struct{})
		close(done)
		l = &lane{tail: done}
		ls.m[k] = l
	}
	prev, mine := l.tail, make(chan struct{})
	l.tail = mine
	l.seq++
	l.refs++
	seq := l.seq
	ls.mu.Unlock()
	release := func() {
		close(mine)
		ls.mu.Lock()
		defer ls.mu.Unlock()
		if l.refs--; l.refs == 0 {
			delete(ls.m, k)
		}
	}
	select {
	case <-prev:
		return seq, release, nil
	case <-ctx.Done():
		go func() {
			<-prev
			release()
		}()
		return seq, nil, ctx.Err()
	}
}

// inflight counts the commands being executed per key (IN_PROGRESS).
type inflight struct {
	mu sync.Mutex
	m  map[Key]int
}

func newInflight() *inflight { return &inflight{m: map[Key]int{}} }

func (f *inflight) add(k Key) func() {
	f.mu.Lock()
	f.m[k]++
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.m[k]--; f.m[k] == 0 {
			delete(f.m, k)
		}
	}
}

// hasRequest reports a command of k's initiator and request_id being
// executed under any sub key.
func (f *inflight) hasRequest(k Key) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for x, n := range f.m {
		if n > 0 && x.Scope == k.Scope && x.Actor == k.Actor && x.RequestID == k.RequestID {
			return true
		}
	}
	return false
}

func (f *inflight) has(k Key) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m[k] > 0
}
