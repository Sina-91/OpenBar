package main

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"
)

func (a *application) exportStatement() {
	if !a.replay.active || len(a.bars) == 0 || a.saveHTML == nil {
		return
	}
	a.replay.playing = false
	at := a.replayAt()
	data := a.replay.statement(a.symbol, a.interval, at, a.bars[len(a.bars)-1].C)
	path, err := a.saveHTML("Statement-"+time.UnixMilli(at).Format("20060102-150405")+".html", data)
	if err != nil {
		a.notify(err.Error(), "")
	} else if path != "" {
		a.notify("HTML · "+path, "")
	}
}

func (r *replayState) statement(symbol, interval string, at int64, mark float64) []byte {
	a := &r.sim
	st := a.stats("", mark)
	var b strings.Builder
	write := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	b.WriteString(`<!doctype html><html lang="en"><meta charset="utf-8"><title>OpenBar | Detailed Statement</title><style>
 body{max-width:1280px;margin:32px auto;padding:0 20px;font:14px Arial,sans-serif;color:#142942;font-variant-numeric:tabular-nums}h1{font-size:30px;margin:8px 0}h2{font-size:17px;border-bottom:2px solid #129489;padding-bottom:7px;margin:26px 0 8px}small{color:#486280;letter-spacing:1px}table{width:100%;border-collapse:collapse;font-size:12px}td,th{text-align:right;padding:8px 5px;border-bottom:1px solid #dee5ec}th{background:#193451;color:white}td:first-child,th:first-child{text-align:left}tr:nth-child(even){background:#f2f6fa}.gain{color:#007968}.loss{color:#bb3842}.cards{display:flex;gap:12px;margin:20px 0}.cards div{flex:1;background:#edf4f8;padding:14px;border-radius:6px}strong{display:block;font-size:21px;margin-top:8px}svg{width:100%;height:130px}tr,h2,.cards,svg{break-inside:avoid}h2{break-after:avoid}button{float:right;padding:10px 18px;background:#193451;color:white;border:0;border-radius:5px}@media print{button{display:none}body{margin:0;padding:0}td,th{font-size:9px;padding:4px}th{color:#142942;background:white}}@page{size:A4 landscape;margin:12mm}</style><body><button onclick="window.print()">Print / Save PDF</button><small>OPENBAR &nbsp; / &nbsp; REPLAY &nbsp; / &nbsp; SIMULATED ACCOUNT</small><h1>Detailed Statement</h1>`)
	sym := html.EscapeString(symbol)
	write("%s · %s · %s · Local time · %.0f× leverage · %s", sym, html.EscapeString(interval), xlsxTime(at), a.Leverage, a.costLabel())
	write("<div class=cards><div>Initial deposit<strong>%.2f</strong></div><div>Balance<strong>%.2f</strong></div><div>Equity<strong>%.2f</strong></div><div>Net return<strong>%.2f%%</strong></div><div>Max drawdown<strong>%.2f%%</strong></div></div>", a.Initial, a.Cash, st.Equity, st.NetPct, st.MaxDrawdown)
	b.WriteString("<h2>Closed Transactions</h2><table><thead><tr>")
	for _, h := range []string{"Ticket", "Open Time", "Type", "Size", "Item", "Price", "S / L", "T / P", "Close Time", "Price", "Commission", "Taxes", "Swap", "Profit", "Net", "Exit"} {
		write("<th>%s</th>", h)
	}
	b.WriteString("</tr></thead><tbody>")
	direction := func(side int) string {
		if side < 0 {
			return "sell"
		}
		return "buy"
	}
	class := func(x float64) string {
		if x < 0 {
			return "loss"
		}
		return "gain"
	}
	var total, long, short replayTotals
	var grossWin, grossLoss, best, worst float64
	balance := []float64{a.Initial}
	groups := map[string]*replayTotals{}
	for _, tr := range a.Trades {
		total.record(tr)
		if tr.Side > 0 {
			long.record(tr)
		} else {
			short.record(tr)
		}
		best = max(best, tr.PnL)
		worst = min(worst, tr.PnL)
		grossWin += max(0, tr.PnL)
		grossLoss += min(0, tr.PnL)
		balance = append(balance, a.Initial+total.net)
		d := time.UnixMilli(tr.ExitTime).Local()
		yr, w := d.ISOWeek()
		for _, key := range []string{"Day · " + d.Format("2006-01-02"), fmt.Sprintf("Week · %04d-W%02d", yr, w), "Month · " + d.Format("2006-01"), "Hour · " + d.Format("15:00"), "Weekday · " + d.Weekday().String(), "UTC · " + sessionBlock(tr.ExitTime)} {
			if groups[key] == nil {
				groups[key] = &replayTotals{}
			}
			groups[key].record(tr)
		}
		why := map[paperExit]string{exitManual: "Manual", exitStop: "SL", exitTarget: "TP", exitLiquidated: "Liquidation"}[tr.Why]
		write("<tr><td>%d</td><td>%s</td><td>%s</td><td>%.8g</td><td>%s</td><td>%g</td><td>%g</td><td>%g</td><td>%s</td><td>%g</td><td>%.4f</td><td>0</td><td>0</td><td>%.4f</td><td class=%s>%.4f</td><td>%s</td></tr>", tr.ID, xlsxTime(tr.EntryTime), direction(tr.Side), tr.Qty, sym, tr.Entry, tr.CloseSL, tr.CloseTP, xlsxTime(tr.ExitTime), tr.Exit, -tr.Fee, tr.PnL+tr.Fee, class(tr.PnL), tr.PnL, why)
	}
	write("</tbody></table><p>Closed P/L: <b>%.4f</b> · Closed costs: %.4f</p>", total.net, total.fees)
	b.WriteString("<h2>Open Trades</h2><table><tr><th>Position</th><th>Open Time</th><th>Type</th><th>Size</th><th>Item</th><th>Entry</th><th>S / L</th><th>T / P</th><th>Market</th><th>Entry cost</th><th>Floating P/L</th></tr>")
	for _, p := range a.Positions {
		write("<tr><td>%d</td><td>%s</td><td>%s</td><td>%.8g</td><td>%s</td><td>%g</td><td>%g</td><td>%g</td><td>%g</td><td>%.4f</td><td>%.4f</td></tr>", p.ID, xlsxTime(p.Time), direction(p.Side), p.Qty, sym, p.Entry, p.SL, p.TP, mark, p.Fee, p.gain(mark))
	}
	write("</table><p>Floating P/L: %.4f</p><h2>Working Orders</h2><table><tr><th>Ticket</th><th>Placed</th><th>Type</th><th>Size</th><th>Item</th><th>Price</th><th>S / L</th><th>T / P</th></tr>", st.Unrealized)
	for _, o := range a.Orders {
		kind := "limit"
		if o.Kind == orderStop {
			kind = "stop"
		}
		write("<tr><td>%d</td><td>%s</td><td>%s %s</td><td>%.8g</td><td>%s</td><td>%g</td><td>%g</td><td>%g</td></tr>", o.ID, xlsxTime(o.Placed), direction(o.Side), kind, o.Qty, sym, o.Price, o.SL, o.TP)
	}
	b.WriteString("</table><h2>Closed balance</h2>")
	lo, hi := balance[0], balance[0]
	for _, v := range balance {
		lo = min(lo, v)
		hi = max(hi, v)
	}
	if len(balance) > 1 {
		b.WriteString(`<svg viewBox="0 0 1000 130" preserveAspectRatio="none"><polyline fill="none" stroke="#009688" stroke-width="2" points="`)
		for i, v := range balance {
			write("%.2f,%.2f ", float64(i)*1000/float64(len(balance)-1), 120-110*(v-lo)/math.Max(hi-lo, 1e-10))
		}
		b.WriteString(`"/></svg>`)
	}
	pf := "—"
	if grossLoss < 0 {
		pf = fmt.Sprintf("%.2f", grossWin/-grossLoss)
	} else if grossWin > 0 {
		pf = "∞"
	}
	write("<p>Low %.2f · High %.2f</p><h2>Summary</h2><table>", lo, hi)
	metric := func(k string, v any, k2 string, v2 any) {
		write("<tr><td>%s</td><td>%v</td><td>%s</td><td>%v</td></tr>", k, v, k2, v2)
	}
	money := func(x float64) string { return fmt.Sprintf("%.2f", x) }
	metric("Gross profit", money(grossWin), "Gross loss", money(grossLoss))
	metric("Profit factor", pf, "Expected payoff", money(total.net/float64(max(1, total.count))))
	metric("Largest profit", money(best), "Largest loss", money(worst))
	metric("Average profit", money(grossWin/float64(max(1, total.wins))), "Average loss", money(grossLoss/float64(max(1, total.losses))))
	metric("Max consecutive wins", total.bestRun, "Max consecutive losses", total.worstRun)
	metric("Net P/L incl. open", money(st.NetPnL), "Win rate", money(st.WinRate)+"%")
	b.WriteString("</table><h2>Trade analysis by exit time</h2><table><tr><th>Group</th><th>Trades</th><th>Wins</th><th>Losses</th><th>Win %</th><th>Net P/L</th><th>Win streak</th><th>Loss streak</th></tr>")
	group := func(name string, s *replayTotals) {
		write("<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%.2f</td><td class=%s>%.4f</td><td>%d</td><td>%d</td></tr>", name, s.count, s.wins, s.losses, 100*float64(s.wins)/float64(max(1, s.count)), class(s.net), s.net, s.bestRun, s.worstRun)
	}
	group("Total", &total)
	group("Long", &long)
	group("Short", &short)
	var keys []string
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group(key, groups[key])
	}
	write("</table><h2>Journal</h2><pre>%s</pre><p>Simulated OHLC fills. Size in units. Commission includes modeled spread. Taxes, funding and swaps are not simulated. Times label candle opens. Closed balance excludes costs of still-open positions.</p></body></html>", html.EscapeString(r.ticket.note))
	return []byte(b.String())
}
func sessionBlock(ms int64) string {
	h := time.UnixMilli(ms).UTC().Hour()
	switch {
	case h < 8:
		return "00–08"
	case h < 13:
		return "08–13"
	case h < 17:
		return "13–17"
	default:
		return "17–24"
	}
}
