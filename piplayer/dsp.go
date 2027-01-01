package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Minimal RFC6455 client for the fixed local DSP endpoint. No browser proxy.
type dspConn struct {
	net.Conn
	r *bufio.Reader
}

func connectDSP(addr string) (*dspConn, error) {
	c, e := net.DialTimeout("tcp", addr, 2*time.Second)
	if e != nil {
		return nil, e
	}
	fail := func(e error) (*dspConn, error) { c.Close(); return nil, e }
	c.SetDeadline(time.Now().Add(8 * time.Second))
	key := make([]byte, 16)
	if _, e = rand.Read(key); e != nil {
		return fail(e)
	}
	k := base64.StdEncoding.EncodeToString(key)
	if _, e = fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", addr, k); e != nil {
		return fail(e)
	}
	r := bufio.NewReader(c)
	resp, e := http.ReadResponse(r, &http.Request{Method: "GET"})
	if e != nil {
		return fail(e)
	}
	h := sha1.Sum([]byte(k + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if resp.StatusCode != 101 || !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") || resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(h[:]) {
		return fail(errors.New("DSP websocket handshake rejected"))
	}
	return &dspConn{c, r}, nil
}

const maxFrame = 4 << 20

func (c *dspConn) frame(op byte, p []byte) error {
	if len(p) > maxFrame {
		return errors.New("frame too large")
	}
	var h bytes.Buffer
	h.WriteByte(0x80 | op)
	switch {
	case len(p) < 126:
		h.WriteByte(0x80 | byte(len(p)))
	case len(p) <= 65535:
		h.WriteByte(0xfe)
		binary.Write(&h, binary.BigEndian, uint16(len(p)))
	default:
		h.WriteByte(0xff)
		binary.Write(&h, binary.BigEndian, uint64(len(p)))
	}
	mask := make([]byte, 4)
	if _, e := rand.Read(mask); e != nil {
		return e
	}
	h.Write(mask)
	for i, v := range p {
		h.WriteByte(v ^ mask[i%4])
	}
	_, e := io.Copy(c, &h)
	return e
}
func (c *dspConn) message() ([]byte, error) {
	var out []byte
	started := false
	for {
		var h [2]byte
		if _, e := io.ReadFull(c.r, h[:]); e != nil {
			return nil, e
		}
		fin := h[0]&0x80 != 0
		op := h[0] & 15
		if h[0]&0x70 != 0 || h[1]&0x80 != 0 {
			return nil, errors.New("invalid server frame")
		}
		n := uint64(h[1] & 127)
		if n == 126 {
			var x uint16
			if e := binary.Read(c.r, binary.BigEndian, &x); e != nil {
				return nil, e
			}
			n = uint64(x)
		} else if n == 127 {
			if e := binary.Read(c.r, binary.BigEndian, &n); e != nil {
				return nil, e
			}
		}
		if n > maxFrame || uint64(len(out))+n > maxFrame || op >= 8 && (!fin || n > 125) {
			return nil, errors.New("invalid frame length")
		}
		p := make([]byte, int(n))
		if _, e := io.ReadFull(c.r, p); e != nil {
			return nil, e
		}
		switch op {
		case 8:
			return nil, io.EOF
		case 9:
			if e := c.frame(10, p); e != nil {
				return nil, e
			}
			continue
		case 10:
			continue
		case 1:
			if started {
				return nil, errors.New("unexpected text frame")
			}
			started = true
		case 0:
			if !started {
				return nil, errors.New("unexpected continuation")
			}
		default:
			return nil, errors.New("unsupported frame")
		}
		out = append(out, p...)
		if fin {
			return out, nil
		}
	}
}
func (c *dspConn) call(name string, arg any) (json.RawMessage, error) {
	c.SetDeadline(time.Now().Add(8 * time.Second))
	var req any = name
	if arg != nil {
		req = map[string]any{name: arg}
	}
	b, e := json.Marshal(req)
	if e != nil {
		return nil, e
	}
	if e = c.frame(1, b); e != nil {
		return nil, e
	}
	b, e = c.message()
	if e != nil {
		return nil, e
	}
	var response map[string]struct {
		Result json.RawMessage `json:"result"`
		Value  json.RawMessage `json:"value"`
	}
	if e = json.Unmarshal(b, &response); e != nil {
		return nil, e
	}
	v, ok := response[name]
	if !ok || string(v.Result) != `"Ok"` {
		return nil, fmt.Errorf("DSP %s: %s", name, v.Result)
	}
	return v.Value, nil
}
