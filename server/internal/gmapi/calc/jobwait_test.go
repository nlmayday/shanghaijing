package calc

import (
	"fmt"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Long jobs (graduation, recompute, loot) are polled until they reach a
// terminal state instead of a fixed 2-minute wait (ISS-361, 总指挥
// 2026-12-27). RecomputeWithOverrides reports 5000 bps after its graduation
// half and nothing more until done: under -race at load 40-55 the economy
// half alone took 47-51 s, and in a full check it overran the old wait. The
// stall window must cover that silent half with margin for full-check
// contention; a job that does not move for that long is reported as stalled.
const (
	longJobTimeout  = 10 * time.Minute
	longJobStall    = 5 * time.Minute
	longJobInterval = 5 * time.Millisecond
)

type jobSample struct {
	elapsed time.Duration
	state   pb.JobState
	bps     int32
}

func (s jobSample) String() string {
	return fmt.Sprintf("%6.1fs %v %d", s.elapsed.Seconds(), s.state, s.bps)
}

// jobPoll is the progress history of one waited job: a sample is kept each
// time the state or progress changes.
type jobPoll struct {
	start   time.Time
	samples []jobSample
}

// observe records the job's current state and reports whether it changed.
func (p *jobPoll) observe(now time.Time, info *pb.JobInfo) bool {
	cur := jobSample{elapsed: now.Sub(p.start), state: info.GetState(), bps: info.GetProgressBps()}
	if n := len(p.samples); n > 0 && p.samples[n-1].state == cur.state && p.samples[n-1].bps == cur.bps {
		return false
	}
	p.samples = append(p.samples, cur)
	return true
}

// verdict returns why waiting must stop at now ("" to keep waiting): the
// overall cap passed, or the progress stayed unchanged for the stall window.
func (p *jobPoll) verdict(now time.Time, timeout, stall time.Duration) string {
	elapsed := now.Sub(p.start)
	if elapsed >= timeout {
		return fmt.Sprintf("not done after %v", timeout)
	}
	if n := len(p.samples); n > 0 && elapsed-p.samples[n-1].elapsed >= stall {
		return fmt.Sprintf("no progress for %v (stalled)", stall)
	}
	return ""
}

func (p *jobPoll) history() string {
	parts := make([]string, len(p.samples))
	for i, s := range p.samples {
		parts[i] = s.String()
	}
	return strings.Join(parts, "; ")
}

func waitJobLong(t *testing.T, s *Server, id string) *pb.GetJobResponse {
	t.Helper()
	return waitJobDone(t, s, id, longJobTimeout, longJobStall)
}

// waitJobDone polls GetJob until the job is DONE (FAILED fails the test).
// On timeout or stall the error lists every (elapsed, state, progress)
// change, so a hang is told apart from a slow run.
func waitJobDone(t *testing.T, s *Server, id string, timeout, stall time.Duration) *pb.GetJobResponse {
	t.Helper()
	p := &jobPoll{start: time.Now()}
	for {
		var resp pb.GetJobResponse
		mustOK(t)(doCall(t, s, "GetJob", &pb.GetJobRequest{JobId: id}, &resp))
		now := time.Now()
		p.observe(now, resp.GetJob())
		switch resp.GetJob().GetState() {
		case pb.JobState_JOB_STATE_DONE:
			return &resp
		case pb.JobState_JOB_STATE_FAILED:
			t.Fatalf("job failed: %s (progress: %s)", resp.GetJob().GetErrorDetail(), p.history())
		}
		if why := p.verdict(now, timeout, stall); why != "" {
			t.Fatalf("job %s %s; progress: %s", id, why, p.history())
		}
		time.Sleep(longJobInterval)
	}
}

// The wait stops on the overall cap or on a progress stall, and keeps
// going while progress moves, whatever the total time so far.
func TestJobPollVerdict(t *testing.T) {
	t0 := time.Unix(0, 0)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	running := func(bps int32) *pb.JobInfo {
		return &pb.JobInfo{State: pb.JobState_JOB_STATE_RUNNING, ProgressBps: bps}
	}
	p := &jobPoll{start: t0}
	p.observe(at(0), running(0))
	if p.observe(at(5), running(0)) {
		t.Error("unchanged progress recorded as a change")
	}
	p.observe(at(50), running(5000))
	if why := p.verdict(at(100), 300*time.Second, 60*time.Second); why != "" {
		t.Errorf("moving job stopped: %s", why)
	}
	if why := p.verdict(at(110), 300*time.Second, 60*time.Second); !strings.Contains(why, "stalled") {
		t.Errorf("stall verdict %q", why)
	}
	if why := p.verdict(at(300), 300*time.Second, time.Hour); !strings.Contains(why, "not done") {
		t.Errorf("timeout verdict %q", why)
	}
	if h := p.history(); !strings.Contains(h, "0.0s JOB_STATE_RUNNING 0") || !strings.Contains(h, "50.0s JOB_STATE_RUNNING 5000") {
		t.Errorf("history %q", h)
	}
}
