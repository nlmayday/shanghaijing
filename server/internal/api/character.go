package api

import (
	"net/http"
	"strconv"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// summary renders a character card (account.proto CharacterSummary). No
// composite score is ever included (15§3.2).
func summary(c account.Character, realmNode int, online bool) *pb.CharacterSummary {
	out := &pb.CharacterSummary{
		CharacterId: strconv.FormatInt(c.ID, 10),
		Name:        c.DisplayName,
		ClassId:     c.ClassID,
		RealmNode:   uint32(realmNode),
		LastMapId:   c.LastMapID,
		Appearance:  &pb.CharacterAppearance{PresetId: c.Appearance["preset_id"]},
		Online:      online,
	}
	if c.LastLoginAt != nil {
		out.LastLoginUnixMs = c.LastLoginAt.UnixMilli()
	}
	return out
}

func (s *AccountServer) principal(r *http.Request) (account.Principal, error) {
	return s.backend.Authenticate(r.Context(), bearer(r))
}

func (s *AccountServer) listCharacters(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.ListCharactersRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	roster, err := s.backend.ListCharacters(r.Context(), p)
	if err != nil {
		return nil, err
	}
	out := &pb.ListCharactersResponse{SlotCount: uint32(roster.SlotCount), OpenClassIds: roster.OpenClasses}
	for _, v := range roster.Characters {
		out.Characters = append(out.Characters, summary(v.Character, v.RealmNode, v.Online))
	}
	return out, nil
}

func (s *AccountServer) selectCharacter(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.SelectCharacterRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(req.GetCharacterId(), 10, 64)
	if err != nil || id <= 0 {
		return nil, &account.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Field: "character_id", Detail: "malformed id"}
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	tk, err := s.backend.SelectCharacter(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	return &pb.SelectCharacterResponse{ConnectionTicket: tk.Ticket, TicketExpiresAtUnixMs: tk.ExpiresAtMs}, nil
}

func (s *AccountServer) createCharacter(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.CreateCharacterRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	c, err := s.backend.CreateCharacter(r.Context(), p, account.CreateCharacterInput{
		RequestID: req.GetRequestId(), Name: req.GetName(), ClassID: req.GetClassId(),
		PresetID: req.GetAppearance().GetPresetId(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.CreateCharacterResponse{Character: summary(c, s.backend.InitialRealmNode(), false)}, nil
}
