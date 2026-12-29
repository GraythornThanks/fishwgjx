package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

var officeZone = time.FixedZone("UTC+8", 8*60*60)

// State Council annual holiday notices (国办发明电〔2025〕7号、〔2026〕10号).
// Explicit working weekends take precedence over the ordinary Monday–Friday week.
type workCalendar map[string]bool

func officeCalendar() workCalendar {
	cal := make(workCalendar)
	for _, span := range [][2]string{
		{"2026-01-01", "2026-01-03"}, {"2026-02-15", "2026-02-23"},
		{"2026-04-04", "2026-04-06"}, {"2026-05-01", "2026-05-05"},
		{"2026-06-19", "2026-06-21"}, {"2026-09-25", "2026-09-27"},
		{"2026-10-01", "2026-10-07"},
		{"2027-01-01", "2027-01-03"}, {"2027-02-05", "2027-02-13"},
		{"2027-04-03", "2027-04-05"}, {"2027-05-01", "2027-05-05"},
		{"2027-06-09", "2027-06-09"}, {"2027-09-15", "2027-09-15"},
		{"2027-10-01", "2027-10-07"},
	} {
		start, _ := time.Parse(time.DateOnly, span[0])
		end, _ := time.Parse(time.DateOnly, span[1])
		for t := start; !t.After(end); t = t.AddDate(0, 0, 1) {
			cal[t.Format(time.DateOnly)] = false
		}
	}
	for _, day := range []string{
		"2026-01-04", "2026-02-14", "2026-02-28", "2026-05-09", "2026-09-20", "2026-10-10",
		"2027-01-31", "2027-02-14", "2027-05-08", "2027-09-26", "2027-10-09",
	} {
		cal[day] = true
	}
	return cal
}

func loadCalendar(db string) (workCalendar, error) {
	cal := officeCalendar()
	if db == ":memory:" {
		return cal, nil
	}
	data, err := os.ReadFile(db + ".calendar.json")
	if errors.Is(err, os.ErrNotExist) {
		return cal, nil
	}
	if err != nil {
		return nil, err
	}
	var overrides map[string]*bool
	if json.Unmarshal(data, &overrides) != nil || overrides == nil {
		return nil, errors.New("工作日历应为日期与布尔值组成的 JSON 对象")
	}
	for day, work := range overrides {
		if _, err := time.Parse(time.DateOnly, day); err != nil || work == nil {
			return nil, fmt.Errorf("工作日历格式错误 %q，请使用 YYYY-MM-DD 和 true 或 false", day)
		}
		cal[day] = *work
	}
	return cal, nil
}

type raidWindow struct {
	Open          bool
	Reason        string
	Now, ChangeAt int64
}

func (c workCalendar) working(t time.Time) bool {
	day := t.Format(time.DateOnly)
	if work, ok := c[day]; ok {
		return work
	}
	switch day[5:] {
	case "01-01", "05-01", "05-02", "10-01", "10-02", "10-03":
		return false
	}
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
}

func (c workCalendar) window(ms int64) raidWindow {
	t := time.UnixMilli(ms).In(officeZone)
	start := time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, officeZone)
	window := raidWindow{Now: ms, Reason: "下班保护"}
	work := c.working(t)
	if work && t.Hour() >= 8 && t.Hour() < 18 {
		window.Open, window.Reason = true, "可潜入"
		window.ChangeAt = start.Add(10 * time.Hour).UnixMilli()
		return window
	}
	if !work {
		window.Reason = "休息日保护"
		if _, listed := c[t.Format(time.DateOnly)]; listed {
			window.Reason = "节假日保护"
		}
	}
	for !start.After(t) || !c.working(start) {
		start = start.AddDate(0, 0, 1)
	}
	window.ChangeAt = start.UnixMilli()
	return window
}
