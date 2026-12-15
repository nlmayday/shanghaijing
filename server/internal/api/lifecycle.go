package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Character deletion and restore over HTTP (P2-B16; account.proto
// ListCharacterLifecycles … RestoreCharacter). The routes exist when the
// backend implements LifecycleBackend (account.Service does).

// LifecycleBackend is what the deletion routes need from the account
// service.
type LifecycleBackend interface {
	ListCharacterLifecycles(ctx context.Context, p account.Principal) ([]account.LifecycleView, error)
	GetDeleteView(ctx context.Context, p account.Principal, characterID int64) (account.DeleteView, error)
	ReverifyIdentity(ctx context.Context, p account.Principal, in account.ReverifyInput) (account.IssuedReverify, error)
	DeleteCharacter(ctx context.Context, p account.Principal, in account.DeleteInput) (account.LifecycleView, error)
	RestoreCharacter(ctx context.Context, p account.Principal, in account.RestoreInput) (account.LifecycleView, account.CharacterView, error)
}

func (s *AccountServer) addLifecycleRoutes() {
	lb, ok := s.backend.(LifecycleBackend)
	if !ok {
		return
	}
	s.lifecycle = lb
	s.methods["ListCharacterLifecycles"] = s.listLifecycles
	s.methods["GetCharacterDeleteView"] = s.deleteView
	s.methods["ReverifyIdentity"] = s.reverify
	s.methods["DeleteCharacter"] = s.deleteCharacter
	s.methods["RestoreCharacter"] = s.restoreCharacter
}

func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

var lifecycleStates = map[string]pb.CharacterLifecycleState{
	account.LifecycleActive:        pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_ACTIVE,
	account.LifecyclePendingDelete: pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_PENDING_DELETE,
}

func lifecycleMsg(l account.LifecycleView) *pb.CharacterLifecycle {
	out := &pb.CharacterLifecycle{CharacterId: strconv.FormatInt(l.CharacterID, 10), State: lifecycleStates[l.State],
		PurgeAtUnixMs: unixMs(l.PurgeAt), DeletedAtUnixMs: unixMs(l.DeletedAt)}
	if l.NoSlot {
		out.RestoreBlock = pb.RestoreBlockReason_RESTORE_BLOCK_REASON_NO_SLOT
	}
	return out
}

var deleteBlocks = map[string]pb.DeleteBlockReason{
	account.BlockOnline: pb.DeleteBlockReason_DELETE_BLOCK_REASON_ONLINE,
	account.BlockQuota:  pb.DeleteBlockReason_DELETE_BLOCK_REASON_QUOTA,
}

// characterID parses a character id field.
func characterID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, &account.Error{Code: pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, Field: "character_id", Detail: "malformed id"}
	}
	return id, nil
}

func (s *AccountServer) listLifecycles(r *http.Request, body []byte) (proto.Message, error) {
	if err := decode(body, &pb.ListCharacterLifecyclesRequest{}); err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	ls, err := s.lifecycle.ListCharacterLifecycles(r.Context(), p)
	if err != nil {
		return nil, err
	}
	out := &pb.ListCharacterLifecyclesResponse{}
	for _, l := range ls {
		out.Lifecycles = append(out.Lifecycles, lifecycleMsg(l))
	}
	return out, nil
}

func (s *AccountServer) deleteView(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.GetCharacterDeleteViewRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := characterID(req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	v, err := s.lifecycle.GetDeleteView(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	out := &pb.CharacterDeleteView{CharacterId: strconv.FormatInt(v.CharacterID, 10), Name: v.Name,
		RecycleDays: uint32(v.RecycleDays), Quota: &pb.DeleteQuota{Used: uint32(v.Quota.Used), Limit: uint32(v.Quota.Limit),
			WindowDays: uint32(v.Quota.WindowDays), NextAvailableAtUnixMs: unixMs(v.Quota.NextAvailableAt)}}
	for _, b := range v.Blocks {
		out.Blocks = append(out.Blocks, deleteBlocks[b])
	}
	return &pb.GetCharacterDeleteViewResponse{View: out}, nil
}

func (s *AccountServer) reverify(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.ReverifyIdentityRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := characterID(req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	purpose := ""
	if req.GetPurpose() == pb.ReverifyPurpose_REVERIFY_PURPOSE_DELETE_CHARACTER {
		purpose = account.ReverifyPurposeDelete
	}
	tk, err := s.lifecycle.ReverifyIdentity(r.Context(), p, account.ReverifyInput{RequestID: req.GetRequestId(),
		Password: req.GetPassword(), Purpose: purpose, CharacterID: id, DeviceID: req.GetDeviceId(), RemoteIP: s.ip(r)})
	if err != nil {
		return nil, err
	}
	return &pb.ReverifyIdentityResponse{ReverifyToken: tk.Token, ExpiresAtUnixMs: tk.ExpiresAtMs}, nil
}

func (s *AccountServer) deleteCharacter(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.DeleteCharacterRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := characterID(req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	l, err := s.lifecycle.DeleteCharacter(r.Context(), p, account.DeleteInput{RequestID: req.GetRequestId(), CharacterID: id,
		ConfirmName: req.GetConfirmName(), ReverifyToken: req.GetReverifyToken()})
	if err != nil {
		return nil, err
	}
	return &pb.DeleteCharacterResponse{Lifecycle: lifecycleMsg(l)}, nil
}

func (s *AccountServer) restoreCharacter(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.RestoreCharacterRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := characterID(req.GetCharacterId())
	if err != nil {
		return nil, err
	}
	p, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	l, v, err := s.lifecycle.RestoreCharacter(r.Context(), p, account.RestoreInput{RequestID: req.GetRequestId(), CharacterID: id})
	if err != nil {
		return nil, err
	}
	return &pb.RestoreCharacterResponse{Lifecycle: lifecycleMsg(l), Character: summary(v.Character, v.RealmNode, v.Online)}, nil
}
