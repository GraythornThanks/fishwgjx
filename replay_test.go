package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
)

func TestReplayMatchesLiveAidAndChangingOrders(t *testing.T) {
	w, a := pactBattle(t)
	run(t, w, &w.Players[3], a)
	m := w.Players[0].March
	step(w, m.Arrive-w.War, true)
	var rounds []Combat
	for w.War < m.End {
		s := server{w: w, speed: 1}
		live := s.view(3).Fights[0]
		if live == nil || live.Trace != nil || s.view(1).Fights[0] != nil {
			t.Fatal("active recording leaked to client")
		}
		if live.Round == len(rounds) {
			rounds = append(rounds, Combat{Units: slices.Clone(live.Units), Shots: slices.Clone(live.Shots), Summary: slices.Clone(live.Summary)})
		}
		if live.Round == 1 && !live.over() {
			run(t, w, &w.Players[0], Action{Kind: "tactic", Tactic: guarded, ID: m.Target})
			run(t, w, &w.Players[2], Action{Kind: "tactic", Lane: 1, Tactic: focusFire})
			w = roundTripWorld(t, w)
			step(w, Day, false)
		}
		step(w, min(volleySeconds, m.End-w.War), true)
	}
	w = roundTripWorld(t, w)
	if w.replay(1, 1) != nil {
		t.Fatal("uninvolved seat saw the battle")
	}
	for _, seat := range []int{0, 2, 3} {
		report := w.Players[seat].Battles[0]
		film := w.replay(seat, report.ReplayID)
		if film == nil || len(film.Frames) != len(report.Rounds) || len(film.Frames) < 3 || report.Rounds[2].Tactic != [2]int{guarded, focusFire} {
			t.Fatal("missing orders", seat)
		}
		if film.Defender != 2 || film.Attacker != 0 || !reflect.DeepEqual(film, w.replay(0, 1)) {
			t.Fatal("participants saw different engagement")
		}
		for i, live := range rounds {
			f := film.Frames[i]
			if !slices.Equal(f.Shots, live.Shots) || live.Summary[i] != report.Rounds[i] {
				t.Fatalf("seat %d round %d shot mismatch", seat, i)
			}
			for k, u := range live.Units {
				if f.Lines[k] != ([2]int{u.X, u.HP}) {
					t.Fatal("movement or damage changed")
				}
			}
		}
		view, _ := json.Marshal((&server{w: w}).view(seat))
		if bytes.Contains(view, []byte(`"Frames"`)) || bytes.Contains(view, []byte(`"Trace"`)) {
			t.Fatal("replay sent as live state")
		}
	}
}

func TestReplayOnlyRequestedByParticipant(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	for i := range 10 {
		run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
		step(w, p.March.End-w.War, true)
		step(w, 4*Hour, true)
		if len(w.Replays[0]) != min(i+1, 8) {
			t.Fatal("replay archive not bounded")
		}
	}
	w = roundTripWorld(t, w)
	if w.replay(0, 1) != nil || w.replay(0, 10) == nil {
		t.Fatal("expired replay not removed")
	}
	w.LastMS = 0
	var tokens [4]string
	for i := range tokens {
		tokens[i] = testBrowser(w, i)
	}
	app := (&server{w: w, speed: 1}).routes(http.NotFoundHandler())
	for _, tc := range []struct {
		seat   int
		query  string
		status int
	}{
		{0, "seat=1&id=10", 200}, {0, "seat=1&id=1", 404}, {1, "seat=2&id=10", 404}, {1, "seat=1&id=10", 401}, {0, "seat=1&id=-2", 400}, {-1, "seat=1&id=10", 401},
	} {
		req := httptest.NewRequest("GET", "/api/replay?"+tc.query, nil)
		if tc.seat >= 0 {
			req.AddCookie(&http.Cookie{Name: "wgjx", Value: tokens[tc.seat]})
		}
		rr := httptest.NewRecorder()
		app.ServeHTTP(rr, req)
		if rr.Code != tc.status || bytes.Contains(rr.Body.Bytes(), []byte("Frames")) != (tc.status == 200) {
			t.Fatalf("%+v: got %d %.70s", tc, rr.Code, rr.Body.String())
		}
	}
}
func TestReplayInterceptionAndSaveChecks(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "defense", Index: 2})
	m := w.Fronts[0].Siege.March
	step(w, m.Arrive-w.War, true)
	if len(w.Fronts[0].Siege.Fight.Trace) != 1 || (&server{w: w}).view(0).Frontier.Siege.Fight.Trace != nil {
		t.Fatal("private siege trace")
	}
	w = roundTripWorld(t, w)
	step(w, m.End-w.War, true)
	w = roundTripWorld(t, w)
	r := w.Players[0].Battles[0]
	film := w.replay(0, r.ReplayID)
	if film.Attacker != -1 || film.Defender != 0 || len(film.Frames[0].Shots) == 0 || r.Rounds[0].Damage[1] == 0 {
		t.Fatal("missing opening salvos")
	}
	for _, change := range []func(*BattleReplay){
		func(f *BattleReplay) { f.Frames[0].Shots[0].From = -2 },
		func(f *BattleReplay) { f.Frames[0].Lines[0][1]++ },
		func(f *BattleReplay) { f.Units = nil },
		func(f *BattleReplay) { f.Frames = f.Frames[:1] },
		func(f *BattleReplay) { f.ID++ },
		func(f *BattleReplay) { f.Defender = 1 },
	} {
		copy := roundTripWorld(t, w)
		change(copy.replay(0, r.ReplayID))
		if copy.validate() == nil {
			t.Fatal("accepted invalid replay")
		}
	}
}
func TestReplayLegacyEngagement(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	end := p.March.End
	step(w, p.March.Arrive+volleySeconds, true)
	w.Version = 21
	w.Fights[0].Trace = nil
	w = roundTripWorld(t, w)
	step(w, end-w.War, true)
	if w.Players[0].Battles[0].ReplayID != 0 || len(w.Replays[0]) != 0 {
		t.Fatal("invented missing frames")
	}
	roundTripWorld(t, w)
}
