package calc

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func waitJob(t *testing.T, s *Server, id string, want pb.JobState) *pb.GetJobResponse {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var resp pb.GetJobResponse
		mustOK(t)(doCall(t, s, "GetJob", &pb.GetJobRequest{JobId: id}, &resp))
		if resp.GetJob().GetState() == want {
			return &resp
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s stuck in %v", id, resp.GetJob())
		}
		time.Sleep(time.Millisecond)
	}
}

// 耗时长的计算返回任务 ID，可查询进度与结果；同样的输入与种子命中已有结果.
func TestJobsProgressResultAndCacheHit(t *testing.T) {
	s := newTestServer(t)
	release := make(chan struct{})
	started := make(chan struct{})
	runs := 0
	run := func(progress func(int32)) (proto.Message, error) {
		runs++
		progress(2500)
		close(started)
		<-release
		return &pb.SimulateLootResponse{Samples: 1000}, nil
	}
	first := s.jobs.start("SimulateLoot|key-1", run)
	if first.GetJobId() == "" || first.GetCacheHit() {
		t.Fatalf("first start %+v", first)
	}
	<-started
	running := waitJob(t, s, first.GetJobId(), pb.JobState_JOB_STATE_RUNNING)
	if running.GetJob().GetProgressBps() != 2500 || running.GetResult() != nil {
		t.Fatalf("running %+v", running)
	}
	again := s.jobs.start("SimulateLoot|key-1", run)
	if again.GetJobId() != first.GetJobId() || !again.GetCacheHit() {
		t.Fatalf("same input did not hit: %+v", again)
	}
	close(release)
	done := waitJob(t, s, first.GetJobId(), pb.JobState_JOB_STATE_DONE)
	if done.GetLoot().GetSamples() != 1000 || done.GetJob().GetProgressBps() != 10000 {
		t.Fatalf("done %+v", done)
	}
	if hit := s.jobs.start("SimulateLoot|key-1", run); !hit.GetCacheHit() || hit.GetState() != pb.JobState_JOB_STATE_DONE || runs != 1 {
		t.Fatalf("finished job not reused: %+v runs %d", hit, runs)
	}
	if other := s.jobs.start("SimulateLoot|key-2", func(func(int32)) (proto.Message, error) { return &pb.SimulateLootResponse{}, nil }); other.GetJobId() == first.GetJobId() {
		t.Fatal("different input got the same job")
	}
}

func TestJobFailureAndUnknownID(t *testing.T) {
	s := newTestServer(t)
	info := s.jobs.start("x|fail", func(func(int32)) (proto.Message, error) { return nil, errors.New("boom") })
	failed := waitJob(t, s, info.GetJobId(), pb.JobState_JOB_STATE_FAILED)
	if failed.GetJob().GetErrorDetail() == "" {
		t.Fatalf("failed job without detail: %+v", failed)
	}
	code, er := doCall(t, s, "GetJob", &pb.GetJobRequest{JobId: "job-nope"}, &pb.GetJobResponse{})
	if code != http.StatusBadRequest || er.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("unknown job: %d %v", code, er)
	}
}

// A panicking job fails instead of taking the process down.
func TestJobPanicFails(t *testing.T) {
	s := newTestServer(t)
	info := s.jobs.start("x|panic", func(func(int32)) (proto.Message, error) { panic("bad") })
	waitJob(t, s, info.GetJobId(), pb.JobState_JOB_STATE_FAILED)
}
