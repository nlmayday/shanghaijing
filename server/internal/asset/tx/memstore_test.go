package tx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// memStore is an in-memory Store for the offline tests. Business state is
// a counter map; a handler stages changes on its memTx and they become
// visible only when the transaction commits, like the result row. The same
// behaviour runs against PostgreSQL in persist/requestdb.
type memStore struct {
	mu    sync.Mutex
	rows  map[Key]Record
	state map[string]int64
	locks [][]LockKey // lock order of each transaction, in begin order

	failBegin  error
	failLookup error
	failFinal  error
	failSubs   error   // returned by LookupSubKeys
	lockErr    error   // returned by every Lock
	commitMode string  // "", "lost" (commits, then errors) or "fail" (errors without committing)
	dupOnSave  *Record // stored by "another process" right before SaveResult
	begun      int
	// on, when set, runs at the start of Begin, Lock, SaveResult and
	// Commit with the call's name (stage timing tests advance a clock).
	on func(call string)
}

var errInjected = errors.New("injected failure")

func newMemStore() *memStore { return &memStore{rows: map[Key]Record{}, state: map[string]int64{}} }

func (s *memStore) Begin(context.Context) (Tx, error) {
	s.hook("begin")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failBegin != nil {
		return nil, s.failBegin
	}
	s.begun++
	s.locks = append(s.locks, nil)
	return &memTx{s: s, idx: len(s.locks) - 1, staged: map[string]int64{}}, nil
}

func (s *memStore) hook(call string) {
	if s.on != nil {
		s.on(call)
	}
}

func (s *memStore) Lookup(_ context.Context, k Key) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failLookup != nil {
		return Record{}, false, s.failLookup
	}
	r, ok := s.rows[k]
	return r, ok, nil
}

// LookupSubKeys implements SubKeyLookup: every per-sub-key row of the
// request, by sub key.
func (s *memStore) LookupSubKeys(_ context.Context, k Key) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failSubs != nil {
		return nil, s.failSubs
	}
	var out []Record
	for rk, r := range s.rows {
		if rk.Scope == k.Scope && rk.Actor == k.Actor && rk.RequestID == k.RequestID && rk.SubKey != "" {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Record) int { return strings.Compare(a.SubKey, b.SubKey) })
	return out, nil
}

func (s *memStore) SaveFinal(_ context.Context, r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failFinal != nil {
		return s.failFinal
	}
	if _, dup := s.rows[r.Key]; dup {
		return ErrDuplicate
	}
	s.rows[r.Key] = r
	return nil
}

func (s *memStore) row(k Key) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[k]
	return r, ok
}

func (s *memStore) value(name string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state[name]
}

func (s *memStore) rowCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rows)
}

type memTx struct {
	s      *memStore
	idx    int
	staged map[string]int64
	result *Record
	done   bool
}

func (t *memTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("memTx: no SQL offline")
}

func (t *memTx) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func (t *memTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("memTx: no SQL offline")
}

// stage adds delta to a business counter at commit.
func (t *memTx) stage(name string, delta int64) { t.staged[name] += delta }

func (t *memTx) Lock(_ context.Context, k LockKey) error {
	t.s.hook("lock")
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.s.lockErr != nil {
		return t.s.lockErr
	}
	t.s.locks[t.idx] = append(t.s.locks[t.idx], k)
	return nil
}

func (t *memTx) SaveResult(_ context.Context, r Record) error {
	t.s.hook("save")
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if d := t.s.dupOnSave; d != nil {
		t.s.rows[d.Key], t.s.dupOnSave = *d, nil
	}
	if _, dup := t.s.rows[r.Key]; dup {
		return ErrDuplicate
	}
	t.result = &r
	return nil
}

func (t *memTx) Commit(context.Context) error {
	t.s.hook("commit")
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.done {
		return errors.New("memTx: already done")
	}
	t.done = true
	if t.s.commitMode == "fail" {
		return errInjected
	}
	for k, v := range t.staged {
		t.s.state[k] += v
	}
	if t.result != nil {
		t.s.rows[t.result.Key] = *t.result
	}
	if t.s.commitMode == "lost" {
		return errInjected
	}
	return nil
}

func (t *memTx) Rollback(context.Context) error {
	t.done = true
	return nil
}
