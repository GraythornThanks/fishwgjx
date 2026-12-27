// Command soak runs the release binary in its own temporary directory, with
// four loopback clients. No time injection, no existing game or saved codes.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type host struct {
	cmd      *exec.Cmd
	url      string
	path     string
	logsDone chan struct{}
}

func (h *host) start(ctx context.Context, binary string, speed int) error {
	addr := "127.0.0.1:0"
	if h.url != "" {
		addr = strings.TrimPrefix(h.url, "http://")
	}
	cmd := exec.CommandContext(ctx, binary, "-addr", addr, "-speed", strconv.Itoa(speed), "-db", h.path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	h.cmd = cmd
	// Ignore private codes. Only extract the random loopback URL.
	h.logsDone = make(chan struct{})
	scan := bufio.NewScanner(stdout)
	found := ""
	linkPattern := regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+`)
	for scan.Scan() {
		line := scan.Text()
		if link := linkPattern.FindString(line); link != "" {
			found = link
		}
		if strings.Contains(line, "Ctrl+C") {
			break
		}
	}
	go func() { io.Copy(io.Discard, stdout); close(h.logsDone) }()
	if found == "" || h.url != "" && h.url != found {
		return fmt.Errorf("host did not bind expected loopback address")
	}
	h.url = found
	return nil
}
func (h *host) stop() error {
	if h.cmd == nil {
		return nil
	}
	proc := h.cmd
	h.cmd = nil
	proc.Process.Signal(os.Interrupt)
	timer := time.AfterFunc(8*time.Second, func() { proc.Process.Kill() })
	defer timer.Stop()
	<-h.logsDone
	return proc.Wait()
}
func (h *host) rss() int {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", h.cmd.Process.Pid))
	if err != nil {
		return 0
	}
	for _, s := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(s, "VmRSS:") {
			n, _ := strconv.Atoi(strings.Fields(s)[1])
			return n
		}
	}
	return 0
}

type point struct{ X, Y int }
type ledger struct {
	Mined, Overflow, Loot, Refunded, Built, Donated, Victories, Defeats, Lost, Captured, Honor int
	Spent                                                                                      [3]int
}
type state struct {
	Time, War, Level, Beacon, Land int
	Paused, BackupWarning          bool
	Me                             struct {
		ID, Seq, Metal, Donations int
		Home                      point
		Veins                     [2]point
		Lv                        [6]int
		Totals                    ledger
		Report                    *struct {
			Before, After int
			Changes       ledger
		}
	}
}

func (l ledger) net() int {
	return l.Mined + l.Loot + l.Refunded - l.Built - l.Donated - l.Spent[0] - l.Spent[1] - l.Spent[2]
}
func (v state) check(id int) error {
	if v.Me.ID != id || v.Paused || v.BackupWarning || v.Me.Metal < 0 || v.Me.Metal > 24000 || v.Me.Metal != 2400+v.Me.Totals.net() {
		return fmt.Errorf("seat %d: balance or host invariant at %d, stock %d, net %d, paused=%t backupWarning=%t", id+1, v.Time, v.Me.Metal, v.Me.Totals.net(), v.Paused, v.BackupWarning)
	}
	if r := v.Me.Report; r != nil && r.After-r.Before != r.Changes.net() {
		return fmt.Errorf("seat %d report mismatch at %d", id+1, v.Time)
	}
	return nil
}

// Each visit reconstructs the private ledger from its own WebSocket chain.
// HTTP replies are independent and cannot fill in a missing socket message.
type stream struct {
	state
	rev  int64
	boot string
}

func (s *stream) apply(id int, data []byte, m *stats) error {
	var head struct {
		Base, Rev int64
		Boot      string
		Set       json.RawMessage
		Fog       []json.RawMessage
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	if head.Rev <= 0 || head.Boot == "" {
		return fmt.Errorf("missing world or revision on seat %d", id+1)
	}
	if head.Base == 0 {
		s.state = state{}
		s.Me.ID = -1
		m.full.Add(1)
	} else {
		if head.Boot != s.boot || head.Base != s.rev || head.Rev <= s.rev {
			return fmt.Errorf("broken stream on seat %d at revision %d", id+1, head.Rev)
		}
		m.delta.Add(1)
		if len(head.Fog) > 0 {
			m.fog.Add(1)
		}
	}
	// With a delta, Me holds just the changed player fields and Set the
	// changed parts of the public view. Omitted fields retain their values.
	if err := json.Unmarshal(data, &s.state); err != nil {
		return err
	}
	if head.Set != nil {
		if err := json.Unmarshal(head.Set, &s.state); err != nil {
			return err
		}
	}
	s.boot, s.rev = head.Boot, head.Rev
	return s.check(id)
}

type counter struct {
	net.Conn
	total *atomic.Int64
}

func (c counter) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.total.Add(int64(n))
	return n, err
}

type stats struct {
	frames, traffic, broken       atomic.Int64
	full, delta, fog, wire        atomic.Int64
	delays                        []time.Duration
	replays, connections, peakRSS int
}
type seat struct {
	id         int
	host       *host
	client     *http.Client
	ws         *websocket.Conn
	closed     *atomic.Bool
	readerDone chan struct{}
	last       state
	stats      *stats
	visits     int
}

func newSeat(id int, h *host, m *stats) *seat {
	jar, _ := cookiejar.New(nil)
	return &seat{id: id, host: h, client: &http.Client{Jar: jar, Timeout: 6 * time.Second}, stats: m}
}
func (p *seat) call(path string, order map[string]any) error {
	start := time.Now()
	addr := p.host.url + "/api/" + path
	var resp *http.Response
	var err error
	if order != nil {
		data, e := json.Marshal(order)
		if e != nil {
			return e
		}
		resp, err = p.client.Post(addr, "application/json", bytes.NewReader(data))
	} else {
		resp, err = p.client.Get(addr)
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var next state
	if resp.StatusCode != 200 {
		var cause struct{ Error string }
		json.NewDecoder(resp.Body).Decode(&cause)
		return fmt.Errorf("seat %d %s %d: %s", p.id+1, path, resp.StatusCode, cause.Error)
	}
	if path == "command" {
		var result struct {
			State    state
			Replayed bool
		}
		if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return err
		}
		next = result.State
		if result.Replayed {
			if next.Me.Seq != p.last.Me.Seq {
				return fmt.Errorf("duplicate order executed")
			}
			p.stats.replays++
		} else {
			if next.Me.Seq != p.last.Me.Seq+1 {
				return fmt.Errorf("unexpected sequence number")
			}
			p.stats.delays = append(p.stats.delays, time.Since(start))
		}
	} else if err = json.NewDecoder(resp.Body).Decode(&next); err != nil {
		return err
	}
	if next.Time < p.last.Time || next.War < p.last.War {
		return fmt.Errorf("clock went backwards on seat %d", p.id+1)
	}
	if err = next.check(p.id); err != nil {
		return err
	}
	p.last = next
	return nil
}
func (p *seat) order(kind string, args ...any) error {
	n := p.last.Me.Seq + 1
	order := map[string]any{"Kind": kind, "Seat": p.id + 1, "Request": fmt.Sprintf("soak-%d-%d", p.id, n), "Seq": n}
	for i := 0; i < len(args); i += 2 {
		order[args[i].(string)] = args[i+1]
	}
	if err := p.call("command", order); err != nil {
		return err
	}
	if n%10 == 1 {
		return p.call("command", order)
	}
	return nil
}
func (p *seat) offline() {
	if p.ws == nil {
		return
	}
	p.closed.Store(true)
	p.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	p.ws.Close()
	<-p.readerDone
	p.ws = nil
}
func (p *seat) online() error {
	if p.ws != nil {
		return nil
	}
	base, _ := url.Parse(p.host.url)
	d := websocket.Dialer{HandshakeTimeout: 6 * time.Second, Jar: p.client.Jar, EnableCompression: true}
	d.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return counter{conn, &p.stats.wire}, nil
	}
	c, _, err := d.Dial("ws://"+base.Host+"/api/ws?changes=1", http.Header{"Origin": []string{p.host.url}})
	if err != nil {
		return err
	}
	closed := new(atomic.Bool)
	p.closed = closed
	p.ws = c
	p.visits++
	p.stats.connections++
	m := p.stats
	p.readerDone = make(chan struct{})
	go func() {
		defer close(p.readerDone)
		var view stream
		for {
			c.SetReadDeadline(time.Now().Add(30 * time.Second))
			_, data, err := c.ReadMessage()
			if err != nil {
				if !closed.Load() {
					m.broken.Add(1)
				}
				return
			}
			if err := view.apply(p.id, data, m); err != nil {
				fmt.Fprintln(os.Stderr, err)
				m.broken.Add(1)
				return
			}
			m.frames.Add(1)
			m.traffic.Add(int64(len(data)))
		}
	}()
	return nil
}
