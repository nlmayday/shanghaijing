package protogolden

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

var update = flag.Bool("update", false, "rewrite proto/shj/v1/testdata/account_golden.json")

const goldenFile = "../../../../proto/shj/v1/testdata/account_golden.json"

const updateHint = "协议改动使金样例变化（DEC-2026-118①）。确认改动符合演进规则后更新：\n" +
	"  go -C server test ./internal/gen/protogolden -run TestAccountGolden -update\n" +
	"再跑 pnpm -C web test；枚举变了还要执行 node web/scripts/gen-proto-enums.ts"

func TestAccountGolden(t *testing.T) {
	got, err := Build()
	if err != nil {
		t.Fatalf("build golden: %v", err)
	}
	if *update {
		if err := os.WriteFile(goldenFile, got, 0o644); err != nil {
			t.Fatalf("write %s: %v", goldenFile, err)
		}
		return
	}
	want, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatalf("read %s: %v\n%s", goldenFile, err, updateHint)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s 与重新生成的结果不一致。\n%s", goldenFile, updateHint)
	}
}

// accountMessages are the wire messages the web account client handles.
var accountMessages = []proto.Message{
	&pb.RegisterRequest{}, &pb.RegisterResponse{},
	&pb.LoginRequest{}, &pb.LoginResponse{},
	&pb.LogoutRequest{}, &pb.LogoutResponse{},
	&pb.ListCharactersRequest{}, &pb.ListCharactersResponse{},
	&pb.CreateCharacterRequest{}, &pb.CreateCharacterResponse{},
	&pb.SelectCharacterRequest{}, &pb.SelectCharacterResponse{},
	&pb.ConfirmTakeoverRequest{}, &pb.ConfirmTakeoverResponse{},
	&pb.ListCharacterLifecyclesRequest{}, &pb.ListCharacterLifecyclesResponse{},
	&pb.GetCharacterDeleteViewRequest{}, &pb.GetCharacterDeleteViewResponse{},
	&pb.ReverifyIdentityRequest{}, &pb.ReverifyIdentityResponse{},
	&pb.DeleteCharacterRequest{}, &pb.DeleteCharacterResponse{},
	&pb.RestoreCharacterRequest{}, &pb.RestoreCharacterResponse{},
	&pb.ListServersRequest{}, &pb.ListServersResponse{},
	&pb.ListAnnouncementsRequest{}, &pb.ListAnnouncementsResponse{},
	&pb.GetRegistrationAgreementRequest{}, &pb.GetRegistrationAgreementResponse{},
	&pb.ErrorReply{},
}

func byType(cases []Case) map[protoreflect.FullName][]Case {
	out := map[protoreflect.FullName][]Case{}
	for _, c := range cases {
		n := c.Message.ProtoReflect().Descriptor().FullName()
		out[n] = append(out[n], c)
	}
	return out
}

// Every account message has an empty sample and a sample with every field set.
func TestCoverageEmptyAndFull(t *testing.T) {
	cases := byType(Cases())
	for _, m := range accountMessages {
		md := m.ProtoReflect().Descriptor()
		var empty, full bool
		for _, c := range cases[md.FullName()] {
			r := c.Message.ProtoReflect()
			set := 0
			for i := 0; i < md.Fields().Len(); i++ {
				if r.Has(md.Fields().Get(i)) {
					set++
				}
			}
			empty = empty || set == 0
			full = full || set == md.Fields().Len()
		}
		if !empty || !full {
			t.Errorf("%s: empty sample %v, all-fields sample %v", md.FullName(), empty, full)
		}
	}
}

// Every value of every enum the account messages use appears in some sample.
func TestCoverageEnumValues(t *testing.T) {
	seen := map[protoreflect.FullName]map[protoreflect.EnumNumber]bool{}
	for _, c := range Cases() {
		collectEnums(c.Message.ProtoReflect(), seen)
	}
	for _, ed := range []protoreflect.EnumDescriptor{
		pb.ErrorCode(0).Descriptor(), pb.LoginOutcome(0).Descriptor(), pb.RealNameCheck(0).Descriptor(),
		pb.CharacterLifecycleState(0).Descriptor(), pb.RestoreBlockReason(0).Descriptor(),
		pb.DeleteBlockReason(0).Descriptor(), pb.DeleteNotice(0).Descriptor(), pb.ReverifyPurpose(0).Descriptor(),
		pb.ServerStatus(0).Descriptor(),
	} {
		for i := 0; i < ed.Values().Len(); i++ {
			v := ed.Values().Get(i)
			// Zero values are omitted by protojson; the empty samples cover them.
			if v.Number() != 0 && !seen[ed.FullName()][v.Number()] {
				t.Errorf("%s.%s has no sample", ed.FullName(), v.Name())
			}
		}
	}
}

func collectEnums(m protoreflect.Message, seen map[protoreflect.FullName]map[protoreflect.EnumNumber]bool) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.Kind() == protoreflect.EnumKind && !fd.IsList():
			markEnum(seen, fd.Enum().FullName(), v.Enum())
		case fd.Kind() == protoreflect.EnumKind && fd.IsList():
			for i := 0; i < v.List().Len(); i++ {
				markEnum(seen, fd.Enum().FullName(), v.List().Get(i).Enum())
			}
		case fd.Kind() == protoreflect.MessageKind && fd.IsList():
			for i := 0; i < v.List().Len(); i++ {
				collectEnums(v.List().Get(i).Message(), seen)
			}
		case fd.Kind() == protoreflect.MessageKind:
			collectEnums(v.Message(), seen)
		}
		return true
	})
}

// Some sample carries an int64 beyond 2^53, so a client that parses int64 as a
// JSON number would lose precision and fail the comparison.
func TestCoverageLargeInt64(t *testing.T) {
	for _, c := range Cases() {
		if r, ok := c.Message.(*pb.LoginResponse); ok && r.GetSessionExpiresAtUnixMs() > 1<<53 {
			return
		}
	}
	t.Error("no LoginResponse sample with session_expires_at_unix_ms above 2^53")
}

// Accepted alternative inputs decode to the same message as the canonical
// JSON; rejected inputs fail to decode.
func TestAcceptsAndRejects(t *testing.T) {
	n := 0
	for _, c := range Cases() {
		for _, in := range c.Accepts {
			n++
			got := c.Message.ProtoReflect().New().Interface()
			if err := protojson.Unmarshal([]byte(in), got); err != nil {
				t.Errorf("%s: accept %s: %v", c.Name, in, err)
				continue
			}
			if !proto.Equal(got, c.Message) {
				t.Errorf("%s: accept %s decoded to %v, want %v", c.Name, in, got, c.Message)
			}
		}
		for _, in := range c.Rejects {
			n++
			if err := protojson.Unmarshal([]byte(in), c.Message.ProtoReflect().New().Interface()); err == nil {
				t.Errorf("%s: reject %s was accepted", c.Name, in)
			}
		}
	}
	if n == 0 {
		t.Error("no accept or reject inputs")
	}
}

// The golden file is valid JSON whose case names are unique.
func TestGoldenShape(t *testing.T) {
	raw, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Name string          `json:"name"`
			Type string          `json:"type"`
			JSON json.RawMessage `json:"json"`
		} `json:"cases"`
		Enums map[string][]struct {
			Name   string `json:"name"`
			Number int32  `json:"number"`
		} `json:"enums"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("golden is not JSON: %v", err)
	}
	if len(doc.Cases) != len(Cases()) {
		t.Fatalf("golden has %d cases, want %d", len(doc.Cases), len(Cases()))
	}
	names := map[string]bool{}
	for _, c := range doc.Cases {
		if names[c.Name] {
			t.Errorf("duplicate case name %s", c.Name)
		}
		names[c.Name] = true
	}
	if got := len(doc.Enums["shj.v1.ErrorCode"]); got != pb.ErrorCode(0).Descriptor().Values().Len() {
		t.Errorf("enums.shj.v1.ErrorCode has %d values, want all", got)
	}
}

func markEnum(seen map[protoreflect.FullName]map[protoreflect.EnumNumber]bool, n protoreflect.FullName, v protoreflect.EnumNumber) {
	if seen[n] == nil {
		seen[n] = map[protoreflect.EnumNumber]bool{}
	}
	seen[n][v] = true
}
