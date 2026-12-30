package gmapi

import (
	"net/http"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// GM sets base stats only (总指挥 2026-12-30): the derived ATK_AVG is
// refused, and the refusal says to give ATK_MIN and ATK_MAX the same value;
// any unknown stat's refusal lists the base stats that can be set.
func TestSetAttributesRefusalNamesTheBaseStats(t *testing.T) {
	for _, c := range []struct{ stat, want string }{
		{"ATK_AVG", "ATK_MIN"},
		{"ATK_AVG", "derived"},
		{"LUCK", "ATK_MAX"},
		{"LUCK", "HP_MAX"},
	} {
		f := newFixture(t)
		rec := f.call("SetAttributes", charTarget+`,"overrides":[{"statId":"`+c.stat+`","value":"1"}]}`)
		var er pb.ErrorReply
		if err := protojson.Unmarshal(rec.Body.Bytes(), &er); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusBadRequest || er.GetCode() != pb.ErrorCode_ERROR_CODE_GM_STAT_UNKNOWN ||
			!strings.Contains(er.GetDetail(), c.want) {
			t.Errorf("%s: status %d code %s detail %q, want it to mention %s", c.stat, rec.Code, er.GetCode(), er.GetDetail(), c.want)
		}
	}
}
