package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07i (总指挥 2026-12-26: 做轻，不做服务端已读状态): ItemInstanceView
// gains only the acquired time in Unix ms; the client marks “new” itself.
// Append-only: one new field, nothing renumbered.
func TestP2S07iKeyFields(t *testing.T) {
	d := findMessage(t, "ItemInstanceView")
	if d == nil {
		return
	}
	f := d.Fields().ByNumber(34)
	if f == nil || f.Name() != "acquired_at_unix_ms" || f.Kind() != protoreflect.Int64Kind || f.IsList() {
		t.Errorf("ItemInstanceView field 34 = %v, want acquired_at_unix_ms int64", f)
	}
	if n := d.Fields().Len(); n != 34 {
		t.Errorf("ItemInstanceView has %d fields, want 34 (S07i adds only one)", n)
	}
}
