package calc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// maxFinishedJobs bounds the finished jobs kept for GetJob and cache hits.
const maxFinishedJobs = 256

type jobRun func(progress func(bps int32)) (proto.Message, error)

type job struct {
	info   *pb.JobInfo
	result proto.Message
}

// jobs runs long calculations in the background. A job's ID is derived from
// its key (method, config hash, request with the resolved seed), so the same
// input and seed find the existing job.
type jobs struct {
	mu       sync.Mutex
	byID     map[string]*job
	finished []string // finished job IDs, oldest first
}

func newJobs() *jobs { return &jobs{byID: map[string]*job{}} }

func jobID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "job-" + hex.EncodeToString(sum[:])[:20]
}

// start returns the job for key, starting it when it does not exist.
func (j *jobs) start(key string, run jobRun) *pb.JobInfo {
	id := jobID(key)
	j.mu.Lock()
	defer j.mu.Unlock()
	if existing, ok := j.byID[id]; ok {
		info := proto.Clone(existing.info).(*pb.JobInfo)
		info.CacheHit = true
		return info
	}
	jb := &job{info: &pb.JobInfo{JobId: id, State: pb.JobState_JOB_STATE_QUEUED}}
	j.byID[id] = jb
	go j.run(jb, run)
	return proto.Clone(jb.info).(*pb.JobInfo)
}

// startJob starts (or finds) the job for key and returns the method's reply:
// empty with its job field set while the job runs; on a hit on a finished job,
// a copy of the result with the job field set, so the first reply already
// carries it (C12 #9).
func (s *Server) startJob(key string, run jobRun, empty proto.Message) proto.Message {
	info := s.jobs.start(key, run)
	out := empty
	if info.GetState() == pb.JobState_JOB_STATE_DONE {
		if _, result, ok := s.jobs.get(info.GetJobId()); ok && result != nil {
			out = proto.Clone(result)
		}
	}
	m := out.ProtoReflect()
	if fd := m.Descriptor().Fields().ByName("job"); fd != nil {
		m.Set(fd, protoreflect.ValueOfMessage(info.ProtoReflect()))
	}
	return out
}

func (j *jobs) run(jb *job, run jobRun) {
	j.update(jb, func() { jb.info.State = pb.JobState_JOB_STATE_RUNNING })
	result, err := safeRun(run, func(bps int32) {
		j.update(jb, func() { jb.info.ProgressBps = min(max(bps, 0), 9999) })
	})
	j.update(jb, func() {
		if err != nil {
			jb.info.State, jb.info.ErrorDetail = pb.JobState_JOB_STATE_FAILED, err.Error()
		} else {
			jb.info.State, jb.info.ProgressBps, jb.result = pb.JobState_JOB_STATE_DONE, 10000, result
		}
		j.finished = append(j.finished, jb.info.JobId)
		for len(j.finished) > maxFinishedJobs {
			delete(j.byID, j.finished[0])
			j.finished = j.finished[1:]
		}
	})
}

func safeRun(run jobRun, progress func(int32)) (result proto.Message, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("job panicked: %v", p)
		}
	}()
	return run(progress)
}

func (j *jobs) update(jb *job, fn func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn()
}

// get returns a copy of the job's info and its result (nil until done).
func (j *jobs) get(id string) (*pb.JobInfo, proto.Message, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	jb, ok := j.byID[id]
	if !ok {
		return nil, nil, false
	}
	return proto.Clone(jb.info).(*pb.JobInfo), jb.result, true
}

func (s *Server) getJob(c *call, req *pb.GetJobRequest) (proto.Message, error) {
	info, result, ok := s.jobs.get(req.GetJobId())
	if !ok {
		return nil, invalid("unknown or expired job", "job_id")
	}
	resp := &pb.GetJobResponse{Job: info}
	switch r := result.(type) {
	case *pb.SimulateLootResponse:
		resp.Result = &pb.GetJobResponse_Loot{Loot: r}
	case *pb.CalcMatchDurationResponse:
		resp.Result = &pb.GetJobResponse_MatchDuration{MatchDuration: r}
	case *pb.QueryCombatMatrixResponse:
		resp.Result = &pb.GetJobResponse_CombatMatrix{CombatMatrix: r}
	case *pb.CalcGraduationCycleResponse:
		resp.Result = &pb.GetJobResponse_Graduation{Graduation: r}
	case *pb.RecomputeWithOverridesResponse:
		resp.Result = &pb.GetJobResponse_Recompute{Recompute: r}
	}
	return resp, nil
}
