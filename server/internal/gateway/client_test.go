package gateway

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// wsClient is a minimal test client: masked frames out, unmasked in.
type wsClient struct {
	t  *testing.T
	nc net.Conn
	br *bufio.Reader
}

func dial(t *testing.T, addr, origin string) (*wsClient, *http.Response) {
	t.Helper()
	nc, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nc.Close() })
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	req := "GET /ws HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: " + base64.StdEncoding.EncodeToString(key) + "\r\n"
	if origin != "" {
		req += "Origin: " + origin + "\r\n"
	}
	if _, err := io.WriteString(nc, req+"\r\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(nc)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &wsClient{t: t, nc: nc, br: br}, resp
}

func (c *wsClient) writeFrame(fin bool, opcode byte, payload []byte) error {
	b0 := opcode
	if fin {
		b0 |= 0x80
	}
	hdr := []byte{b0}
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	mask := [4]byte{1, 2, 3, 4}
	hdr = append(hdr, mask[:]...)
	body := append([]byte(nil), payload...)
	unmask(body, mask)
	_, err := c.nc.Write(append(hdr, body...))
	return err
}

func (c *wsClient) sendEnvelope(env *pb.Envelope) {
	c.t.Helper()
	b, err := proto.Marshal(env)
	if err != nil {
		c.t.Fatal(err)
	}
	if err := c.writeFrame(true, opBinary, b); err != nil {
		c.t.Fatal(err)
	}
}

// readFrame returns the next server frame (opcode, payload).
func (c *wsClient) readFrame() (byte, []byte, error) {
	_ = c.nc.SetReadDeadline(time.Now().Add(3 * time.Second))
	var h [2]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 != 0 {
		return 0, nil, fmt.Errorf("server frame is masked")
	}
	n := uint64(h[1] & 0x7F)
	switch n {
	case 126:
		var e [2]byte
		if _, err := io.ReadFull(c.br, e[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(e[:]))
	case 127:
		var e [8]byte
		if _, err := io.ReadFull(c.br, e[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(e[:])
	}
	p := make([]byte, n)
	_, err := io.ReadFull(c.br, p)
	return h[0] & 0x0F, p, err
}

// readEnvelope returns the next data envelope, skipping pongs.
func (c *wsClient) readEnvelope() *pb.Envelope {
	c.t.Helper()
	for {
		op, p, err := c.readFrame()
		if err != nil {
			c.t.Fatalf("read: %v", err)
		}
		if op == opPong {
			continue
		}
		if op != opBinary {
			c.t.Fatalf("opcode %d (%q), want binary", op, p)
		}
		env := &pb.Envelope{}
		if err := proto.Unmarshal(p, env); err != nil {
			c.t.Fatal(err)
		}
		return env
	}
}

// expectClosed reads until the close frame and then EOF.
func (c *wsClient) expectClosed() (code int) {
	c.t.Helper()
	for {
		op, p, err := c.readFrame()
		if err != nil {
			if code == 0 {
				c.t.Fatalf("connection ended without close frame: %v", err)
			}
			return code
		}
		if op == opClose && len(p) >= 2 {
			code = int(binary.BigEndian.Uint16(p))
		}
	}
}

func handshakeEnv(ticket string, version uint32) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: version, Seq: 1, RequestId: "hs-1", Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: version, ClientBuild: "test-build", ConnectionTicket: ticket}}}
}

func moveEnv(seq uint64) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{
		Seq: uint32(seq), Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 90000}},
		ReportedPosition: &pb.Vec2{XMm: 12000, YMm: 34000}}}}
}
