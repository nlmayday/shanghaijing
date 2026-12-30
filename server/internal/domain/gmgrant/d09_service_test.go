package gmgrant

import (
	"context"
	"testing"
)

// P2-D09: a grant with cultivation also asks the world to reread the
// progress of a character in a map (as a realm node set does); a grant
// without cultivation does not.
func TestServiceGrantCultivationRefreshesProgress(t *testing.T) {
	f := newSvcFx(t, success)
	var progress []int64
	f.svc.d.RefreshProgress = func(c int64) (bool, error) { progress = append(progress, c); return true, nil }
	if resp, err := f.svc.Grant(context.Background(), grantReq()); err != nil || resp.GetProgressRefreshed() || len(progress) != 0 {
		t.Fatalf("no cultivation: refreshed %v %v err %v", resp.GetProgressRefreshed(), progress, err)
	}
	req := grantReq()
	req.RequestId, req.Cultivation = "g2", 40
	resp, err := f.svc.Grant(context.Background(), req)
	if err != nil || !resp.GetProgressRefreshed() || len(progress) != 1 || progress[0] != 11 {
		t.Errorf("cultivation: refreshed %v %v err %v", resp.GetProgressRefreshed(), progress, err)
	}
}
