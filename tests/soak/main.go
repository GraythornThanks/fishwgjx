package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const day = 86400

func power(v state) int {
	n := -6
	for _, lv := range v.Me.Lv {
		n += lv
	}
	return n
}
func (m *stats) percentile(q int) time.Duration {
	if len(m.delays) == 0 {
		return 0
	}
	x := slices.Clone(m.delays)
	slices.Sort(x)
	return x[(len(x)*q-1)/100].Round(time.Microsecond)
}
func (m *stats) print(tag string, players [4]*seat, h *host) {
	var visits, points, ore, excess, stock, wins [4]int
	for i, p := range players {
		v := p.last
		visits[i] = p.visits
		points[i] = power(v)
		ore[i] = v.Me.Totals.Mined + v.Me.Totals.Loot + v.Me.Totals.Overflow
		excess[i] = v.Me.Totals.Overflow
		stock[i] = v.Me.Metal
		wins[i] = v.Me.Totals.Victories
	}
	v := players[0].last
	currentRSS := h.rss()
	m.peakRSS = max(currentRSS, m.peakRSS)
	fmt.Printf("%s %s elapsed=%.5fd level=%d power=%v gross=%v waste=%v metal=%v wins=%v visits=%v frames=%d rawMiB=%.1f disconnects=%d commands=%d retries=%d p95=%s max=%s rssKiB=%d peakKiB=%d full=%d delta=%d fog=%d wsKiB=%.1f\n", time.Now().UTC().Format(time.RFC3339), tag, float64(v.Time)/day, v.Level, points, ore, excess, stock, wins, visits, m.frames.Load(), float64(m.traffic.Load())/(1<<20), m.broken.Load(), len(m.delays), m.replays, m.percentile(95), m.percentile(100), currentRSS, m.peakRSS, m.full.Load(), m.delta.Load(), m.fog.Load(), float64(m.wire.Load())/1024)
}

func setup(p *seat) error {
	if err := p.call("register", map[string]any{"username": fmt.Sprintf("soak%d", p.id), "password": "soak-test-only"}); err != nil {
		return err
	}
	if err := p.online(); err != nil {
		return err
	}
	if err := p.order("build", "Item", "mine", "At", p.last.Me.Veins[1]); err != nil {
		return err
	}
	if err := p.order("auto", "Lane", 2, "Enable", true); err != nil {
		return err
	}
	if err := p.order("patrol", "Index", 2); err != nil {
		return err
	}
	return p.order("donate")
}

// Each player starts with the same production, technology and auto settings.
// A connects ten times a day, B once, C on days 1 and 4 of each week.
// D turns off both upgrade lanes from day 8 through the end of day 21.
func active(id, now int) bool {
	d, t := now/day, now%day
	switch id {
	case 0:
		return t%(day/10) < 900
	case 1:
		return t < 7200
	case 2:
		return (d%7 == 0 || d%7 == 3) && t < 7200
	default:
		return (d < 7 || d >= 21) && t < 7200
	}
}
func visit(p *seat) error {
	if err := p.online(); err != nil {
		return err
	}
	if err := p.call("state", nil); err != nil {
		return err
	}
	if p.last.Me.Donations == 0 && p.last.Beacon < 4 {
		if err := p.order("donate"); err != nil {
			return err
		}
	}
	// Exercise a low-impact command on every reconnect, including at cap.
	pt := p.last.Me.Home
	pt.Y++
	pt.X += p.visits % 2
	return p.order("move", "At", pt)
}
func snapshot(ps [4]*seat) error {
	for _, p := range ps {
		if err := p.call("state", nil); err != nil {
			return err
		}
	}
	return nil
}
func run(ctx context.Context, binary string, days float64, speed, reboot int) error {
	dir, err := os.MkdirTemp("", "wgjx-soak-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	h := &host{path: filepath.Join(dir, "四人耐久试验.db")}
	started := time.Now()
	defer h.stop()
	if err = h.start(ctx, binary, speed); err != nil {
		return err
	}
	fmt.Printf("start %s host_pid=%d ready=%s speed=%d days=%.3f restart=%d\n", started.UTC().Format(time.RFC3339), h.cmd.Process.Pid, time.Since(started).Round(time.Millisecond), speed, days, reboot)
	var ps [4]*seat
	m := &stats{}
	for i := range ps {
		ps[i] = newSeat(i, h, m)
		defer ps[i].offline()
		if err = setup(ps[i]); err != nil {
			return err
		}
	}
	lastDay := 0
	restarted, disabled, returned := false, false, false
	threshold := int(math.Ceil(days * day))
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		if err = ps[0].call("state", nil); err != nil {
			return err
		}
		m.peakRSS = max(m.peakRSS, h.rss())
		now := ps[0].last.Time
		if now/day != lastDay || now >= threshold {
			if err = snapshot(ps); err != nil {
				return err
			}
			lastDay = now / day
			m.print(fmt.Sprintf("d%02d", lastDay), ps, h)
		}
		if now >= threshold {
			break
		}
		if reboot > 0 && !restarted && now >= reboot*day {
			for _, p := range ps {
				p.offline()
			}
			if err = h.stop(); err != nil {
				return err
			}
			if err = h.start(ctx, binary, speed); err != nil {
				return err
			}
			if err = snapshot(ps); err != nil {
				return err
			}
			restarted = true
			fmt.Printf("restarted host_pid=%d\n", h.cmd.Process.Pid)
		}
		if !disabled && now >= 7*day || !returned && now >= 21*day {
			enable := now >= 21*day
			for lane := range 2 {
				if err = ps[3].order("auto", "Lane", lane, "Enable", enable); err != nil {
					return err
				}
			}
			disabled = true
			returned = enable
		}
		for i, p := range ps {
			if !active(i, now) {
				p.offline()
				continue
			}
			if p.ws == nil {
				if err = visit(p); err != nil {
					return err
				}
			}
		}
		if m.broken.Load() > 0 {
			return fmt.Errorf("unexpected socket termination")
		}
	}
	for _, p := range ps {
		p.offline()
	}
	if err = h.stop(); err != nil {
		return err
	}
	check := exec.CommandContext(ctx, binary, "-check", "-db", h.path)
	if err = check.Run(); err != nil {
		return fmt.Errorf("final integrity check: %w", err)
	}
	if m.frames.Load() == 0 || m.full.Load()+m.delta.Load() != m.frames.Load() || m.wire.Load() <= 0 || m.broken.Load() != 0 || m.peakRSS >= 150*1024 || m.percentile(95) >= 250*time.Millisecond {
		return fmt.Errorf("soak thresholds failed")
	}
	fmt.Printf("PASS saved snapshot, clean sockets and ledger invariants · runtime=%s\n", time.Since(started).Round(time.Millisecond))
	return nil
}

func main() {
	file := flag.String("binary", "./release/wgjx-linux-amd64", "path to a built host binary")
	days := flag.Float64("days", 0.025, "number of game days (56 at 120x takes 11h12m)")
	speed := flag.Int("speed", 120, "server time factor")
	reboot := flag.Int("restart-day", 0, "restart the host once after this many simulated days")
	flag.Parse()
	if *days <= 0 || *days > 365 || *speed < 1 || *speed > 120 {
		fmt.Fprintln(os.Stderr, "invalid run length or speed")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *file, *days, *speed, *reboot); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
