package calc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

// call is the state of one request: its Env, seed and overrides.
type call struct {
	srv       *Server
	requestID string
	env       *Env
	base      *Env
	seed      uint64
	overrides []*pb.ParamOverride
}

type withCtx interface{ GetCtx() *pb.CalcContext }

// begin picks the Env (base or overlay), checks expect_config_hash and fixes
// the seed.
func (c *call) begin(req proto.Message) error {
	base, err := c.srv.envs.Base()
	if err != nil {
		return internalErr("configuration unavailable: " + err.Error())
	}
	c.base, c.env = base, base
	var ctx *pb.CalcContext
	if wc, ok := req.(withCtx); ok {
		ctx = wc.GetCtx()
	}
	if ctx == nil {
		return nil
	}
	if want := ctx.GetExpectConfigHash(); want != "" && want != base.Identity.ConfigHash {
		return invalid("snapshot hash differs from expect_config_hash", "ctx.expect_config_hash")
	}
	c.seed = ctx.GetSeed()
	if c.seed == 0 {
		c.seed = c.srv.chooseSeed()
	}
	if len(ctx.GetOverrides()) > 0 {
		ovs := make([]Override, len(ctx.GetOverrides()))
		for i, o := range ctx.GetOverrides() {
			ovs[i] = Override{Key: o.GetKey(), Value: o.GetValue()}
		}
		env, err := c.srv.envs.Overlay(ovs)
		if err != nil {
			return err
		}
		c.env = env
		c.overrides = ctx.GetOverrides()
	}
	return nil
}

// chooseSeed picks a seed for ctx.seed = 0 (splitmix64 of time and a counter).
func (s *Server) chooseSeed() uint64 {
	z := uint64(s.clock.Now().UnixNano()) + s.seedSeq.Add(1)*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	if z ^= z >> 31; z == 0 {
		z = 1
	}
	return z
}

// ready returns the Env for a calculation, failing when the configuration
// did not load.
func (c *call) ready() (*Env, error) {
	if c.env == nil {
		return nil, internalErr("configuration unavailable")
	}
	if c.env.LoadErr != nil {
		return nil, internalErr("configuration failed validation; see GetConfigStatus: " + c.env.LoadErr.Error())
	}
	return c.env, nil
}

func (c *call) configHash() string {
	if c.base == nil {
		return ""
	}
	return c.base.Identity.ConfigHash
}

// RNGVersion is the platform/rng algorithm and version.
func RNGVersion() string { return fmt.Sprintf("%s/v%d", rng.Algorithm, rng.AlgorithmVersion) }

// meta builds the CalcMeta of this request (gm_calc_types.proto CalcMeta).
func (c *call) meta() *pb.CalcMeta {
	m := &pb.CalcMeta{Seed: c.seed, RngVersion: RNGVersion(), RequestId: c.requestID, OverridesApplied: c.overrides}
	if c.base == nil {
		return m
	}
	id := c.base.Identity
	m.ConfigVersion, m.ConfigHash, m.ValidationId = id.ConfigVersion, id.ConfigHash, id.ValidationID
	env := c.env
	if env == nil {
		env = c.base
	}
	var parts []string
	for _, p := range bind.Packages() {
		if env.Bundle.Err(p) != nil {
			continue
		}
		v := env.Bundle.FormulaVersion(p)
		m.Components = append(m.Components, &pb.ComponentVersion{Name: string(p), Version: v})
		parts = append(parts, string(p)+"="+v)
	}
	m.FormulaVersion = formulaVersion(parts)
	return m
}

// formulaVersion summarizes the component versions: "fv-" and the first 12
// hex digits of their SHA-256; "none" when no package is bound.
func formulaVersion(parts []string) string {
	if len(parts) == 0 {
		return "none"
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, ";")))
	return "fv-" + hex.EncodeToString(sum[:])[:12]
}

// stamp sets the response's meta field.
func (c *call) stamp(resp proto.Message) {
	r := resp.ProtoReflect()
	fd := r.Descriptor().Fields().ByName("meta")
	if fd == nil || fd.Kind() != protoreflect.MessageKind {
		return
	}
	r.Set(fd, protoreflect.ValueOfMessage(c.meta().ProtoReflect()))
}
