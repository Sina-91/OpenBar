package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

func deskTestApp() *application {
	a := testApp()
	a.bars = fakeBars(80, 60000)
	for i := range a.bars {
		b := &a.bars[i]
		b.O, b.H, b.L, b.C = 100, 101, 99, 100
	}
	a.set.Paper.Size = .25
	a.cutAt(20)
	return a
}
func TestReplayRewindTimeline(t *testing.T) {
	a := deskTestApp()
	r := &a.replay
	a.replayOrder(1)
	first := r.sim.Positions[0]
	cash := r.sim.Cash
	a.replayStep(3)
	a.replayOrder(-1)
	a.replayStep(2)
	a.replayFlatten()
	a.replayStep(1)
	if len(r.sim.Trades) != 2 {
		t.Fatal("exits")
	}
	a.replayStep(-2)
	if len(r.sim.Positions) != 2 || len(r.sim.Trades) != 0 {
		t.Fatal("rewind exits")
	}
	a.startPicking()
	a.set.Paper.Size = .25
	a.cutAt(20)
	if len(r.sim.Positions) != 1 || r.sim.Positions[0] != first || cash != r.sim.Cash {
		t.Fatal("rewind to entry", r.sim)
	}
	a.replayStep(-1)
	if r.sim.busy() || len(r.sim.Trades) > 0 || r.sim.Cash != r.sim.Initial || len(r.sim.Curve) != 1 || r.sim.MaxDDPct != 0 {
		t.Fatal("phantom trade", r.sim)
	}
	a.replayStep(10)
	if r.sim.busy() || len(r.sim.Trades) > 0 {
		t.Fatal("erased trade came back")
	}
}
func TestReplayRestoreOrderAndReport(t *testing.T) {
	a := deskTestApp()
	r := &a.replay
	r.sim.Costs = &replayCosts{.001, .04}
	r.full[23].L = 94
	r.full[25].H = 106
	if s := r.sim.submitPlan(replayTicket{entry: "95", sl: "90", risk: "1"}, 1, 100, a.replayAt()); s != "" {
		t.Fatal(s)
	}
	a.replayStep(6)
	if len(r.sim.Trades) != 1 {
		t.Fatal("target")
	}
	var data []byte
	a.sharing.saveFile = func(_ string, b []byte) (string, error) { data = b; return "", nil }
	a.saveReplay()
	b := deskTestApp()
	b.replay.full[23].L = 94
	b.replay.full[25].H = 106
	if err := b.restoreSession(data); err != nil {
		t.Fatal(err)
	}
	b.replayStep(-2)
	if len(b.replay.sim.Positions) != 1 || len(b.replay.sim.Trades) > 0 {
		t.Fatal("reopen")
	}
	b.replayStep(-2)
	if len(b.replay.sim.Orders) != 1 || len(b.replay.sim.Positions) > 0 {
		t.Fatal("restore pending")
	}
	b.replayStep(3)
	if len(b.replay.sim.Trades) != 1 || b.replay.sim.Trades[0] != r.sim.Trades[0] {
		t.Fatal("re-fill mismatch")
	}
	b.replay.ticket.note = "<script>bad</script>"
	report := string(b.replay.statement("BTCUSDT", "1m", b.replayAt(), 100))
	if strings.Contains(report, "<script>") || !strings.Contains(report, "Closed Transactions") || !strings.Contains(report, "Working Orders") {
		t.Fatal("statement")
	}
	b.replayStep(-6)
	if b.replay.sim.busy() {
		t.Fatal("order survived placement")
	}
}
func TestReplayPartialAndCosts(t *testing.T) {
	a := deskTestApp()
	r := &a.replay
	r.sim.Costs = &replayCosts{0, .10}
	if err := r.sim.submitPlan(replayTicket{risk: "2", mode: 2, units: "5", sl: "90"}, 1, 100, a.replayAt()); err != "" {
		t.Fatal(err)
	}
	a.replayStep(1)
	r.sim.halfClose(r.sim.Positions[0].ID, 102, a.replayAt())
	if len(r.sim.Positions) != 1 || r.sim.Positions[0].Qty != 5 || math.Abs(r.sim.Trades[0].PnL-9.5) > 1e-6 {
		t.Fatal(r.sim)
	}
	a.replayStep(-1)
	if r.sim.Positions[0].Qty != 10 || len(r.sim.Trades) > 0 {
		t.Fatal("rewind partial")
	}
}
func TestReplayStatementExample(t *testing.T) {
	dst := os.Getenv("OPENBAR_SAMPLE")
	if dst == "" {
		t.Skip()
	}
	a := deskTestApp()
	r := &a.replay
	for j := range r.full {
		r.full[j].T += 1767225600000
	}
	for i, exit := range []float64{104, 98, 104, 104, 98, 98, 104, 104} {
		side := 1 - 2*(i%2)
		r.sim.submitPlan(replayTicket{sl: levelString(100 - 2*float64(side)), risk: "1"}, side, 100, a.replayAt())
		a.replayStep(2)
		r.sim.closeAll("", 0, 100+(exit-100)*float64(side), a.replayAt(), exitManual)
		a.replayStep(1)
	}
	r.sim.submitPlan(replayTicket{sl: "98", risk: "1"}, 1, 100, a.replayAt())
	r.sim.submitPlan(replayTicket{entry: "105", sl: "108", risk: "1"}, -1, 100, a.replayAt())
	r.ticket.note = "EXAMPLE ONLY. Synthetic prices and fills for testing the statement layout."
	if err := os.WriteFile(dst, r.statement("DEMO", "1m", a.replayAt(), 101), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReplayDeskControls(t *testing.T) {
	a := deskTestApp()
	tt := newTester(a, true)
	tt.Frame()
	tt.Frame()
	var report string
	a.saveHTML = func(name string, data []byte) (string, error) { report = string(data); return "", nil }
	click(t, tt, "HTML")
	if !strings.Contains(report, "Detailed Statement") {
		t.Fatal("missing HTML")
	}
	click(t, tt, "Setup")
	click(t, tt, "Cash")
	if a.replay.ticket.mode != 1 {
		t.Fatal("cash mode")
	}
	click(t, tt, "Apply costs")
	if a.replay.sim.Costs == nil {
		t.Fatal("fees")
	}
	click(t, tt, "Journal")
	click(t, tt, "Statement")
	click(t, tt, "Order")
	click(t, tt, "Visual")
	click(t, tt, "Lock R")
	if !a.replay.ticket.locked {
		t.Fatal("lock")
	}
	click(t, tt, "Trades")
	click(t, tt, "Hide chart history")
	if !a.replay.ticket.hideHistory {
		t.Fatal("toggle history")
	}
}
