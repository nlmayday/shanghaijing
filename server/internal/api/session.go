package api

import (
	"net/http"
	"strings"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// bearer returns the session token of the Authorization header
// ("Bearer <token>"), or "" when there is none. Tokens never travel in the
// body (account.proto).
func bearer(r *http.Request) string {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

// logout ends the session in the Authorization header; an already invalid
// token still succeeds (account.proto LogoutResponse).
func (s *AccountServer) logout(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.LogoutRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	if err := s.backend.Logout(r.Context(), bearer(r)); err != nil {
		return nil, err
	}
	return &pb.LogoutResponse{}, nil
}
