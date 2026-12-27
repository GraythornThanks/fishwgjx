package main

import (
	"errors"
	"slices"
)

type blockedTile struct {
	Point
	error
}

type Preview struct {
	Alternative         *March        `json:",omitempty"`
	ExpansionDelay      int           `json:",omitempty"`
	Home                *HomePreview  `json:",omitempty"`
	Route               []Point       `json:",omitempty"`
	Layout              []LayoutPiece `json:"Layout,omitempty"`
	Forecast            *Forecast
	March               *March
	OK                  bool
	Reason              string
	Blocked             *Point
	Cost, Refund, Count int
}

// The preview never calls issue(), increments a sequence, logs to a real
// player, reveals fog or consumes metal. The order is revalidated on submit.
func (w *World) preview(id int, a Action) Preview {
	if a.Seat != 0 && a.Seat != id+1 {
		return Preview{Reason: "席位已改变，请重新登录"}
	}
	v := Preview{Count: 1}
	sim := *w
	p := &sim.Players[id]
	p.Seen = slices.Clone(p.Seen)
	var err error
	switch a.Kind {
	case "recon":
		v.Route, err = w.planRecon(p, a.Waypoints.list())
		v.Count = len(v.Route)
	case "defense":
		v.March, err = w.defensePlan(p, a.Index)
		if err == nil {
			v.Forecast = w.defenseForecast(p, v.March)
		}
	case "dispatch":
		v.March, err = w.marchPlan(&w.Players[id], a, true)
		if err == nil && !a.AvoidFire {
			v.Alternative = w.coveredAlternative(p, v.March)
		}
		if err == nil && v.March.Exchange == 0 && (v.March.Kind == "relay" || v.March.Kind == "pvp") {
			v.ExpansionDelay = expansionDelay(w.lands(p) + 1)
		}
		if err == nil && v.March.Enemy < 0 {
			v.Forecast = w.forecast(p, v.March)
		}

	case "build", "relocate", "convert", "remove":
		if a.Kind == "build" {
			if a.Item == "wall" && a.To.valid() && a.At.valid() {
				v.Count = dist(a.At, a.To) + 1
			}
			v.Cost = catalog[a.Item].Price * v.Count
		}
		if a.Kind == "remove" {
			if b := p.building(a.ID); b != nil {
				v.Refund = b.Paid / 2
			}
		}
		_, err = sim.edit(p, a)
	case "applyHome":
		v.Count = 0
		_, err = sim.applyHome(p, a, &v)
	case "rebuild":
		v.Count = 0
		_, err = sim.rebuild(p, a, &v)
	default:
		return Preview{Reason: "该操作不支持预览"}
	}
	v.OK = err == nil
	if err != nil {
		v.Reason = err.Error()
		var blocked *blockedTile
		if errors.As(err, &blocked) {
			v.Blocked = &blocked.Point
		}
	}
	return v
}
