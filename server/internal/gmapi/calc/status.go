package calc

import (
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// CheckInfo describes one configuration check for GetConfigStatus.
type CheckInfo struct {
	ID string
	// Domains the check reads; empty when unknown.
	Domains []string
	// Executed: the loader runs this check, so no issue means PASS.
	Executed bool
}

// checkCount is CFG-CHK-001～026 (06_data/04 §13).
const checkCount = 26

// DefaultChecks lists CFG-CHK-001～026 plus the schema check. The loader
// itself runs SCHEMA, CFG-CHK-001 (uniqueness, parameter references),
// CFG-CHK-013 (snapshot identity) and CFG-CHK-016 (param-only tables); the
// rest come with the validator registry of P0-D06/P0-D07 and show DEFERRED
// until then.
func DefaultChecks() []CheckInfo {
	out := make([]CheckInfo, 0, checkCount+1)
	for i := 1; i <= checkCount; i++ {
		id := fmt.Sprintf("CFG-CHK-%03d", i)
		out = append(out, CheckInfo{ID: id, Executed: id == schema.CheckUnique || id == schema.CheckParamOnly || id == "CFG-CHK-013"})
	}
	return append(out, CheckInfo{ID: schema.CheckSchema, Executed: true})
}

func (s *Server) getConfigStatus(c *call, _ *pb.GetConfigStatusRequest) (proto.Message, error) {
	env := c.base
	resp := &pb.GetConfigStatusResponse{LoadedAtUnixMs: env.LoadedAt.UnixMilli()}
	domains := domainStats(env)
	resp.Domains = domains
	hasData := map[string]bool{}
	anyData := false
	for _, d := range domains {
		if d.GetHasData() {
			hasData[d.GetDomainId()] = true
			anyData = true
		}
	}
	byCheck := map[string][]schema.Issue{}
	for _, is := range env.Issues {
		byCheck[is.Check] = append(byCheck[is.Check], is)
	}
	listed := map[string]bool{}
	for _, ci := range s.checks {
		listed[ci.ID] = true
		resp.Checks = append(resp.Checks, checkState(ci, byCheck[ci.ID], hasData, anyData))
	}
	for _, id := range sortedKeys(byCheck) { // issues of checks outside the catalogue
		if !listed[id] {
			resp.Checks = append(resp.Checks, checkState(CheckInfo{ID: id, Executed: true}, byCheck[id], hasData, anyData))
		}
	}
	return resp, nil
}

func checkState(ci CheckInfo, issues []schema.Issue, hasData map[string]bool, anyData bool) *pb.ConfigCheck {
	cc := &pb.ConfigCheck{CheckId: ci.ID, DomainIds: ci.Domains, ErrorCount: int32(len(issues))}
	switch {
	case len(issues) > 0:
		cc.State = pb.CheckState_CHECK_STATE_FAIL
		lines := make([]string, 0, 3)
		for i, is := range issues {
			if i == 3 {
				lines = append(lines, fmt.Sprintf("… %d more", len(issues)-3))
				break
			}
			lines = append(lines, is.String())
		}
		cc.Detail = strings.Join(lines, "\n")
	case !anyData || (len(ci.Domains) > 0 && !anyDomain(ci.Domains, hasData)):
		cc.State = pb.CheckState_CHECK_STATE_NO_DATA
	case ci.Executed:
		cc.State = pb.CheckState_CHECK_STATE_PASS
	default:
		cc.State = pb.CheckState_CHECK_STATE_DEFERRED
	}
	return cc
}

func anyDomain(ds []string, has map[string]bool) bool {
	for _, d := range ds {
		if has[d] {
			return true
		}
	}
	return false
}

// domainStats counts tables and drafts per configuration domain.
func domainStats(env *Env) []*pb.ConfigDomain {
	stats := map[string]*pb.ConfigDomain{}
	for _, d := range env.Domains {
		stats[d] = &pb.ConfigDomain{DomainId: d}
	}
	if env.Snapshot != nil {
		for _, t := range env.Snapshot.Tables() {
			d := domainOf(t)
			st, ok := stats[d]
			if !ok {
				st = &pb.ConfigDomain{DomainId: d}
				stats[d] = st
			}
			st.HasData = true
			st.TableCount++
			for _, r := range env.Snapshot.Rows(t) {
				if r["status"] == "draft" {
					st.DraftObjectCount++
				}
			}
		}
	}
	out := make([]*pb.ConfigDomain, 0, len(stats))
	for _, d := range sortedKeys(stats) {
		out = append(out, stats[d])
	}
	return out
}

func domainOf(table string) string {
	d, _, _ := strings.Cut(table, "/")
	return d
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
