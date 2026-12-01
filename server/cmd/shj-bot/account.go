package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// httpTimeout bounds one account request (engineering value; the server's
// own request timeout is net.request_timeout_ms).
const httpTimeout = 15 * time.Second

// apiError is an account request refused with an ErrorReply.
type apiError struct {
	Status int
	Code   pb.ErrorCode
	Detail string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Detail)
}

// errCode is err's ErrorCode, UNSPECIFIED when err is not an apiError.
func errCode(err error) pb.ErrorCode {
	if e, ok := err.(*apiError); ok {
		return e.Code
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// accountClient calls AccountService over protojson POST, as the web client
// does (api.AccountRoutePrefix, DEC-2026-115).
type accountClient struct {
	base   string // e.g. http://host:18020
	http   *http.Client
	device string
	build  string
}

func newAccountClient(base, device, build string) *accountClient {
	return &accountClient{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: httpTimeout}, device: device, build: build}
}

func (c *accountClient) call(ctx context.Context, method, token string, in, out proto.Message) error {
	body, err := protojson.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/shj.v1.AccountService/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.base)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%s: read: %w", method, err)
	}
	if resp.StatusCode != http.StatusOK {
		var reply pb.ErrorReply
		if err := protojson.Unmarshal(raw, &reply); err != nil {
			return &apiError{Status: resp.StatusCode, Detail: method + ": non-ErrorReply body"}
		}
		return &apiError{Status: resp.StatusCode, Code: reply.GetCode(), Detail: method + ": " + reply.GetDetail()}
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: decode: %w", method, err)
	}
	return nil
}

func (c *accountClient) register(ctx context.Context, requestID, name, password string) error {
	return c.call(ctx, "Register", "", &pb.RegisterRequest{RequestId: requestID, AccountName: name, Password: password,
		DeviceId: c.device, ClientBuild: c.build}, &pb.RegisterResponse{})
}

// login returns a session token; a takeover is confirmed at once (a bot
// replaces its own previous session, P1-B10).
func (c *accountClient) login(ctx context.Context, name, password string) (string, error) {
	var out pb.LoginResponse
	if err := c.call(ctx, "Login", "", &pb.LoginRequest{AccountName: name, Password: password, DeviceId: c.device, ClientBuild: c.build}, &out); err != nil {
		return "", err
	}
	if out.GetOutcome() == pb.LoginOutcome_LOGIN_OUTCOME_TAKEOVER_REQUIRED {
		var t pb.ConfirmTakeoverResponse
		if err := c.call(ctx, "ConfirmTakeover", "", &pb.ConfirmTakeoverRequest{TakeoverToken: out.GetTakeoverToken(), Confirm: true}, &t); err != nil {
			return "", err
		}
		return t.GetSessionToken(), nil
	}
	return out.GetSessionToken(), nil
}

func (c *accountClient) listCharacters(ctx context.Context, token string) (*pb.ListCharactersResponse, error) {
	var out pb.ListCharactersResponse
	return &out, c.call(ctx, "ListCharacters", token, &pb.ListCharactersRequest{}, &out)
}

func (c *accountClient) createCharacter(ctx context.Context, token, requestID, name, classID string) (*pb.CharacterSummary, error) {
	var out pb.CreateCharacterResponse
	err := c.call(ctx, "CreateCharacter", token, &pb.CreateCharacterRequest{RequestId: requestID, Name: name, ClassId: classID,
		Appearance: &pb.CharacterAppearance{PresetId: defaultAppearancePreset}}, &out)
	return out.GetCharacter(), err
}

func (c *accountClient) selectCharacter(ctx context.Context, token, characterID string) (*pb.SelectCharacterResponse, error) {
	var out pb.SelectCharacterResponse
	return &out, c.call(ctx, "SelectCharacter", token, &pb.SelectCharacterRequest{CharacterId: characterID}, &out)
}

// defaultAppearancePreset is the preset the client's create page submits
// (web/src/app/panels/roster/roster-data.ts DEFAULT_APPEARANCE_PRESET).
const defaultAppearancePreset = "default"
