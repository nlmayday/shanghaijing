package telemetry

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const killHelperEnv = "SHJ_TELEMETRY_KILL_HELPER_DIR"

// TestP1D10KillHelper is the child process of TestP1D10KilledProcessKeepsAcked:
// it writes events forever and prints each request ID once EmitSync returned.
func TestP1D10KillHelper(t *testing.T) {
	dir := os.Getenv(killHelperEnv)
	if dir == "" {
		t.Skip("helper process only")
	}
	s, err := NewSink(testConfig(t, dir))
	if err != nil {
		fmt.Println("error", err)
		return
	}
	for i := 0; i < 1_000_000; i++ {
		ev := producerShapes()[0]
		ev.RequestID = fmt.Sprintf("r%d", i)
		if err := s.EmitSync(context.Background(), ev); err != nil {
			fmt.Println("error", err)
			return
		}
		fmt.Println("ack", ev.RequestID)
	}
}

// TestP1D10KilledProcessKeepsAcked: after SIGKILL every event whose
// EmitSync returned is in the file.
func TestP1D10KilledProcessKeepsAcked(t *testing.T) {
	if os.Getenv(killHelperEnv) != "" {
		t.Skip("inside helper")
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestP1D10KillHelper$", "-test.count=1")
	cmd.Env = append(os.Environ(), killHelperEnv+"="+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var acked []string
	sc := bufio.NewScanner(out)
	for sc.Scan() && len(acked) < 300 {
		line := sc.Text()
		if strings.HasPrefix(line, "error") {
			t.Fatalf("helper: %s", line)
		}
		if id, ok := strings.CutPrefix(line, "ack "); ok {
			acked = append(acked, id)
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if len(acked) < 300 {
		t.Fatalf("helper acked only %d events", len(acked))
	}
	written := map[string]bool{}
	for _, l := range readLines(t, dir)["2026-11-30/security.movement.rejected.jsonl"] {
		if r, ok := l["request_id"].(string); ok {
			written[r] = true
		}
	}
	for _, id := range acked {
		if !written[id] {
			t.Fatalf("acked event %s missing after kill (%d written)", id, len(written))
		}
	}
}
