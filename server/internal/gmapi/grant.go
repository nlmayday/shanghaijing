package gmapi

import (
	"context"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Engineering bounds of one GrantTestItems call (abuse guards, not gameplay
// values): entries per call and ID text length.
const (
	maxGrantEntries   = 64
	maxGrantRequestID = 128
)

// ItemGranter runs a GM test grant (P2-S06) through the asset kernel's
// formal command (domain/gmgrant). It is declared here, at the user, and
// implemented by the game server assembly. Errors carry a port error code
// (port.CodeOf): the asset result's code when the grant was refused.
type ItemGranter interface {
	GrantTestItems(ctx context.Context, by port.GMCaller, req *pb.GrantTestItemsRequest) (*pb.GrantTestItemsResponse, error)
}

// checkGrant checks the request's shape; the rules (test account, templates,
// slots, generation) are the asset command's.
func checkGrant(r *pb.GrantTestItemsRequest) (string, error) {
	id, err := strconv.ParseInt(r.GetCharacterId(), 10, 64)
	if err != nil || id <= 0 {
		return "-", invalid("character_id is required")
	}
	t := "character:" + r.GetCharacterId()
	n := len(r.GetStacks()) + len(r.GetEquipment()) + len(r.GetCurrencies())
	switch {
	case r.GetRequestId() == "" || len(r.GetRequestId()) > maxGrantRequestID:
		return t, invalid("request_id is required, at most %d characters", maxGrantRequestID)
	case r.GetCultivation() < 0:
		return t, invalid("cultivation must not be negative")
	case (n == 0 && r.GetCultivation() == 0) || n > maxGrantEntries:
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE,
			"1..%d stacks, equipment and currencies per call, or cultivation", maxGrantEntries)
	}
	for _, c := range r.GetCurrencies() {
		if !idText(c.GetCurrencyId()) || c.GetAmount() <= 0 {
			return t, invalid("every currency line needs a currency_id and a positive amount")
		}
	}
	for _, s := range r.GetStacks() {
		if !idText(s.GetTemplateId()) || s.GetAmount() <= 0 {
			return t, invalid("every stack needs a template_id and a positive amount")
		}
	}
	for _, e := range r.GetEquipment() {
		if !idText(e.GetTemplateId()) || !idText(e.GetQualityId()) {
			return t, invalid("every equipment entry needs a template_id and a quality_id")
		}
	}
	return t, nil
}
