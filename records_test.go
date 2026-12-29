package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func recordWorld(t *testing.T) *World {
	t.Helper()
	w := startWorld()
	for i := range w.Players {
		w.Players[i].Auto = [3]bool{}
	}
	return w
}
func boardSeat(t *testing.T, b Board, id int) Standing {
	t.Helper()
	for _, r := range b.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("missing seat %d from period %d", id, b.Number)
	return Standing{}
}

func TestRankHistoryAndSeason(t *testing.T) {
	w := recordWorld(t)
	w.Accounts[3] = account{}
	w.site(3).Owner = 0
	w.site(9).Owner = 1
	// Each player controls one weekly objective and one ordinary station.
	w.site(6).Owner = 0
	w.site(12).Owner = 1
	w.site(15).Owner = 2
	p := &w.Players[0]
	if _, err := w.command(p, Action{Kind: "title", ID: 1}); err == nil {
		t.Fatal("locked medal")
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 3})
	step(w, Hour, false)
	run(t, w, p, Action{Kind: "title", ID: 4})
	p.reveal(Point{40, 40}, 5)
	w.site(15).Owner = -1
	w.site(15).HeldSince = w.Time
	for i := 0; i < 2; i++ {
		for range 2 {
			run(t, w, &w.Players[i], Action{Kind: "donate"})
		}
	}
	step(w, 5*Hour, true)
	before := w.records(0)
	if len(before.CurrentWeek.Rows) != 3 || before.CurrentWeek.Rows[0].Rank != 1 || before.CurrentWeek.Rows[1].Rank != 2 || before.CurrentWeek.Rows[2].Rank != 3 {
		t.Fatal("competition ranks or unclaimed seats", before.CurrentWeek)
	}
	if a := boardSeat(t, before.CurrentWeek, 0); a.Progress[1] != 1 || a.Progress[2] == 0 || a.Progress[3] != 1 || a.Progress[4] != 2 || a.Title != "拓荒工程师" {
		t.Fatal("tracks", a)
	}
	step(w, Week-w.Time, true)
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	if p.Totals.SignalParts != 2 || p.Score != 0 || w.Beacon != 0 {
		t.Fatal("beacon rollover")
	}
	first := w.records(0)
	if len(first.Weeks) != 1 || len(first.Seasons) != 0 || first.CurrentWeek.Number != 2 || first.CurrentSeason.Number != 1 {
		t.Fatal("initial boundaries")
	}
	if a := boardSeat(t, first.Weeks[0], 0); a.Honor != 168 || a.FocusHours != 168 || a.Progress[4] != 2 {
		t.Fatal("incorrect first week", a)
	}
	run(t, w, p, Action{Kind: "rename", Name: "新名字"})
	run(t, w, p, Action{Kind: "title", ID: 13})
	run(t, w, p, Action{Kind: "donate"})
	step(w, 3*Week, false)
	next := w.records(0)
	if len(next.Seasons) != 1 || next.CurrentSeason.Number != 2 || next.CurrentWeek.Number != 5 || next.Seasons[0].Signals != 1 {
		t.Fatal("season rollover")
	}
	if a := boardSeat(t, next.Weeks[3], 0); a.Name == p.Name || a.Title != medals[3].Name {
		t.Fatal("rewrote history")
	}
	if a := boardSeat(t, next.Seasons[0], 0); a.Honor != 4*168 || a.Progress[4] != 2 || a.Title != medals[12].Name || a.Name != p.Name {
		t.Fatal("season result", a)
	}
	if a := boardSeat(t, next.CurrentSeason, 0); a.Honor != 0 || a.Rank != 0 || a.Progress != (Progress{}) {
		t.Fatal("season not reset", a)
	}
	if p.Lv[3] != 2 || p.Lv[0] != 2 || p.Totals.SignalParts != 2 || w.site(3).Owner != 0 || p.Totals.Refunded+p.PendingRefund != 300 {
		t.Fatal("permanent state or failed donation")
	}
	step(w, 6*seasonLength, false)
	w = roundTripWorld(t, w)
	if len(w.Archive.Weeks) != recentWeeks || len(w.Archive.Seasons) != recentSeasons || w.Archive.Weeks[0].Number != 28 || w.Archive.Seasons[0].Number != 7 {
		t.Fatal("unbounded history")
	}
}
func TestRecordMigration(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	w.site(3).Owner = 0
	step(w, Week+Day, false)
	w.Archive = Archive{}
	// A legacy ordinary station earned the full 24 points on day 8.
	// Keep that day, then apply six ordinary days and the two rotations.
	p.Score = 24
	w.Version = 4
	data, _ := json.Marshal(w)
	current, old, err := decodeWorld(data)
	if err != nil || old != 4 {
		t.Fatal(err, old)
	}
	b := current.records(0)
	if b.CurrentWeek.From != w.Time || len(b.Weeks) != 0 || boardSeat(t, b.CurrentWeek, 0).Honor != p.Score || boardSeat(t, b.CurrentWeek, 0).Progress != (Progress{}) {
		t.Fatal("should not invent prior stats")
	}
	step(current, 3*Week-Day, false)
	migrated := roundTripWorld(t, current)
	if a := migrated.Archive.Seasons[0]; a.From != Week+Day || a.Number != 1 || a.Rows[0].Honor != 24+6*8+7*16+7*8 {
		t.Fatal("initial partial season", a)
	}
}
func TestRecordsAPIPrivate(t *testing.T) {
	w := recordWorld(t)
	s := server{w: w, speed: 1}
	w.LastMS = 0
	token := testBrowser(w, 0)
	mux := s.routes(http.NotFoundHandler())
	request := func(cookie bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://local/api/records", nil)
		if cookie {
			req.AddCookie(&http.Cookie{Name: "wgjx", Value: token})
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	if request(false).Code != 401 {
		t.Fatal("unguarded records")
	}
	res := request(true)
	if res.Code != 200 {
		t.Fatal("record API unavailable")
	}
	for _, hidden := range []string{token, w.Accounts[0].Username, w.Accounts[0].Browsers[0].Digest, "Metal", "Troops", "Buildings", "Logs", "Home", "Queues", "Power", "Sites", "Cooldown", "SearchTarget", "Mech"} {
		if strings.Contains(res.Body.String(), hidden) {
			t.Fatal("private state in ranking")
		}
	}
	var board Records
	if err := json.Unmarshal(res.Body.Bytes(), &board); err != nil || !reflect.DeepEqual(board, w.records(0)) {
		t.Fatal("records mismatch", err)
	}
}
