package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestEconomyPathEquivalentToHostShutdown(t *testing.T) {
	for seat := range 4 {
		w := newWorld()
		w.Time = Week - 1337
		w.LastMS = 1
		w.Level = 3
		w.chart(3)
		for i := range w.Players {
			w.Accounts[i].Legacy = digest(names[i])
			q := &w.Players[i]
			q.Auto = [3]bool{}
			q.Lv = [6]int{3, 3, 3, 3, 3, 3}
		}
		p := &w.Players[seat]
		p.Lv = [6]int{2, 1, 2, 1, 1, 2}
		p.Auto = [3]bool{true, true, true}
		p.Special, p.NextSpecial, p.SpecialAt = 3, 1, w.Time+1300
		p.Metal, p.Fraction, p.Waste, p.Aid, p.ResearchLead = 850, 2100, 180, 1, 260
		p.Jobs[0] = &Task{Index: 0, Start: w.Time - 300, End: w.Time + 145}
		p.Queues[1] = []int{3, 5}
		p.Queues[2] = []int{4}
		p.Troops[0]--
		p.Repairing[0] = 1
		p.Repaired[0] = w.Time + 590
		p.Recovery = []Recovery{{Index: 0, Count: 1, End: p.Repaired[0]}}
		p.Guarding[1] = 2
		p.March = &March{Force: Squad{1, 1, 1}}
		w.site(3).Owner = seat
		p.Donations, w.Beacon = 1, 1
		if seat == 2 {
			p.Metal, p.Fraction = Capacity, 0
			p.PendingRefund = 500
			p.Reserve = Capacity
		}
		if seat == 3 {
			p.Auto = [3]bool{}
		}
		before, _ := json.Marshal(w)
		got := simulateEconomy(w.economySnapshot(seat), seat)
		after, _ := json.Marshal(w)
		if !bytes.Equal(before, after) {
			t.Fatal("simulation mutated the host")
		}
		for h := 1; h <= 168; h++ {
			w.advance(1+int64(h)*Hour*1000, 1, false)
			if got.Balances[h] != p.Metal {
				t.Fatalf("seat %d hour %d got %d want %d", seat, h, got.Balances[h], p.Metal)
			}
			if h != 24 && h != 72 && h != 168 {
				continue
			}
			q := got.Day
			if h == 72 {
				q = got.ThreeDays
			} else if h == 168 {
				q = got.SevenDays
			}
			if !reflect.DeepEqual(q, w.projection(p)) || q.Metal != got.Balances[0]+q.Mined+q.Refunded-q.Spent[0]-q.Spent[1]-q.Spent[2] {
				t.Fatalf("seat %d hour %d got %+v want %+v", seat, h, q, w.projection(p))
			}
			if q.Repaired != 1 || q.Honor == 0 || q.Refunded+q.PendingRefund < 300 || q.Completed[0] < 1 {
				t.Fatalf("missing events: %+v", q)
			}
		}
	}
}

func TestOutlookIsReadOnlyAndPrivate(t *testing.T) {
	s := testHost(t, ":memory:")
	cookie := claim(t, s, 2)
	s.w.LastMS = 0
	action := Action{Kind: "plan", Seat: 3, Index: 2, ID: Capacity, Force: s.w.Players[2].TrainGoal}
	for _, tc := range []struct {
		a    Action
		c    *http.Cookie
		code int
	}{
		{action, nil, 401}, {Action{Kind: "outlook", Seat: 1}, cookie, 401}, {Action{Kind: "rename", Seat: 3}, cookie, 400},
		{Action{Kind: "plan", Seat: 3, ID: Capacity + 1}, cookie, 400}, {Action{Kind: "plan", Seat: 3, Force: Squad{19}}, cookie, 400},
	} {
		if rr := requestJSON(s, "outlook", tc.a, tc.c); rr.Code != tc.code {
			t.Fatalf("bad response %d expected %d", rr.Code, tc.code)
		}
	}
	call := func(a Action) Outlook {
		t.Helper()
		rr := requestJSON(s, "outlook", a, cookie)
		var out Outlook
		if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &out) != nil {
			t.Fatal(rr.Body.String())
		}
		return out
	}
	before, _ := json.Marshal(s.w)
	current := call(Action{Kind: "outlook", Seat: 3})
	draft := call(action)
	if current.Current != nil || draft.Current == nil || !reflect.DeepEqual(current.Result, *draft.Current) || draft.Result.Day.Spent != [3]int{} || draft.Result.Day.Blocker == nil || draft.Result.Day.Blocker.Kind != "reserve" || current.Result.Day.Completed == [3]int{} {
		t.Fatalf("plan comparison failed: %+v", draft)
	}
	after, _ := json.Marshal(s.w)
	if !bytes.Equal(before, after) {
		t.Fatal("API changed the live save")
	}
	// Other seats' jobs, finances, unannounced targets and future spending
	// must never affect the result, even indirectly through catch-up costs.
	for i := range s.w.Players {
		if i == 2 {
			continue
		}
		p := &s.w.Players[i]
		p.Metal = Capacity
		p.Jobs[0] = &Task{Index: 0, End: 8}
		p.Queues[0] = []int{2}
		p.Auto = [3]bool{true, true, true}
		p.TrainGoal = Squad{15}
		s.w.site(3 + 6*i).Owner = i
	}
	if !reflect.DeepEqual(call(action), draft) {
		t.Fatal("private data changed forecast")
	}
}

func BenchmarkOutlookBlocked(b *testing.B) {
	w := newWorld()
	w.Players[1].Reserve = Capacity
	b.ReportAllocs()
	for b.Loop() {
		simulateEconomy(w.economySnapshot(1), 1)
	}
}
