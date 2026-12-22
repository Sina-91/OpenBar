package main

import (
	"candle/market"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"
)

type replayCosts struct{ Rate, Spread float64 }

func (a *paperAccount) cost(price float64) float64 {
	if a.Costs == nil {
		return price * paperFeeRate
	}
	return price*a.Costs.Rate + a.Costs.Spread/2
}
func (a *paperAccount) costLabel() string {
	if a.Costs == nil {
		return "0.04%"
	}
	return fmt.Sprintf("%g%% + spread %g", 100*a.Costs.Rate, a.Costs.Spread)
}

type replayPreset struct {
	Mode                       int
	Risk, Units, SL, TP, Entry string
	Locked                     bool
	Ratio                      float64
}

func (f *replayTicket) settings() replayPreset {
	return replayPreset{f.mode, f.risk, f.units, f.sl, f.tp, f.entry, f.locked, f.ratio}
}
func (f *replayTicket) apply(p replayPreset) {
	f.mode, f.risk, f.units, f.sl, f.tp, f.entry, f.locked, f.ratio = p.Mode, p.Risk, p.Units, p.SL, p.TP, p.Entry, p.Locked, p.Ratio
	f.visual = false
	f.revision++
}

type replaySession struct {
	Version                      int
	Symbol, Interval, Step, Note string
	At                           int64
	Sim                          paperAccount
	History                      []replayFrame
	Draft                        replayPreset
	Preset                       *replayPreset
	Sub                          []market.Bar
	Index                        int
}

func (a *application) saveReplay() {
	r := &a.replay
	if a.sharing.saveFile == nil || !r.active || r.stepping || r.restoring() {
		return
	}
	r.playing = false
	r.remember(a.replayAt())
	data, err := json.Marshal(replaySession{1, a.symbol, a.interval, r.step, r.ticket.note, r.full[r.cut].T, r.sim, r.history, r.ticket.settings(), r.ticket.preset, r.sub, r.subCut})
	if err == nil {
		var path string
		path, err = a.sharing.saveFile("Replay-"+time.Now().Format("20060102-150405")+".json", data)
		if path != "" && err == nil {
			a.notify("Saved · "+path, "")
		}
	}
	if err != nil {
		a.notify(err.Error(), "")
	}
}
func (a *application) loadReplay() {
	r := &a.replay
	if a.sharing.openFile == nil || !r.active || r.stepping || r.restoring() {
		return
	}
	r.playing = false
	if r.sim.busy() || len(r.sim.Trades) > 0 {
		a.notify("Load in a fresh replay", "")
		return
	}
	data, err := a.sharing.openFile()
	if err == nil && len(data) > 0 {
		err = a.restoreSession(data)
	}
	if err != nil {
		a.notify(err.Error(), "")
	}
}
func (a *application) restoreSession(data []byte) error {
	var d replaySession
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	r := &a.replay
	bad := fmt.Errorf("Invalid replay session")
	if !r.active || d.Version != 1 || d.Sim.Initial <= 0 || len(d.Sim.Curve) == 0 || !slices.Contains(paperLeverages, d.Sim.Leverage) {
		return bad
	}
	if d.Symbol != a.symbol || d.Interval != a.interval {
		return fmt.Errorf("Open %s · %s in Replay first", d.Symbol, d.Interval)
	}
	i := sort.Search(len(r.full), func(i int) bool { return r.full[i].T >= d.At })
	if i >= len(r.full) || r.full[i].T != d.At {
		return fmt.Errorf("Load more chart history first")
	}
	if d.Draft.Mode < 0 || d.Draft.Mode > 2 || d.Preset != nil && (d.Preset.Mode < 0 || d.Preset.Mode > 2) {
		return bad
	}
	if c := d.Sim.Costs; c != nil && (c.Rate < 0 || c.Rate >= 1 || c.Spread < 0) {
		return bad
	}
	prev := int64(math.MinInt64)
	for _, h := range d.History {
		if h.At <= prev || h.Closed < 0 || h.Closed > len(d.Sim.Trades) || h.Points < 1 || h.Points > len(d.Sim.Curve) {
			return bad
		}
		prev = h.At
	}
	if len(d.Sub) > 0 && d.Sub[0].T < r.full[0].T {
		return fmt.Errorf("Load earlier bars first")
	}
	if len(d.Sub) > 0 {
		if _, ok := intervalOf(d.Step); !ok || d.Index < 0 || d.Index >= len(d.Sub) || d.Sub[d.Index].T < d.At || d.Sub[d.Index].T > r.barEnd(i) || !slices.IsSortedFunc(d.Sub, func(a, b market.Bar) int { return int(a.T - b.T) }) {
			return bad
		}
	}
	r.sim, r.history, r.cut = d.Sim, d.History, i
	r.ticket = newReplayTicket(&r.sim)
	r.ticket.apply(d.Draft)
	r.ticket.note, r.ticket.preset = d.Note, d.Preset
	if c := r.sim.Costs; c != nil {
		r.ticket.commission = levelString(c.Rate * 100)
		r.ticket.spread = levelString(c.Spread)
	}
	r.sub, r.subCut, r.step = d.Sub, d.Index, d.Step
	r.stepGen++
	a.bars = slices.Clone(r.full[:i+1])
	if r.subbed() {
		a.showSub()
	}
	a.view.offset, a.scale = a.home(), prices{}
	a.syncReplays()
	a.cell.repaintData()
	a.publishUI()
	return nil
}

func (a *paperAccount) halfClose(id int, price float64, at int64) {
	p := a.position(id)
	if p == nil || !validPrice(price) {
		return
	}
	p.Qty /= 2
	p.Fee /= 2
	rest := *p
	a.Seq++
	rest.ID = a.Seq
	a.Positions = append(a.Positions, rest)
	a.close(id, price, at, exitManual)
}
