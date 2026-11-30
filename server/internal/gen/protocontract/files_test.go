package protocontract

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// DEC-2026-118②: ErrorCode and ErrorReply live in errors.proto, which imports
// nothing, so code that only needs error codes (the account client, the HTTP
// error body) no longer pulls in the envelope and every world message.
func TestErrorTypesInOwnFile(t *testing.T) {
	for _, d := range []protoreflect.Descriptor{
		pb.ErrorCode(0).Descriptor(),
		(&pb.ErrorReply{}).ProtoReflect().Descriptor(),
	} {
		if got := strings.TrimPrefix(d.ParentFile().Path(), pkgPrefix); got != "errors.proto" {
			t.Errorf("%s declared in %s, want errors.proto", d.FullName(), got)
		}
	}
	fd := pb.ErrorCode(0).Descriptor().ParentFile()
	if n := fd.Imports().Len(); n != 0 {
		t.Errorf("%s imports %d files, want none", fd.Path(), n)
	}
}

// DEC-2026-116, DEC-2026-120②, DEC-2026-129: the handshake carries the
// request timeout, the prediction correction threshold and the path point
// limit as new field numbers.
func TestHandshakeTimeoutFields(t *testing.T) {
	fields := (&pb.HandshakeResponse{}).ProtoReflect().Descriptor().Fields()
	for num, want := range map[protoreflect.FieldNumber]struct {
		name protoreflect.Name
		kind protoreflect.Kind
	}{
		12: {"request_timeout_ms", protoreflect.Int64Kind},
		13: {"correction_threshold_mm", protoreflect.Int64Kind},
		14: {"path_max_points", protoreflect.Uint32Kind},
	} {
		f := fields.ByNumber(num)
		if f == nil || f.Name() != want.name || f.Kind() != want.kind {
			t.Errorf("HandshakeResponse field %d = %v, want %v %s", num, f, want.kind, want.name)
		}
	}
}

// Type placement lines (T) record the file each top-level message and enum
// is declared in; a type moved between files fails until -update rewrites
// its T line (DEC-2026-118②: the ledger registers types by their new file).
func TestTypeFilesLedger(t *testing.T) {
	current := make(map[string]bool)
	for _, l := range typeLines() {
		current[l] = true
	}
	var seen int
	for _, l := range readLedger(t) {
		if !strings.HasPrefix(l, "T ") {
			continue
		}
		seen++
		if !current[l] {
			t.Errorf("type placement changed (run -update and review the move): %q", l)
		}
	}
	if seen == 0 {
		t.Error("published.txt has no T lines")
	}
	if !current["T shj.v1.ErrorCode errors.proto"] {
		t.Error("ErrorCode is not placed in errors.proto")
	}
}

// -update keeps every F and E line (append-only) but replaces T lines with
// the current placement: a file move is not a wire change.
func TestMergeLedgerReplacesTypeLines(t *testing.T) {
	published := []string{"E shj.v1.X 0 X_UNSPECIFIED", "T shj.v1.X common.proto"}
	current := []string{"E shj.v1.X 0 X_UNSPECIFIED", "T shj.v1.X errors.proto"}
	want := []string{"E shj.v1.X 0 X_UNSPECIFIED", "T shj.v1.X errors.proto"}
	if got := mergeLedger(published, current); !reflect.DeepEqual(got, want) {
		t.Errorf("mergeLedger = %q, want %q", got, want)
	}
	published = []string{"E shj.v1.X 1 X_OLD"}
	if got := mergeLedger(published, current); len(got) != 3 || got[0] != "E shj.v1.X 0 X_UNSPECIFIED" || got[1] != "E shj.v1.X 1 X_OLD" {
		t.Errorf("mergeLedger dropped a published value line: %q", got)
	}
}
