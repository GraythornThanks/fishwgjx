package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Independent field-level reconstruction, including nulls, detects any
// divergence from a fresh, separately serialized per-seat View.
type wireReader struct {
	root, me fields
	rev      int64
	boot     string
}

func decodeInto(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}
func (r *wireReader) accept(t *testing.T, raw, full []byte) {
	t.Helper()
	var frame updateFrame
	var head struct {
		Boot string
		Rev  int64
		Base int64
	}
	decodeInto(t, raw, &head)
	if head.Base == 0 {
		r.root = nil
		r.me = nil
		decodeInto(t, raw, &r.root)
		decodeInto(t, r.root["Me"], &r.me)
	} else {
		if head.Base != r.rev || head.Rev <= r.rev || head.Boot != r.boot {
			t.Fatal("broken patch chain", head)
		}
		decodeInto(t, raw, &frame)
		for k, v := range frame.Set {
			r.root[k] = v
		}
		for k, v := range frame.Me {
			r.me[k] = v
		}
		if len(frame.Fog) > 0 {
			var seen string
			decodeInto(t, r.me["Seen"], &seen)
			fog := []byte(seen)
			end := 0
			for _, span := range frame.Fog {
				if span.At < end || len(span.Text) == 0 || span.At+len(span.Text) > len(fog) {
					t.Fatal("invalid fog edit")
				}
				copy(fog[span.At:], span.Text)
				end = span.At + len(span.Text)
			}
			r.me["Seen"], _ = json.Marshal(string(fog))
		}
		r.root["Rev"], _ = json.Marshal(frame.Rev)
	}
	r.rev, r.boot = head.Rev, head.Boot
	if full == nil {
		return
	}
	var expected, player fields
	decodeInto(t, full, &expected)
	decodeInto(t, expected["Me"], &player)
	for key, value := range expected {
		if key != "Me" && !bytes.Equal(value, r.root[key]) {
			t.Fatal("view field mismatch", key, head.Rev)
		}
	}
	for key, value := range player {
		if !bytes.Equal(value, r.me[key]) {
			t.Fatal("seat field mismatch", key, head.Rev)
		}
	}
	if len(r.me) != len(player) || len(r.root) != len(expected) {
		t.Fatal("stale properties")
	}
}
func TestStreamAcrossFogCombatReloadAndClock(t *testing.T) {
	w := frontierWorld()
	s := &server{w: w, speed: 30, boot: "first"}
	var streams [4]streamBase
	var readers [4]wireReader
	var raw, wire, frames, fogs int
	sample := func() {
		t.Helper()
		s.rev++
		for i := range streams {
			full, err := json.Marshal(s.view(i))
			if err != nil {
				t.Fatal(err)
			}
			packet, err := streams[i].encode(s.boot, s.rev, full)
			if err != nil {
				t.Fatal(err)
			}
			readers[i].accept(t, packet, full)
			raw += len(full)
			wire += len(packet)
			frames++
			if bytes.Contains(packet, []byte(`"Fog":[`)) {
				fogs++
			}
			if s.rev == 1 && !bytes.Equal(packet, full) {
				t.Fatal("first frame must be complete")
			}
		}
	}
	sample()
	run(t, w, &w.Players[0], Action{Kind: "explore", At: crossroads})
	run(t, w, &w.Players[1], Action{Kind: "dispatch", ID: 8, Force: w.Players[1].Troops})
	for i := range 100 {
		step(w, 6, true)
		if i == 12 {
			w.Players[0].Name = "灯火<A>😀"
			s.online[1]++
		}
		if i == 33 {
			s.failed = true
		}
		if i == 34 {
			s.failed = false
		}
		if i == 52 {
			s.boot = "restart"
			s.rev = 0
		}
		sample()
	}
	for i := range 12 {
		step(w, Day, true)
		if i == 5 {
			w.resume(2)
		}
		sample()
	}
	if fogs < 5 || wire*5 >= raw {
		t.Fatal("excessive resend", fogs, wire, raw)
	}
	t.Logf("%d seat frames, %d fog patches. Raw bytes %d to %d (%.1f%% smaller)", frames, fogs, raw, wire, 100*(1-float64(wire)/float64(raw)))
}
func TestNeverReuseBaseAcrossSeatsOrSessions(t *testing.T) {
	s := &server{w: frontierWorld(), speed: 30, boot: "alpha"}
	var stream streamBase
	for _, step := range []struct {
		seat int
		rev  int64
		boot string
		full bool
	}{
		{0, 1, "alpha", true}, {0, 2, "alpha", false}, {1, 4, "alpha", true}, {1, 4, "alpha", true}, {1, 6, "beta", true}, {1, 9, "beta", false},
	} {
		s.rev, s.boot = step.rev, step.boot
		full, _ := json.Marshal(s.view(step.seat))
		data, err := stream.encode(step.boot, step.rev, full)
		if err != nil || bytes.Equal(full, data) != step.full {
			t.Fatal(step, err)
		}
		if !step.full && (len(data) > 120 || bytes.Contains(data, []byte("Buildings")) || bytes.Contains(data, []byte("Seen"))) {
			t.Fatal("resending unchanged fields", len(data))
		}
	}
}

type meteredConn struct {
	net.Conn
	received *atomic.Int64
}

func (c meteredConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.received.Add(int64(n))
	return n, err
}
func TestCompressedStreamOnLoopback(t *testing.T) {
	w := frontierWorld()
	w.LastMS = 0
	w.Sessions[0] = randomCode(24)
	s := &server{w: w, speed: 30, boot: "local-test"}
	host := httptest.NewServer(s.routes(http.NotFoundHandler()))
	defer host.Close()
	var connections [2]*websocket.Conn
	var traffic [2]atomic.Int64
	var readers [2]wireReader
	for i, query := range []string{"", "?changes=1"} {
		d := websocket.Dialer{EnableCompression: true, HandshakeTimeout: 3 * time.Second, NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return meteredConn{c, &traffic[i]}, nil
		}}
		c, resp, err := d.Dial("ws"+strings.TrimPrefix(host.URL, "http")+"/api/ws"+query, http.Header{"Origin": {host.URL}, "Cookie": {"wgjx=" + w.Sessions[0]}})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if !strings.Contains(resp.Header.Get("Sec-Websocket-Extensions"), "permessage-deflate") {
			t.Fatal("missing compression")
		}
		connections[i] = c
	}
	read := func(first bool) {
		for i, c := range connections {
			c.SetReadDeadline(time.Now().Add(4 * time.Second))
			_, data, err := c.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"Base":`)) != (i == 1 && !first) {
				t.Fatal("bad negotiation", first, i)
			}
			readers[i].accept(t, data, nil)
		}
	}
	read(true)
	// The first tab may already have a snapshot by the time the second
	// completes its handshake. Drain that presence change before measuring.
	for readers[0].rev < readers[1].rev {
		_, data, err := connections[0].ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		readers[0].accept(t, data, nil)
	}
	for i := range traffic {
		traffic[i].Store(0)
	}
	s.mu.Lock()
	s.w.Time += 30
	s.w.War += 30
	s.rev++
	wantRev := s.rev
	s.mu.Unlock()
	read(false)
	for i := range readers {
		if readers[i].rev != wantRev {
			t.Fatal("stationary time mismatch", i)
		}
		for k, v := range readers[0].root {
			if k != "Me" && !bytes.Equal(v, readers[i].root[k]) {
				t.Fatal("difference", k)
			}
		}
	}
	a, b := traffic[0].Load(), traffic[1].Load()
	if b <= 0 || b*5 >= a {
		t.Fatal("insufficient wire savings", a, b)
	}
	t.Logf("Idle update over loopback, compressed WebSocket bytes: full %d, changes %d", a, b)
}

func BenchmarkStream(b *testing.B) {
	for _, compact := range []bool{false, true} {
		name := "Full"
		if compact {
			name = "Changes"
		}
		b.Run(name, func(b *testing.B) {
			s := &server{w: frontierWorld(), speed: 30, boot: "performance"}
			var base streamBase
			var size int
			b.ReportAllocs()
			for b.Loop() {
				s.rev++
				s.w.Time++
				s.w.War++
				data, err := json.Marshal(s.view(0))
				if err != nil {
					b.Fatal(err)
				}
				if compact {
					data, err = base.encode(s.boot, s.rev, data)
					if err != nil {
						b.Fatal(err)
					}
				}
				size += len(data)
			}
			b.ReportMetric(float64(size)/float64(b.N), "JSON-bytes/frame")
		})
	}
}
