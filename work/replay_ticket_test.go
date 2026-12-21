package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	if !tt.HasText("止损") {
		t.Fatal(tt.Texts())
	}
	a.replay.ticket.capital = "5000"
	a.replay.ticket.leverage = "10"
	a.replay.ticket.sl = "1"
	click(t, tt, "买")
	if a.replay.sim.Initial != 5000 || a.replay.sim.Leverage != 10 || len(a.replay.sim.Positions) != 1 || a.replay.sim.Positions[0].SL != 1 || a.modalOpen() {
		t.Fatal("ticket did not submit")
	}
	press(tt, ui.Alt, ui.KeyJ)
	tt.Frame()
	if !a.replay.ticket.open {
		t.Fatal("ticket shortcut")
	}
}
