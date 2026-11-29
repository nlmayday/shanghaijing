package gateway

import (
	"bufio"
	"crypto/sha1" // #nosec G505 -- RFC 6455 §4.2.2 fixes SHA-1 for Sec-WebSocket-Accept; not used for security
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// A minimal server side of RFC 6455: the upgrade handshake, masked client
// frames, fragmentation, ping/pong and close. Only binary messages carry
// data. The repository admits no WebSocket dependency in P1 (task brief:
// Argon2 is the only new dependency), so the protocol is implemented here.

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// WebSocket opcodes (RFC 6455 §5.2).
const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// Close status codes (RFC 6455 §7.4.1).
const (
	closeProtocol = 1002
	closeTooBig   = 1009
	closePolicy   = 1008
)

// maxControlPayload is the RFC 6455 §5.5 limit for control frames.
const maxControlPayload = 125

var (
	errFrameTooLarge = errors.New("gateway: frame exceeds net.ws_max_frame_bytes")
	errProtocol      = errors.New("gateway: websocket protocol violation")
	errTextFrame     = errors.New("gateway: text frames are not accepted")
	errPeerClosed    = errors.New("gateway: peer closed")
)

func headerHas(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func acceptKey(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID)) // #nosec G401 -- fixed by RFC 6455
	return base64.StdEncoding.EncodeToString(sum[:])
}

// validUpgrade checks the client's opening handshake (RFC 6455 §4.2.1).
func validUpgrade(r *http.Request) (string, bool) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if r.Method != http.MethodGet || !headerHas(r.Header, "Connection", "upgrade") ||
		!headerHas(r.Header, "Upgrade", "websocket") || r.Header.Get("Sec-WebSocket-Version") != "13" {
		return "", false
	}
	if raw, err := base64.StdEncoding.DecodeString(key); err != nil || len(raw) != 16 {
		return "", false
	}
	return key, true
}

// upgrade hijacks the connection and completes the handshake.
func upgrade(w http.ResponseWriter, key string) (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("gateway: response writer cannot hijack")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("gateway: hijack: %w", err)
	}
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + acceptKey(key) + "\r\n\r\n"
	if _, err := rw.WriteString(resp); err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("gateway: handshake write: %w", err)
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("gateway: handshake flush: %w", err)
	}
	return conn, rw, nil
}

type frameHeader struct {
	fin    bool
	opcode byte
	length uint64
	mask   [4]byte
}

func readHeader(r io.Reader) (frameHeader, error) {
	var h frameHeader
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return h, err
	}
	if b[0]&0x70 != 0 { // RSV bits: no extensions negotiated
		return h, errProtocol
	}
	h.fin, h.opcode = b[0]&0x80 != 0, b[0]&0x0F
	if b[1]&0x80 == 0 { // client frames must be masked (§5.1)
		return h, errProtocol
	}
	h.length = uint64(b[1] & 0x7F)
	switch h.length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return h, err
		}
		h.length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return h, err
		}
		h.length = binary.BigEndian.Uint64(ext[:])
	}
	_, err := io.ReadFull(r, h.mask[:])
	return h, err
}

func unmask(p []byte, key [4]byte) {
	for i := range p {
		p[i] ^= key[i&3]
	}
}

// wsReader reads whole messages, answering pings through pong.
type wsReader struct {
	r       io.Reader
	maxSize int64
	pong    func(payload []byte) error
}

func (w *wsReader) readPayload(h frameHeader) ([]byte, error) {
	p := make([]byte, h.length)
	if _, err := io.ReadFull(w.r, p); err != nil {
		return nil, err
	}
	unmask(p, h.mask)
	return p, nil
}

// next returns the next binary message. Control frames are handled
// in-line; a close frame returns errPeerClosed.
func (w *wsReader) next() ([]byte, error) {
	var msg []byte
	started := false
	for {
		h, err := readHeader(w.r)
		if err != nil {
			return nil, err
		}
		if h.opcode >= opClose {
			if err := w.control(h); err != nil {
				return nil, err
			}
			continue
		}
		if int64(len(msg))+int64(h.length) > w.maxSize || h.length > uint64(w.maxSize) {
			return nil, errFrameTooLarge
		}
		switch {
		case h.opcode == opText:
			return nil, errTextFrame
		case h.opcode == opBinary && !started:
			started = true
		case h.opcode == opContinuation && started:
		default:
			return nil, errProtocol
		}
		p, err := w.readPayload(h)
		if err != nil {
			return nil, err
		}
		msg = append(msg, p...)
		if h.fin {
			return msg, nil
		}
	}
}

func (w *wsReader) control(h frameHeader) error {
	if !h.fin || h.length > maxControlPayload {
		return errProtocol
	}
	p, err := w.readPayload(h)
	if err != nil {
		return err
	}
	switch h.opcode {
	case opClose:
		return errPeerClosed
	case opPing:
		return w.pong(p)
	case opPong:
		return nil
	}
	return errProtocol
}

// appendFrame appends one unmasked server frame.
func appendFrame(dst []byte, opcode byte, payload []byte) []byte {
	dst = append(dst, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		dst = append(dst, byte(n))
	case n <= 0xFFFF:
		dst = append(dst, 126, byte(n>>8), byte(n))
	default:
		dst = append(dst, 127)
		dst = binary.BigEndian.AppendUint64(dst, uint64(n))
	}
	return append(dst, payload...)
}

func closePayload(code int, reason string) []byte {
	if len(reason) > maxControlPayload-2 {
		reason = reason[:maxControlPayload-2]
	}
	return append(binary.BigEndian.AppendUint16(nil, uint16(code)), reason...)
}
