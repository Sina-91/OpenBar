package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"candle/lang"
	"candle/market"
)

func TestBracketExecution(t *testing.T) {
	for _, c := range []struct {
		side      int
		entry, sl string
		kind      orderKind
		bar       market.Bar
		why       paperExit
	}{
		{1, "95", "90", orderLimit, market.Bar{T: 2, O: 100, H: 107, L: 89, C: 106}, exitStop},
		{-1, "105", "110", orderLimit, market.Bar{T: 2, O: 100, H: 107, L: 92, C: 94}, exitTarget},
		{1, "105", "100", orderStop, market.Bar{T: 2, O: 102, H: 116, L: 101, C: 109}, exitTarget},
		{-1, "95", "100", orderStop, market.Bar{T: 2, O: 98, H: 99, L: 83, C: 86}, exitTarget},
	} {
		a := newPaperAccount(10000, 10)
		if err := a.submitPlan(replayTicket{entry: c.entry, sl: c.sl, risk: "1"}, c.side, 100, 1); err != "" || len(a.Orders) != 1 || a.Orders[0].Kind != c.kind || len(a.Positions) != 0 {
			t.Fatalf("queue: %s %+v", err, a)
		}
		a.onBar("", c.bar)
		if len(a.Orders) != 0 || len(a.Trades) != 1 || a.Trades[0].Why != c.why {
			t.Fatalf("fill %+v", a)
		}
		if c.why == exitStop && math.Abs(a.Trades[0].PnL+100) > 1e-8 {
			t.Fatalf("risk %+v", a.Trades)
		}
	}
}

func TestReplayRiskAndReports(t *testing.T) {
	a := newPaperAccount(10000, 5)
	for _, f := range []replayTicket{{entry: "90", sl: "91", risk: "1"}, {sl: "90", risk: "NaN"}, {sl: "90", risk: "1", tp: "95"}} {
		if a.submitPlan(f, 1, 100, 1) == "" || a.busy() {
			t.Fatal("invalid plan accepted")
		}
	}
	for i, exit := range []float64{90, 90, 120} {
		at := time.Date(2026, 1, 31+i, 12, 0, 0, 0, time.Local).UnixMilli()
		if a.submitPlan(replayTicket{sl: "90", risk: "1"}, 1, 100, at) != "" {
			t.Fatal("plan")
		}
		a.onBar("", market.Bar{T: at + 60000, O: 100, H: max(100, exit), L: min(100, exit), C: exit})
	}
	ss := replayAnalysis(&a, paperTradeSheets(&a, "BTCUSDT", false, a.stats("", 100)))
	if len(ss) != 8 || len(ss[5].Rows) != 4 || len(ss[6].Rows) != 3 || len(ss[7].Rows) != 3 || ss[6].Rows[1][8] != 2 || math.Abs(ss[1].Rows[1][15].(float64)+1) > 1e-8 {
		t.Fatal(ss)
	}
	data, e := buildXLSX(ss)
	if e != nil {
		t.Fatal(e)
	}
	if month := readXLSXSheet(t, data, 8); month["B2"].text != "1" || month["B3"].text != "2" {
		t.Fatal("monthly count")
	}
}

func TestReplayTicketUI(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	click(t, tt, "回放")
	tt.ClickAt(testPoint(barX(a, len(a.bars)-80), chartTop(a)+200))
	tt.Frame()
	tt.Frame()
	click(t, tt, "回放统计")
	var saved string
	a.saveCSV = func(name string, b []byte) (string, error) { saved = string(b); return "", nil }
	click(t, tt, "CSV")
	if !strings.Contains(saved, "SL,TP") {
		t.Fatal(saved)
	}
	click(t, tt, "回放下单")
	if !tt.HasText("SL") {
		t.Fatal(tt.Texts())
	}
	a.replay.ticket.capital = "5000"
	a.replay.ticket.leverage = "10"
	a.replay.ticket.sl = "1"
	click(t, tt, "买")
	if a.replay.sim.Initial != 5000 || a.replay.sim.Leverage != 10 || len(a.replay.sim.Positions) != 1 || a.replay.sim.Positions[0].SL != 1 || a.modalOpen() {
		t.Fatal("ticket did not submit")
	}
	click(t, tt, "收起委托")
	click(t, tt, "展开委托")
	if !a.replay.ticket.open {
		t.Fatal("ticket restore")
	}
}
func TestVisualReplayDrag(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	click(t, tt, "回放")
	tt.ClickAt(testPoint(barX(a, len(a.bars)-80), chartTop(a)+200))
	tt.Frame()
	tt.Frame()
	if !a.replay.ticket.open || a.modalOpen() {
		t.Fatal("expected floating order panel")
	}
	click(t, tt, "Visual")
	shot(t, tt, "visual")
	for _, part := range []paperPart{partEntry, partPlanSL, partPlanTP} {
		found := false
		for _, h := range a.paperHits {
			if h.part != part || h.r.H < 15 {
				continue
			}
			found = true
			f := a.replay.ticket
			dragPlot(tt, a, h.r.X+h.r.W/2, h.r.Y+10, 0, 9)
			tt.Frame()
			if f.entry == a.replay.ticket.entry && f.sl == a.replay.ticket.sl && f.tp == a.replay.ticket.tp {
				t.Fatalf("drag failed %v %+v", h, a.replay.ticket)
			}
			break
		}
		if !found {
			t.Fatalf("no handle %d %+v", part, a.paperHits)
		}
	}
	if a.replay.sim.busy() {
		t.Fatal("drag submitted")
	}
	a.replay.ticket.risk = "0.01"
	click(t, tt, "买")
	if len(a.replay.sim.Orders) != 1 {
		t.Fatalf("missing order %+v", a.replay.ticket)
	}
	old := a.replay.sim.Orders[0]
	for _, h := range a.paperHits {
		if h.id == old.ID && h.part == partPlanTP && h.r.H > 15 {
			dragPlot(tt, a, h.r.X+h.r.W/2, h.r.Y+10, 0, 10)
			break
		}
	}
	if a.replay.sim.Orders[0].TP == old.TP {
		t.Fatal("pending TP")
	}
	click(t, tt, "步进")
}

func TestVisualEnglishWindow(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a := testApp()
	tt := newTester(a, true)
	click(t, tt, "Replay")
	tt.ClickAt(testPoint(barX(a, len(a.bars)-80), chartTop(a)+200))
	tt.Frame()
	tt.Frame()
	click(t, tt, "Visual")
	tt.MoveTo(testPoint(1319, 819))
	tt.Frame()
	shot(t, tt, "Replay-Visual")
	before := a.replay.ticket
	click(t, tt, "Reverse")
	e, sl, tp := a.replay.ticket.levels()
	if sl <= e || tp >= e || before.entry != a.replay.ticket.entry {
		t.Fatal("reverse")
	}
	for _, s := range tt.Texts() {
		if han(s) {
			t.Fatal(s)
		}
	}
	click(t, tt, "Visual")
	if a.replay.ticket.visual {
		t.Fatal("visual toggle")
	}
}
