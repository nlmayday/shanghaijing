package protogolden

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// errorReplyCases gives the empty reply, a reply with every field, and one
// reply per non-zero ErrorCode value, so the client's error-code table is
// checked against every name and number.
func errorReplyCases() []Case {
	out := []Case{
		{Name: "ErrorReply/empty", Message: &pb.ErrorReply{},
			Accepts: []string{`{"code":"ERROR_CODE_UNSPECIFIED","fieldPaths":[]}`, `{"code":0,"detail":null}`},
			Rejects: []string{`{"code":"AUTH_INVALID_CREDENTIALS"}`, `{"fieldPaths":"name"}`, `{"fieldPaths":[1]}`}},
		{Name: "ErrorReply/full", Message: &pb.ErrorReply{
			Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN, Detail: "name taken",
			FieldPaths: []string{"name", "appearance.preset_id"},
		}, Accepts: []string{
			`{"code":2044,"detail":"name taken","field_paths":["name","appearance.preset_id"]}`,
		}},
		{Name: "ErrorReply/unknown-code-number", Message: &pb.ErrorReply{Code: pb.ErrorCode(99999)}},
	}
	values := pb.ErrorCode(0).Descriptor().Values()
	for i := 0; i < values.Len(); i++ {
		v := values.Get(i)
		if v.Number() == 0 {
			continue
		}
		out = append(out, Case{
			Name:    "ErrorReply/code/" + string(v.Name()),
			Message: &pb.ErrorReply{Code: pb.ErrorCode(v.Number())},
		})
	}
	return out
}
