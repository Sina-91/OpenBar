package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

type replayTicket struct {
	open                bool
	entry, sl, tp, risk string
	capital, leverage   string
}

func (a *application) openReplayTicket() {
	r := &a.replay
	if !r.active || len(a.bars) == 0 || r.lead != nil {
		return
	}
	r.playing = false
	r.sim.ReportOpen = true
	r.ticket = replayTicket{open: true, risk: "1", capital: fmt.Sprint(r.sim.Initial), leverage: fmt.Sprint(r.sim.Leverage)}
	a.publishUI()
}

func planRisk(entry, sl float64) float64 {
	return math.Abs(entry-sl) + (entry+sl)*paperFeeRate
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
	if !validPrice(mark) || !validPrice(entry) || !validPrice(sl) || !validPrice(tp) || !validPrice(risk) || risk > 100 || (side != 1 && side != -1) || !stopFits(side, true, sl, entry) || !stopFits(side, false, tp, entry) || (!market && entry == mark) {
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
			a = &next
		}
	}
	qty := a.equity("", mark) * (risk / 100) / planRisk(entry, sl)
	if !validPrice(qty) || qty*entry < 1e-6 || qty*entry*(1+paperFeeRate) > a.buyingPower("", mark) {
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

func (a *application) replayOrderDialog(t *ui.Theme, k palette) {
	r := &a.replay
	f := &r.ticket
	closeForm := func() { f.open = false; r.sim.ReportOpen = false; a.publishUI() }
	size := ui.Current().Size()
	a.tradingModal("replay-plan", closeForm, func() bool { return f.open }, func(bg, panel ui.Element) {
		bg.Style(mygostyle.Background(mygostyle.RGBA(0, 0, 0, 0.45)))
		panel.Style(mygostyle.Width(func() float32 { return min(540, size.Get().Width-32) }), mygostyle.Height(func() float32 { return min(635, size.Get().Height-36) }), mygostyle.Background(k.bg), mygostyle.Radius(12))
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill)).Children(func() {
			dialogHeader(t, k, "回放下单", "关闭交易统计", closeForm)
			ui.ScrollView().Style(mygostyle.Grow(1), mygostyle.Width(mygostyle.Fill), mygostyle.MinHeight(0)).Children(func() {
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(16, 24), mygostyle.Gap(10)).Children(func() {
					if len(a.bars) == 0 {
						return
					}
					mark := a.bars[len(a.bars)-1].C
					ui.Text(fmt.Sprintf("%s   ·   %g   ·   %s", a.symbol, mark, xlsxTime(a.replayAt()))).Style(mygostyle.TextColor(k.accent))
					for _, in := range []struct {
						key, label string
						dst        *string
					}{
						{"entry", "入场价（留空按市价，自动判断限价或止损单）", &f.entry},
						{"sl", "止损", &f.sl}, {"tp", "目标价（留空按两倍止损距离）", &f.tp}, {"risk", "权益风险 %（含双边手续费）", &f.risk}} {
						label := lang.T(in.label)
						ui.Text(label).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted))
						value := ui.NewSignal(*in.dst)
						ui.TextInput(value).Key("plan-"+in.key).Label(label).OnChange(func() { *in.dst = value.Peek() }).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(30), mygostyle.Background(k.field))
					}
					if !r.sim.busy() && len(r.sim.Trades) == 0 {
						ui.Row().Style(mygostyle.Gap(10)).Children(func() {
							for _, opt := range []struct {
								label string
								dst   *string
							}{{"初始资金", &f.capital}, {"杠杆", &f.leverage}} {
								ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
									label := lang.T(opt.label)
									ui.Text(label).Style(mygostyle.TextColor(t.TextMuted), mygostyle.FontSize(12))
									v := ui.NewSignal(*opt.dst)
									ui.TextInput(v).Label(label).OnChange(func() { *opt.dst = v.Peek() }).Style(mygostyle.Height(30), mygostyle.Width(mygostyle.Fill), mygostyle.Background(k.field))
								})
							}
						})
					}
					msg := ui.NewSignal("")
					ui.DynamicOn(msg.Get, func(s string) {
						if s != "" {
							ui.Text(s).Style(mygostyle.TextColor(k.down))
						}
					})
					ui.Row().Style(mygostyle.Gap(12)).Children(func() {
						for _, side := range []int{1, -1} {
							ui.PrimaryButton(sideText(side)).Key(fmt.Sprintf("plan-%d", side)).OnClick(func() {
								if !r.active || len(a.bars) == 0 {
									return
								}
								if err := r.sim.submitPlan(*f, side, a.bars[len(a.bars)-1].C, a.replayAt()); err != "" {
									msg.Set(err)
									return
								}
								closeForm()
							})
						}
						ui.Button(lang.T("回放统计")).OnClick(func() { f.open = false; a.publishUI() })
					})
					tradeRegion(a, func() int { return len(r.sim.Orders) }, func() {
						for _, o := range r.sim.Orders {
							ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
								ui.Button(lang.T("撤单")).Key(fmt.Sprintf("plan-cancel-%d", o.ID)).OnClick(func() { r.sim.cancel(o.ID); a.publishUI() })
								ui.Text(fmt.Sprintf("%s @ %g   SL %g   TP %g", orderText(o.Kind, o.Side), o.Price, o.SL, o.TP)).Style(mygostyle.TextColor(t.Text), mygostyle.FontSize(12))
							})
						}
					})
				})
			})
		})
	})
}
