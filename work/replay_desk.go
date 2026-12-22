package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func deskRow(build func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Height(30), s.NoShrink(true), s.Align(s.Center)).Children(build)
}
func deskBtn(label string, fn func()) {
	ui.Button(label).Style(s.Grow(1), s.Height(28), s.FontSize(11), s.Padding(0, 5)).OnClick(fn)
}
func (a *application) deskTabs(cl *cell, k palette) {
	r := &cl.replay
	f := &r.ticket
	deskRow(func() {
		for i, name := range []string{"Order", "Trades", "Setup", "Journal"} {
			b := ui.Button(name).Style(s.Grow(1), s.Height(27), s.FontSize(11), s.Padding(0, 4))
			if f.page == i {
				b.Style(s.Background(k.chosen), s.TextColor(k.accent))
			}
			b.OnClick(func() { f.page = i; f.revision++; a.publishUI() })
		}
	})
}
func (a *application) deskBody(cl *cell, t *ui.Theme, k palette) {
	r := &cl.replay
	f := &r.ticket
	act := func(fn func()) { r.playing = false; a.on(cl, fn); f.revision++; cl.repaintData(); a.publishUI() }
	text := func(msg string) { ui.Text(msg).Style(s.TextColor(t.Text), s.FontSize(12)) }
	input := func(label string, dst *string) {
		deskRow(func() {
			ui.Text(label).Style(s.TextColor(t.TextMuted), s.Width(116), s.FontSize(11))
			v := ui.NewSignal(*dst)
			ui.TextInput(v).OnChange(func() { *dst = v.Peek() }).Label(label).Style(s.Grow(1), s.MinWidth(0), s.Background(k.field), s.FontSize(12), s.Height(28))
		})
	}
	number := func(v string) float64 {
		x, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return -1
		}
		return x
	}
	price := func() float64 { return cl.bars[len(cl.bars)-1].C }
	switch f.page {
	case 1:
		deskRow(func() {
			deskBtn("Close last", func() {
				act(func() {
					ps := r.sim.Positions
					if len(ps) > 0 {
						r.sim.close(ps[len(ps)-1].ID, price(), a.replayAt(), exitManual)
					}
				})
			})
			deskBtn("Close all", func() { act(a.replayFlatten) })
			deskBtn("Report", func() { act(func() { r.sim.ReportOpen = true }) })
		})
		input("Trail distance", &f.trail)
		history := "Hide chart history"
		if f.hideHistory {
			history = "Show chart history"
		}
		deskRow(func() { deskBtn(history, func() { act(func() { f.hideHistory = !f.hideHistory }) }) })
		if !r.sim.busy() {
			text("No open trades or orders")
		}
		for _, p := range r.sim.Positions {
			dir := "Buy"
			if p.Side < 0 {
				dir = "Sell"
			}
			text(fmt.Sprintf("#%d   %s   %.6g @ %g", p.ID, dir, p.Qty, p.Entry))
			text(fmt.Sprintf("SL %g    TP %g    Trail %g", p.SL, p.TP, p.Trail))
			deskRow(func() {
				deskBtn("BE", func() {
					act(func() {
						if !r.sim.setStop(p.ID, true, p.Entry, price()) {
							a.notify("Entry must be on the stop side", "")
						}
					})
				})
				deskBtn("50%", func() { act(func() { r.sim.halfClose(p.ID, price(), a.replayAt()) }) })
				deskBtn("Trail", func() {
					act(func() {
						if q := r.sim.position(p.ID); q != nil {
							if q.Trail > 0 {
								q.Trail = 0
							} else if d := number(f.trail); d > 0 {
								q.Trail = d
							}
						}
					})
				})
				deskBtn("Close", func() { act(func() { r.sim.close(p.ID, price(), a.replayAt(), exitManual) }) })
			})
		}
		for _, o := range r.sim.Orders {
			deskRow(func() {
				text(fmt.Sprintf("#%d   %s @ %g", o.ID, orderText(o.Kind, o.Side), o.Price))
				deskBtn("Cancel", func() { act(func() { r.sim.cancel(o.ID) }) })
			})
		}
	case 2:
		text("Sizing · " + []string{"Equity %", "Cash risk", "Lots"}[f.mode])
		deskRow(func() {
			for i, label := range []string{"Risk %", "Cash", "Lots"} {
				deskBtn(label, func() { act(func() { f.mode = i; f.risk = []string{"1", "100", "0.01"}[i] }) })
			}
		})
		input("Units per lot", &f.units)
		input("Fee % per side", &f.commission)
		input("Spread in price", &f.spread)
		deskRow(func() {
			deskBtn("Apply costs", func() {
				act(func() {
					rate, spread := number(f.commission), number(f.spread)
					if r.sim.busy() || len(r.sim.Trades) > 0 || rate < 0 || rate >= 100 || spread < 0 {
						a.notify("Check costs or start a fresh replay", "")
						return
					}
					r.sim.Costs = &replayCosts{rate / 100, spread}
				})
			})
			deskBtn("Save preset", func() { p := f.settings(); f.preset = &p; a.notify("Preset saved", "") })
			deskBtn("Use preset", func() {
				if f.preset != nil {
					act(func() { f.apply(*f.preset); f.page = 0 })
				}
			})
		})
		text("Active costs · " + r.sim.costLabel())
		deskRow(func() {
			deskBtn("Save replay", func() { act(a.saveReplay) })
			deskBtn("Load replay", func() { act(a.loadReplay) })
		})
	case 3:
		input("Session note", &f.note)
		text("The note is included in HTML and session files.")
		deskRow(func() {
			deskBtn("Chart PNG", func() { act(a.saveSnapshot) })
			deskBtn("Statement", func() { act(a.exportStatement) })
		})
		deskRow(func() {
			deskBtn("Excel", func() { act(func() { a.exportPaperTradingExcel(&r.sim, a.symbol) }) })
			deskBtn("CSV", func() { act(func() { a.replayCSV(&r.sim) }) })
		})
		deskRow(func() {
			deskBtn("News · live", func() { act(a.openNews) })
			deskBtn("Calendar · live", func() { act(a.openCalendar) })
		})
		text("News and calendar are outside replay time.")
		deskRow(func() {
			deskBtn("Save replay", func() { act(a.saveReplay) })
			deskBtn("Load replay", func() { act(a.loadReplay) })
		})
	}
}
func (a *application) deskFooter(cl *cell, t *ui.Theme, k palette) {
	r := &cl.replay
	f := &r.ticket
	line := modelValue(a, func() string {
		if len(cl.bars) == 0 || !r.active || r.cut >= len(r.full) {
			return ""
		}
		price := cl.bars[len(cl.bars)-1].C
		return fmt.Sprintf("Equity %.2f   ·   P/L %+.2f", r.sim.equity("", price), r.sim.unrealized("", price))
	})
	stamp := modelValue(a, func() string {
		if !r.active || r.cut >= len(r.full) {
			return ""
		}
		at := r.full[r.cut].T
		if r.subbed() {
			at = r.sub[r.subCut].T
		}
		return fmt.Sprintf("%s UTC   ·   %s   ·   %.1f×", time.UnixMilli(at).UTC().Format("02 Jan 15:04"), sessionBlock(at), a.replayRate())
	})
	ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Background(k.field), s.Padding(7, 9), s.Gap(5)).Children(func() {
		ui.Text(line.Get).Style(s.TextColor(t.Text), s.FontSize(12), s.FontWeight(600))
		ui.Text(stamp.Get).Style(s.TextColor(t.TextMuted), s.FontSize(11))
		deskRow(func() {
			step := func(by int) { a.on(cl, func() { r.playing = false; a.replayStep(by) }) }
			deskBtn("◀", func() { step(-1) })
			c := ui.Current()
			deskBtn("▶ / Ⅱ", func() { a.on(cl, func() { a.togglePlay(c.Now()) }) })
			deskBtn("▶|", func() { step(1) })
			deskBtn("Speed", func() {
				for i, v := range replaySpeeds {
					if v == a.replayRate() {
						a.set.ReplaySpeed = replaySpeeds[(i+1)%len(replaySpeeds)]
						break
					}
				}
				a.publishUI()
			})
			deskBtn("HTML", func() { a.on(cl, a.exportStatement) })
			deskBtn("↔", func() { f.wide = !f.wide; f.revision++; a.publishUI() })
		})
	})
}
