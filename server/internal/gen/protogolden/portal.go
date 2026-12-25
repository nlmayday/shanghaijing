package protogolden

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// portalCases are the samples of the pre-login reads (account.proto
// ListServers, ListAnnouncements, GetRegistrationAgreement; P2-B18), so the
// web login and registration pages check their JSON against protojson.
func portalCases() []Case {
	var out []Case
	out = append(out, serverCases()...)
	out = append(out, announcementCases()...)
	out = append(out, agreementCases()...)
	return out
}

func serverCases() []Case {
	return []Case{
		{Name: "ListServersRequest/empty", Message: &pb.ListServersRequest{},
			Accepts: []string{`{}`}, Rejects: []string{`{"noSuchField":1}`}},
		{Name: "ListServersResponse/empty", Message: &pb.ListServersResponse{},
			Accepts: []string{`{"servers":[],"characterCountsIncluded":false}`}},
		{Name: "ListServersResponse/full", Message: &pb.ListServersResponse{
			Servers: []*pb.ServerSummary{
				{ServerId: "server_qingqiu", NameKey: "loc.server.qingqiu.name", Status: pb.ServerStatus_SERVER_STATUS_NEW,
					Recommended: true, CharacterCount: 3},
				{ServerId: "server_b", NameKey: "loc.server.b.name", Status: pb.ServerStatus_SERVER_STATUS_NORMAL},
				{ServerId: "server_c", NameKey: "loc.server.c.name", Status: pb.ServerStatus_SERVER_STATUS_BUSY},
				{ServerId: "server_d", NameKey: "loc.server.d.name", Status: pb.ServerStatus_SERVER_STATUS_MAINTENANCE},
			},
			CharacterCountsIncluded: true,
		}, Accepts: []string{`{"servers":[{"server_id":"server_qingqiu","name_key":"loc.server.qingqiu.name",` +
			`"status":4,"recommended":true,"character_count":"3"},{"serverId":"server_b","nameKey":"loc.server.b.name",` +
			`"status":"SERVER_STATUS_NORMAL"},{"serverId":"server_c","nameKey":"loc.server.c.name","status":2},` +
			`{"serverId":"server_d","nameKey":"loc.server.d.name","status":"SERVER_STATUS_MAINTENANCE"}],` +
			`"character_counts_included":true}`},
			Rejects: []string{`{"servers":{}}`, `{"servers":[{"characterCount":-1}]}`, `{"characterCountsIncluded":"yes"}`}},
	}
}

func announcementCases() []Case {
	return []Case{
		{Name: "ListAnnouncementsRequest/empty", Message: &pb.ListAnnouncementsRequest{},
			Accepts: []string{`{}`}, Rejects: []string{`{"noSuchField":1}`}},
		{Name: "ListAnnouncementsResponse/empty", Message: &pb.ListAnnouncementsResponse{},
			Accepts: []string{`{"announcements":[]}`}},
		{Name: "ListAnnouncementsResponse/full", Message: &pb.ListAnnouncementsResponse{
			Announcements: []*pb.Announcement{
				{AnnouncementId: "500", TitleKey: "loc.notice.a.title", Title: "维护 公告", BodyKey: "loc.notice.a.body",
					Body: "今晚 维护", PublishedAtUnixMs: sampleUnixMs, Priority: 7, ExpiresAtUnixMs: bigUnixMs},
				{AnnouncementId: "notice_p2_welcome", TitleKey: "loc.notice.p2_welcome.title",
					BodyKey: "loc.notice.p2_welcome.body", PublishedAtUnixMs: sampleUnixMs},
			},
		}, Accepts: []string{`{"announcements":[{"announcement_id":"500","title_key":"loc.notice.a.title","title":"维护 公告",` +
			`"body_key":"loc.notice.a.body","body":"今晚 维护","published_at_unix_ms":1764400000000,"priority":"7",` +
			`"expires_at_unix_ms":"9223372036854775807"},{"announcementId":"notice_p2_welcome",` +
			`"titleKey":"loc.notice.p2_welcome.title","bodyKey":"loc.notice.p2_welcome.body",` +
			`"publishedAtUnixMs":"1764400000000"}]}`},
			Rejects: []string{`{"announcements":[{"priority":"high"}]}`, `{"announcements":[{"title":5}]}`}},
	}
}

func agreementCases() []Case {
	return []Case{
		{Name: "GetRegistrationAgreementRequest/empty", Message: &pb.GetRegistrationAgreementRequest{},
			Accepts: []string{`{}`}, Rejects: []string{`{"agreementVersion":1}`}},
		{Name: "GetRegistrationAgreementResponse/empty", Message: &pb.GetRegistrationAgreementResponse{},
			Accepts: []string{`{"agreementVersion":0,"documentKey":""}`}},
		{Name: "GetRegistrationAgreementResponse/full", Message: &pb.GetRegistrationAgreementResponse{
			AgreementVersion: 1, DocumentKey: "loc.agreement.v1.body",
		}, Accepts: []string{`{"agreement_version":1,"document_key":"loc.agreement.v1.body"}`,
			`{"agreementVersion":"1","documentKey":"loc.agreement.v1.body"}`},
			Rejects: []string{`{"agreementVersion":"v1"}`, `{"agreementVersion":-1}`, `{"documentKey":5}`}},
	}
}
