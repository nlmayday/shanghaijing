package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
)

// DetailRowsForTest is one stat's rows of the attribute detail view.
func DetailRowsForTest(id attr.StatID, v attr.StatValue, d attrs.Detail) []*pb.AttributeSource {
	return detailRows(id, v, d)
}
