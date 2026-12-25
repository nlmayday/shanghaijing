package gmapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// annStore is an in-memory announce.Store.
type annStore struct {
	mu   sync.Mutex
	rows map[int64]announce.Record
}

func (s *annStore) ListAnnouncements(context.Context) ([]announce.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []announce.Record
	for _, r := range s.rows {
		out = append(out, r)
	}
	return out, nil
}

func (s *annStore) InsertAnnouncement(_ context.Context, r announce.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[r.ID] = r
	return nil
}

func (s *annStore) UpdateAnnouncement(_ context.Context, r announce.Record, prev int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rows[r.ID].Version != prev {
		return announce.ErrVersionConflict
	}
	s.rows[r.ID] = r
	return nil
}

func annFixture(t *testing.T) (*fixture, *announce.Board) {
	t.Helper()
	var board *announce.Board
	f := newFixture(t, func(c *DebugConfig) {
		board = announce.NewBoard(nil, &annStore{rows: map[int64]announce.Record{}}, id.NewSequence(500), c.Clock)
		c.Announcements = board
	})
	if err := board.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return f, board
}

func lastOps(t *testing.T, f *fixture) telemetry.Event {
	t.Helper()
	var last telemetry.Event
	for _, e := range f.tel.events() {
		if e.Name == "ops.action.executed" {
			last = e
		}
	}
	if last.Name == "" {
		t.Fatal("no ops.action.executed")
	}
	return last
}

func startsMs(f *fixture) string { return strconv.FormatInt(f.clk.Now().UnixMilli(), 10) }

// P2-B18: PutAnnouncement creates a GM announcement (version 1, the
// operator as author); players see it; the call's ops.action.executed
// names the announcement and carries the content digest after.
func TestPutAnnouncementCreates(t *testing.T) {
	f, board := annFixture(t)
	rec := f.call("PutAnnouncement", `{"title":"维护","body":"今晚维护","priority":5,"startsAtUnixMs":"`+startsMs(f)+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	var resp pb.PutAnnouncementResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	a := resp.GetAnnouncement()
	if a.GetAnnouncementId() != "500" || a.GetVersion() != 1 || a.GetUpdatedBy() != testOperator || a.GetTitle() != "维护" ||
		a.GetPriority() != 5 || a.GetStartsAtUnixMs() != f.clk.Now().UnixMilli() {
		t.Errorf("announcement %v", a)
	}
	if got := board.Current(); len(got) != 1 || got[0].Title != "维护" {
		t.Errorf("board %+v", got)
	}
	e := lastOps(t, f)
	if fieldStr(e, "operation") != "PutAnnouncement" || fieldStr(e, "target") != "announcement:500" ||
		fieldStr(e, "result") != "SUCCESS" || fieldStr(e, "after_hash") == "" || fieldStr(e, "before_hash") != "" {
		t.Errorf("ops %+v", e)
	}
}

// Editing needs the current version; the audit carries the digests before
// and after.
func TestPutAnnouncementEditsWithVersion(t *testing.T) {
	f, _ := annFixture(t)
	f.call("PutAnnouncement", `{"title":"a","body":"b","startsAtUnixMs":"`+startsMs(f)+`"}`)
	created := fieldStr(lastOps(t, f), "after_hash")
	stale := f.call("PutAnnouncement", `{"announcementId":"500","title":"x","body":"y","startsAtUnixMs":"`+startsMs(f)+`","expectedVersion":"7"}`)
	if r := errorReplyOf(t, stale); stale.Code != http.StatusBadRequest || r.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("stale version: %d %v", stale.Code, r)
	}
	rec := f.call("PutAnnouncement", `{"announcementId":"500","title":"x","body":"y","startsAtUnixMs":"`+startsMs(f)+`","expectedVersion":"1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit %d %s", rec.Code, rec.Body)
	}
	e := lastOps(t, f)
	if fieldStr(e, "before_hash") != created || fieldStr(e, "after_hash") == created || fieldStr(e, "after_hash") == "" {
		t.Errorf("ops %+v (created %s)", e, created)
	}
}

// Bad input is refused with INVALID_ARGUMENT and audited as REJECTED.
func TestPutAnnouncementRefusesBadInput(t *testing.T) {
	f, board := annFixture(t)
	for _, body := range []string{
		`{"title":"","body":"b","startsAtUnixMs":"1"}`,
		`{"title":"t","body":"b"}`,
		`{"announcementId":"abc","title":"t","body":"b","startsAtUnixMs":"1","expectedVersion":"1"}`,
		`{"title":"t","body":"b","startsAtUnixMs":"10","expiresAtUnixMs":"5"}`,
	} {
		rec := f.call("PutAnnouncement", body)
		if r := errorReplyOf(t, rec); rec.Code != http.StatusBadRequest || r.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("%s: %d %v", body, rec.Code, r)
		}
		if fieldStr(lastOps(t, f), "result") != "REJECTED" {
			t.Errorf("%s: not audited as rejected", body)
		}
	}
	if len(board.GMRecords()) != 0 {
		t.Error("refused input stored")
	}
}

// DeleteAnnouncement withdraws: players no longer see it, the GM list keeps
// it with its withdrawal time; an unknown ID is GM_CONFIG_ID_UNKNOWN.
func TestDeleteAnnouncementWithdraws(t *testing.T) {
	f, board := annFixture(t)
	f.call("PutAnnouncement", `{"title":"a","body":"b","startsAtUnixMs":"`+startsMs(f)+`"}`)
	f.clk.Advance(time.Minute)
	rec := f.call("DeleteAnnouncement", `{"announcementId":"500"}`)
	var resp pb.DeleteAnnouncementResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if resp.GetAnnouncement().GetWithdrawnAtUnixMs() != f.clk.Now().UnixMilli() || len(board.Current()) != 0 {
		t.Errorf("withdrawn %v current %v", resp.GetAnnouncement(), board.Current())
	}
	e := lastOps(t, f)
	if fieldStr(e, "operation") != "DeleteAnnouncement" || fieldStr(e, "before_hash") == "" ||
		fieldStr(e, "before_hash") == fieldStr(e, "after_hash") {
		t.Errorf("ops %+v", e)
	}
	list := f.call("ListGmAnnouncements", `{}`)
	var lr pb.ListGmAnnouncementsResponse
	if err := protojson.Unmarshal(list.Body.Bytes(), &lr); err != nil || len(lr.GetAnnouncements()) != 1 ||
		lr.GetAnnouncements()[0].GetWithdrawnAtUnixMs() == 0 {
		t.Errorf("list %s %v", list.Body, err)
	}
	unknown := f.call("DeleteAnnouncement", `{"announcementId":"9"}`)
	if r := errorReplyOf(t, unknown); r.GetCode() != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN {
		t.Errorf("unknown: %d %v", unknown.Code, r)
	}
}

// Without a board the methods are not routed.
func TestAnnouncementRoutesNeedBoard(t *testing.T) {
	f := newFixture(t)
	if rec := f.call("PutAnnouncement", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

func errorReplyOf(t *testing.T, rec *httptest.ResponseRecorder) *pb.ErrorReply {
	t.Helper()
	var r pb.ErrorReply
	if err := protojson.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("not an ErrorReply: %s", rec.Body)
	}
	return &r
}
