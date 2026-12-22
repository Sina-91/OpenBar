package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

type replayTicket struct {
	hideHistory                            bool
	page, mode                             int
	wide, locked                           bool
	ratio                                  float64
	units, commission, spread, trail, note string
	preset                                 *replayPreset
	open, visual                           bool
	x, y                                   float64
	revision                               int
	err                                    string
	entry, sl, tp, risk                    string
	capital, leverage                      string
}

func newReplayTicket(sim *paperAccount) replayTicket {
	return replayTicket{units: "1", commission: "0.04", spread: "0", trail: "1", open: true, x: .02, y: .24, risk: "1", capital: fmt.Sprint(sim.Initial), leverage: fmt.Sprint(sim.Leverage)}
}

func (a *application) openReplayTicket() {
	r := &a.replay
	r.sim.ReportOpen = false
	r.ticket.open = true
	a.publishUI()
}

func (a *paperAccount) planRisk(entry, sl float64) float64 {
	return math.Abs(entry-sl) + a.cost(entry) + a.cost(sl)
}

func (a *paperAccount) attachPlan(sl, tp float64) paperPosition {
	p := &a.Positions[len(a.Positions)-1]
	p.SL, p.TP, p.PlanSL, p.PlanTP = sl, tp, sl, tp
	return *p
}

// A blank entry requests a market fill. A price always queues a pending order.
func (a *paperAccount) submitPlan(f replayTicket, side int, mark float64, at int64) string {
	number := func(s string) float64 { v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64); return v }
	entry, sl, tp, risk := number(f.entry), number(f.sl), number(f.tp), number(f.risk)
	market := strings.TrimSpace(f.entry) == ""
	if market {
		entry = mark
	}
	if strings.TrimSpace(f.tp) == "" {
		tp = entry + 2*(entry-sl)
	}
	if !validPrice(mark) || !validPrice(entry) || !validPrice(sl) || !validPrice(tp) || !validPrice(risk) || (f.mode == 0 && risk > 100) || (side != 1 && side != -1) || !stopFits(side, true, sl, entry) || !stopFits(side, false, tp, entry) || (!market && entry == mark) {
		return lang.T("请检查方向、价格和风险比例")
	}
	original := a
	if !a.busy() && len(a.Trades) == 0 && f.capital != "" {
		capital, lev := number(f.capital), number(f.leverage)
		if !validPrice(capital) || !slices.Contains(paperLeverages, lev) {
			return lang.T("请检查初始资金和杠杆")
		}
		if capital != a.Initial || lev != a.Leverage {
			next := newPaperAccount(capital, lev)
			next.Costs = a.Costs
			a = &next
		}
	}
	qty := a.equity("", mark) * (risk / 100) / a.planRisk(entry, sl)
	if f.mode == 1 {
		qty = risk / a.planRisk(entry, sl)
	} else if f.mode == 2 {
		qty = risk * number(f.units)
	}
	if !validPrice(qty) || qty*entry < 1e-6 || qty*(entry+a.cost(entry)) > a.buyingPower("", mark) {
		return lang.T("可用保证金不够，开不了新仓")
	}
	if market {
		if !a.fill("", side, qty, mark, at) {
			return lang.T("可用保证金不够，开不了新仓")
		}
		a.attachPlan(sl, tp)
	} else {
		kind := orderLimit
		if float64(side)*(entry-mark) > 0 {
			kind = orderStop
		}
		a.Seq++
		a.Orders = append(a.Orders, paperOrder{ID: a.Seq, Kind: kind, Side: side, Qty: qty, Price: entry, Placed: at, SL: sl, TP: tp})
	}
	if a != original {
		*original = *a
	}
	return ""
}

func (a *application) replayWindow(t *ui.Theme, k palette, cl *cell) {
	r := &cl.replay
	f := &r.ticket
	type state struct {
		visible, open, visual, fresh bool
		rev, n, positions            int
	}
	tradeRegion(a, func() state {
		return state{r.active && !r.picking && r.lead == nil && !r.restoring() && cl == a.activeCell() && len(cl.bars) > 0, f.open, f.visual, !r.sim.busy() && len(r.sim.Trades) == 0, f.revision, len(r.sim.Orders), len(r.sim.Positions)}
	}, func() {
		if !r.active || r.picking || r.lead != nil || r.restoring() || cl != a.activeCell() || len(cl.bars) == 0 {
			return
		}
		a.floatingBar(t, k, "replay-orders", &f.x, &f.y, lang.T("拖动委托窗口"), func(grip func()) {
			if !f.open {
				ui.Row().Style(s.Background(k.field), s.Radius(7), s.Align(s.Center)).Children(func() {
					grip()
					ui.Button(lang.T("回放下单")).Label(lang.T("展开委托")).OnClick(func() { f.open = true; a.publishUI() })
				})
				return
			}
			size := ui.Current().Size()
			h := float32(428)
			width := float32(292)
			if f.wide {
				width = 372
				h += 64
			}
			if !r.sim.busy() && len(r.sim.Trades) == 0 {
				h += 36
			}
			h += float32(min(3, len(r.sim.Orders))) * 32
			ui.Column().Key("order-window").Label(lang.T("回放委托窗口")).Style(s.Width(width), s.Height(func() float32 { return min(h, max(120, size.Get().Height-210)) }), s.Radius(10), s.Background(k.bg), s.BorderWidth(1), s.BorderColor(k.line), s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, .24)})).Children(func() {
				ui.Row().Style(s.Height(38), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					grip()
					ui.Text(lang.T("回放下单")).Style(s.Grow(1), s.FontWeight(600), s.FontSize(12), s.TextColor(t.Text))
					label := "Visual"
					if f.visual {
						label = "✓ Visual"
					}
					ui.Button(label).Key("replay-visual").Label("Visual").Tooltip(lang.T("拖动图中价位")).OnClick(func() {
						r.playing = false
						f.err = ""
						if !f.visual {
							a.on(cl, func() { a.seedVisual(1) })
						}
						f.visual = !f.visual
						a.publishUI()
					})
					ui.Button("−").Label(lang.T("收起委托")).OnClick(func() { f.open = false; a.publishUI() })
				})
				a.deskTabs(cl, k)
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(3, 10), s.Gap(6)).Children(func() {
						if f.page != 0 {
							a.deskBody(cl, t, k)
							return
						}
						field := func(key, label, placeholder string, val *string, col s.Color) {
							ui.Row().Style(s.Height(29), s.Align(s.Center), s.Gap(4)).Children(func() {
								ui.Text(lang.T(label)).Style(s.Width(68), s.TextColor(col), s.FontSize(12))
								v := ui.NewSignal(*val)
								ui.TextInput(v).Placeholder(lang.T(placeholder)).OnChange(func() { *val = v.Peek(); f.err = ""; r.playing = false; a.publishUI() }).Key("plan-"+key).Label(lang.T(label)).Style(s.Grow(1), s.MinWidth(0), s.Height(28), s.Background(k.field), s.FontSize(12), s.FontFeatures("tnum"))
							})
						}
						field("entry", "入场价", "市价留空", &f.entry, k.accent)
						field("sl", "SL", "—", &f.sl, k.down)
						field("tp", "TP", "目标留空", &f.tp, k.up)
						field("risk", []string{"权益风险", "Cash", "Lots"}[f.mode], "1", &f.risk, t.Text)
						if !r.sim.busy() && len(r.sim.Trades) == 0 {
							ui.Row().Style(s.Height(30), s.Align(s.Center), s.Gap(5)).Children(func() {
								for _, opt := range []struct {
									name string
									dst  *string
								}{{"初始资金", &f.capital}, {"杠杆", &f.leverage}} {
									ui.Text(lang.T(opt.name)).Style(s.TextColor(t.TextMuted), s.FontSize(11))
									v := ui.NewSignal(*opt.dst)
									ui.TextInput(v).OnChange(func() { *opt.dst = v.Peek(); f.err = ""; a.publishUI() }).Label(lang.T(opt.name)).Style(s.Grow(1), s.MinWidth(0), s.Height(27), s.FontSize(11), s.Background(k.field))
								}
							})
						}
						deskRow(func() {
							deskBtn("Market", func() { f.visual = false; f.entry = ""; f.err = ""; f.revision++; a.publishUI() })
							deskBtn("Pending", func() {
								r.playing = false
								a.on(cl, func() { a.seedVisual(1) })
								f.visual = true
								f.revision++
								a.publishUI()
							})
							lock := "Lock R"
							if f.locked {
								lock = "Unlock R"
							}
							deskBtn(lock, func() {
								if !f.locked {
									e, sl, tp := f.levels()
									if e <= 0 || sl <= 0 || tp <= 0 || (sl-e)*(tp-e) >= 0 {
										a.notify("Set visual levels first", "")
										return
									}
									f.ratio = math.Abs((tp - e) / (e - sl))
								}
								f.locked = !f.locked
								f.revision++
								a.publishUI()
							})
						})
						submit := func(side int) {
							if !r.active || len(cl.bars) == 0 || r.stepping || r.restoring() {
								return
							}
							r.playing = false
							a.on(cl, func() {
								if f.visual {
									e, sl, tp := f.levels()
									if e <= 0 || sl <= 0 || tp <= 0 {
										f.err = lang.T("请检查方向、价格和风险比例")
										return
									}
								}
								f.err = r.sim.submitPlan(*f, side, cl.bars[len(cl.bars)-1].C, a.replayAt())
							})
							if f.err == "" {
								f.visual = false
								f.locked = false
								f.entry = ""
								f.sl = ""
								f.tp = ""
							}
							f.revision++
							a.publishUI()
						}
						ui.Row().Style(s.Height(30), s.Gap(6)).Children(func() {
							for _, side := range []int{1, -1} {
								col := k.up
								if side < 0 {
									col = k.down
								}
								ui.Button(sideText(side)).Key(fmt.Sprintf("plan-%d", side)).Style(s.Grow(1), s.Background(col), s.TextColor(onColor(col))).OnClick(func() { submit(side) })
							}
							if f.visual {
								ui.Button("⇅").Label(lang.T("反转方向")).OnClick(func() {
									a.on(cl, func() { a.flipVisual() })
									f.revision++
									a.publishUI()
								})
							}
						})
						status := modelValue(a, func() string {
							if f.err != "" {
								return f.err
							}
							if len(cl.bars) == 0 {
								return ""
							}
							mark := cl.bars[len(cl.bars)-1].C
							if !f.visual {
								return fmt.Sprintf("%s  ·  %g", cl.symbol, mark)
							}
							e, sl, tp := f.levels()
							if !validPrice(e) || !validPrice(sl) || !validPrice(tp) || (sl-e)*(tp-e) >= 0 {
								return lang.T("请检查方向、价格和风险比例")
							}
							kind := "Limit"
							if (e-mark)*(tp-e) > 0 {
								kind = "Stop"
							} else if e == mark {
								kind = "—"
							}
							dir := "Buy"
							if sl > e {
								dir = "Sell"
							}
							lev := r.sim.Leverage
							if !r.sim.busy() && len(r.sim.Trades) == 0 {
								lev, _ = strconv.ParseFloat(f.leverage, 64)
							}
							equity := r.sim.equity("", mark)
							available := lev
							if equity > 0 && r.sim.busy() {
								available = r.sim.buyingPower("", mark) / equity
							}
							capPct := min(100, available*100*r.sim.planRisk(e, sl)/(e+r.sim.cost(e)))
							return fmt.Sprintf("%s %s   ·   %.2f R   ·   Max %.2f%%", dir, kind, math.Abs((tp-e)/(e-sl)), math.Floor(capPct*100)/100)
						})
						ui.Text(status.Get).Style(s.TextColor(t.Text), s.FontSize(11), s.Width(s.Fill))
						for _, o := range r.sim.Orders {
							ui.Row().Style(s.Height(26), s.Align(s.Center)).Children(func() {
								ui.Text(fmt.Sprintf("%s @ %g", orderText(o.Kind, o.Side), o.Price)).Style(s.Grow(1), s.TextColor(t.Text), s.FontSize(11))
								ui.Button(lang.T("撤单")).Key(fmt.Sprintf("plan-cancel-%d", o.ID)).OnClick(func() { r.sim.cancel(o.ID); a.publishUI() })
							})
						}
					})
				})
				a.deskFooter(cl, t, k)
			})
		})
	})
}
