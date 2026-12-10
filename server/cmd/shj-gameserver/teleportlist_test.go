package main

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type fakeDestinations struct {
	character int64
	service   string
	list      []*pb.TeleportDestination
	err       error
}

func (f *fakeDestinations) Destinations(_ context.Context, character int64, service string) ([]*pb.TeleportDestination, error) {
	f.character, f.service = character, service
	return f.list, f.err
}

// P2-B12 他方请求②：世界的目的地列表接口经适配交给 transport.Lister：参数原样传；未知服务
// （transport.ErrUnknownService：世界只按自己 NPC 的 TRANSPORT 服务问，查不到是配置不一致）映射为
// INTERNAL 的确定失败；其他错误（数据库）保持普通错误，世界回 UNAVAILABLE。
func TestTeleportListerAdapter(t *testing.T) {
	want := []*pb.TeleportDestination{{DestinationId: "r1"}}
	f := &fakeDestinations{list: want}
	got, err := teleportLister{lister: f}.TeleportDestinations(context.Background(), 9, "svc_t")
	if err != nil || len(got) != 1 || got[0] != want[0] || f.character != 9 || f.service != "svc_t" {
		t.Fatalf("list %v %v args %d %q", got, err, f.character, f.service)
	}

	f.err = fmt.Errorf("%w: %q", transport.ErrUnknownService, "svc_t")
	_, err = teleportLister{lister: f}.TeleportDestinations(context.Background(), 9, "svc_t")
	var pe *port.Error
	if !errors.As(err, &pe) || port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("unknown service %v: want a *port.Error INTERNAL", err)
	}

	f.err = errors.New("db down")
	if _, err = (teleportLister{lister: f}).TeleportDestinations(context.Background(), 9, "svc_t"); err == nil || errors.As(err, &pe) {
		t.Fatalf("db failure %v: want a plain error", err)
	}
}
