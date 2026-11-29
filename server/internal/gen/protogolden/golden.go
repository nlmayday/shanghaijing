package protogolden

import (
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Case is one golden sample: a message, the alternative JSON inputs protojson
// also accepts for it (each decodes to the same message), and inputs it must
// reject.
type Case struct {
	Name    string
	Message proto.Message
	Accepts []string
	Rejects []string
}

const goldenNote = "由 server/internal/gen/protogolden 生成，不手改（DEC-2026-118①）。" +
	"json 是 Go protojson.Marshal 的输出；accepts 是 protojson 也接受、解码结果与 json 相同的写法；" +
	"rejects 是 protojson 拒绝的输入。enums 列出账号消息用到的枚举。"

type goldenCase struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	JSON    json.RawMessage   `json:"json"`
	Accepts []json.RawMessage `json:"accepts,omitempty"`
	Rejects []json.RawMessage `json:"rejects,omitempty"`
}

type enumValue struct {
	Name   string `json:"name"`
	Number int32  `json:"number"`
}

type goldenDoc struct {
	Note  string                 `json:"note"`
	Enums map[string][]enumValue `json:"enums"`
	Cases []goldenCase           `json:"cases"`
}

// goldenEnums are the enums whose name/number tables the web client keeps.
var goldenEnums = []protoreflect.EnumDescriptor{
	pb.ErrorCode(0).Descriptor(),
	pb.LoginOutcome(0).Descriptor(),
	pb.RealNameCheck(0).Descriptor(),
}

// Build renders the golden document. protojson output whitespace is
// deliberately unstable, so every sample is re-encoded through encoding/json,
// which makes the file byte-for-byte reproducible.
func Build() ([]byte, error) {
	doc := goldenDoc{Note: goldenNote, Enums: map[string][]enumValue{}}
	for _, ed := range goldenEnums {
		values := ed.Values()
		list := make([]enumValue, 0, values.Len())
		for i := 0; i < values.Len(); i++ {
			v := values.Get(i)
			list = append(list, enumValue{Name: string(v.Name()), Number: int32(v.Number())})
		}
		doc.Enums[string(ed.FullName())] = list
	}
	for _, c := range Cases() {
		gc, err := renderCase(c)
		if err != nil {
			return nil, err
		}
		doc.Cases = append(doc.Cases, gc)
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode golden: %w", err)
	}
	return append(out, '\n'), nil
}

func renderCase(c Case) (goldenCase, error) {
	raw, err := protojson.Marshal(c.Message)
	if err != nil {
		return goldenCase{}, fmt.Errorf("%s: protojson: %w", c.Name, err)
	}
	gc := goldenCase{
		Name: c.Name,
		Type: string(c.Message.ProtoReflect().Descriptor().FullName()),
		JSON: raw,
	}
	if gc.Accepts, err = rawList(c.Name, c.Accepts); err != nil {
		return goldenCase{}, err
	}
	if gc.Rejects, err = rawList(c.Name, c.Rejects); err != nil {
		return goldenCase{}, err
	}
	return gc, nil
}

func rawList(name string, inputs []string) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(inputs))
	for _, in := range inputs {
		if !json.Valid([]byte(in)) {
			return nil, fmt.Errorf("%s: input is not JSON: %s", name, in)
		}
		out = append(out, json.RawMessage(in))
	}
	return out, nil
}
