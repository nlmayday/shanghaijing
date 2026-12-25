package gmapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// GM writes of the login page's announcements (P2-B18; gm.proto
// PutAnnouncement, DeleteAnnouncement, ListGmAnnouncements). Every call is
// audited like every GM call (ops.action.executed); writes add the content
// digests before and after. Formal approvals and preview are P8 (OPS-110,
// ISS-341).

// AnnouncementBoard is the announcement service (announce.Board).
type AnnouncementBoard interface {
	Put(ctx context.Context, operator string, in announce.PutInput) (announce.Record, *announce.Record, error)
	Withdraw(ctx context.Context, operator string, id int64) (announce.Record, announce.Record, error)
	GMRecords() []announce.Record
}

func (s *DebugServer) announcementRoutes(routes map[string]handler) {
	routes["PutAnnouncement"] = s.putAnnouncement
	routes["DeleteAnnouncement"] = s.deleteAnnouncement
	routes["ListGmAnnouncements"] = unary(func() *pb.ListGmAnnouncementsRequest { return &pb.ListGmAnnouncementsRequest{} },
		func(*pb.ListGmAnnouncementsRequest) (string, error) { return "announcements", nil },
		func(context.Context, port.GMCaller, *pb.ListGmAnnouncementsRequest) (*pb.ListGmAnnouncementsResponse, error) {
			resp := &pb.ListGmAnnouncementsResponse{}
			for _, r := range s.cfg.Announcements.GMRecords() {
				resp.Announcements = append(resp.Announcements, gmAnnouncement(r))
			}
			return resp, nil
		})
}

// parseAnnouncementID reads a GM announcement ID; "" is 0 (create).
func parseAnnouncementID(v string) (int64, error) {
	if v == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalid("announcement_id %q is not a GM announcement ID", v)
	}
	return id, nil
}

func checkPutAnnouncement(r *pb.PutAnnouncementRequest) (string, error) {
	id, err := parseAnnouncementID(r.GetAnnouncementId())
	if err != nil {
		return "-", err
	}
	if id == 0 {
		return "announcement:new", nil
	}
	return "announcement:" + r.GetAnnouncementId(), nil
}

func (s *DebugServer) putAnnouncement(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	call := func(ctx context.Context, by port.GMCaller, req *pb.PutAnnouncementRequest) (*pb.PutAnnouncementResponse, error) {
		id, _ := parseAnnouncementID(req.GetAnnouncementId())
		rec, before, err := s.cfg.Announcements.Put(ctx, by.Operator, announce.PutInput{ID: id, Title: req.GetTitle(),
			Body: req.GetBody(), Priority: req.GetPriority(), StartsAt: fromUnixMs(req.GetStartsAtUnixMs()),
			ExpiresAt: fromUnixMs(req.GetExpiresAtUnixMs()), ExpectedVersion: req.GetExpectedVersion()})
		if err != nil {
			return nil, announceError(err)
		}
		c.target = "announcement:" + strconv.FormatInt(rec.ID, 10)
		if before != nil {
			c.beforeHash = announcementHash(*before)
		}
		c.afterHash = announcementHash(rec)
		return &pb.PutAnnouncementResponse{Announcement: gmAnnouncement(rec)}, nil
	}
	return unary(func() *pb.PutAnnouncementRequest { return &pb.PutAnnouncementRequest{} }, checkPutAnnouncement, call)(ctx, w, c)
}

func checkDeleteAnnouncement(r *pb.DeleteAnnouncementRequest) (string, error) {
	id, err := parseAnnouncementID(r.GetAnnouncementId())
	if err != nil {
		return "-", err
	}
	if id == 0 {
		return "-", invalid("announcement_id is required")
	}
	return "announcement:" + r.GetAnnouncementId(), nil
}

func (s *DebugServer) deleteAnnouncement(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	call := func(ctx context.Context, by port.GMCaller, req *pb.DeleteAnnouncementRequest) (*pb.DeleteAnnouncementResponse, error) {
		id, _ := parseAnnouncementID(req.GetAnnouncementId())
		rec, before, err := s.cfg.Announcements.Withdraw(ctx, by.Operator, id)
		if err != nil {
			return nil, announceError(err)
		}
		c.beforeHash, c.afterHash = announcementHash(before), announcementHash(rec)
		return &pb.DeleteAnnouncementResponse{Announcement: gmAnnouncement(rec)}, nil
	}
	return unary(func() *pb.DeleteAnnouncementRequest { return &pb.DeleteAnnouncementRequest{} }, checkDeleteAnnouncement, call)(ctx, w, c)
}

// announceError maps the board's refusals to error codes; anything else
// (the store) is INTERNAL with no detail beyond the log.
func announceError(err error) error {
	switch {
	case errors.Is(err, announce.ErrNotFound):
		return port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "no such GM announcement")
	case errors.Is(err, announce.ErrInvalid), errors.Is(err, announce.ErrVersionConflict), errors.Is(err, announce.ErrWithdrawn):
		return port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "%v", err)
	}
	return port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "announcement not stored")
}

func fromUnixMs(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func gmAnnouncement(r announce.Record) *pb.GmAnnouncement {
	return &pb.GmAnnouncement{AnnouncementId: strconv.FormatInt(r.ID, 10), Title: r.Title, Body: r.Body, Priority: r.Priority,
		StartsAtUnixMs: unixMsOrZero(r.StartsAt), ExpiresAtUnixMs: unixMsOrZero(r.ExpiresAt), Version: r.Version,
		WithdrawnAtUnixMs: unixMsOrZero(r.WithdrawnAt), UpdatedBy: r.UpdatedBy, UpdatedAtUnixMs: unixMsOrZero(r.UpdatedAt)}
}

func unixMsOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// announcementHash digests the player-visible content and state of a GM
// announcement for the audit (first 16 bytes of SHA-256, hex).
func announcementHash(r announce.Record) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d\x00%s\x00%s\x00%d\x00%d\x00%d\x00%d\x00%d", r.ID, r.Title, r.Body, r.Priority,
		unixMsOrZero(r.StartsAt), unixMsOrZero(r.ExpiresAt), unixMsOrZero(r.WithdrawnAt), r.Version))
	return hex.EncodeToString(sum[:16])
}
