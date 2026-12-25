package api

import (
	"net/http"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Pre-login reads of the login and registration pages (P2-B18;
// account.proto ListServers, ListAnnouncements, GetRegistrationAgreement).
// They need no session and answer only configuration and announcement
// content: no host, address or dependency detail (DEC-2026-117①). Input
// checks are the account interface's own (POST, protojson without unknown
// fields, body size limit).

// PortalBackend is what the pre-login reads need.
type PortalBackend interface {
	Servers() []account.ServerEntry
	Agreement() account.AgreementRules
	Announcements() []announce.Entry
}

// WithPortal routes the three pre-login reads and returns the server.
func (s *AccountServer) WithPortal(p PortalBackend) *AccountServer {
	s.portal = p
	s.methods["ListServers"] = s.listServers
	s.methods["ListAnnouncements"] = s.listAnnouncements
	s.methods["GetRegistrationAgreement"] = s.getAgreement
	return s
}

var serverStatuses = map[string]pb.ServerStatus{
	account.ServerNormal:      pb.ServerStatus_SERVER_STATUS_NORMAL,
	account.ServerBusy:        pb.ServerStatus_SERVER_STATUS_BUSY,
	account.ServerMaintenance: pb.ServerStatus_SERVER_STATUS_MAINTENANCE,
	account.ServerNew:         pb.ServerStatus_SERVER_STATUS_NEW,
}

// listServers answers the configured list; with a valid session the
// current server carries the account's character count. A missing or
// invalid session is not an error here: the list comes without counts.
func (s *AccountServer) listServers(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.ListServersRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	count, counted := s.characterCount(r)
	resp := &pb.ListServersResponse{CharacterCountsIncluded: counted}
	for _, e := range s.portal.Servers() {
		m := &pb.ServerSummary{ServerId: e.ID, NameKey: e.NameKey, Status: serverStatuses[e.Status], Recommended: e.Recommended}
		if counted && e.Current {
			m.CharacterCount = count
		}
		resp.Servers = append(resp.Servers, m)
	}
	return resp, nil
}

func (s *AccountServer) characterCount(r *http.Request) (uint32, bool) {
	token := bearer(r)
	if token == "" {
		return 0, false
	}
	p, err := s.backend.Authenticate(r.Context(), token)
	if err != nil {
		return 0, false
	}
	roster, err := s.backend.ListCharacters(r.Context(), p)
	if err != nil {
		return 0, false
	}
	return uint32(len(roster.Characters)), true
}

func (s *AccountServer) listAnnouncements(_ *http.Request, body []byte) (proto.Message, error) {
	var req pb.ListAnnouncementsRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	resp := &pb.ListAnnouncementsResponse{}
	for _, e := range s.portal.Announcements() {
		resp.Announcements = append(resp.Announcements, &pb.Announcement{AnnouncementId: e.ID, TitleKey: e.TitleKey,
			Title: e.Title, BodyKey: e.BodyKey, Body: e.Body, PublishedAtUnixMs: unixMs(e.PublishedAt), Priority: e.Priority,
			ExpiresAtUnixMs: unixMs(e.ExpiresAt)})
	}
	return resp, nil
}

func (s *AccountServer) getAgreement(_ *http.Request, body []byte) (proto.Message, error) {
	var req pb.GetRegistrationAgreementRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	a := s.portal.Agreement()
	return &pb.GetRegistrationAgreementResponse{AgreementVersion: uint32(a.Version), DocumentKey: a.DocumentKey}, nil
}
