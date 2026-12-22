package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"candle/lang"
)

type replayTotals struct {
	count, wins, losses, winRun, lossRun, bestRun, worstRun int
	fees, net                                               float64
}

func (s *replayTotals) record(tr paperTrade) {
	s.count++
	s.fees += tr.Fee
	s.net += tr.PnL
	switch {
	case tr.PnL > 0:
		s.wins++
		s.winRun++
		s.lossRun = 0
	case tr.PnL < 0:
		s.losses++
		s.lossRun++
		s.winRun = 0
	default:
		s.lossRun = 0
		s.winRun = 0
	}
	s.bestRun = max(s.bestRun, s.winRun)
	s.worstRun = max(s.worstRun, s.lossRun)
}

func replayAnalysis(sim *paperAccount, sheets []xlsxSheet) []xlsxSheet {
	labels := []string{"日统计", "周统计", "月统计"}
	var periods [3]map[string]*replayTotals
	var keys [3][]string
	for i := range periods {
		periods[i] = map[string]*replayTotals{}
	}
	var total replayTotals
	rows := sheets[1].Rows
	rows[0] = append(rows[0], "SL", "TP", lang.T("初始风险"), "R", lang.T("持仓分钟"), lang.T("累计盈亏"))
	for i, tr := range sim.Trades {
		total.record(tr)
		d := time.UnixMilli(tr.ExitTime).Local()
		year, week := d.ISOWeek()
		for j, key := range []string{d.Format("2006-01-02"), fmt.Sprintf("%04d-W%02d", year, week), d.Format("2006-01")} {
			if periods[j][key] == nil {
				periods[j][key] = &replayTotals{}
				keys[j] = append(keys[j], key)
			}
			periods[j][key].record(tr)
		}
		var sl, tp, risk, r any = "", "", "", ""
		if tr.PlanSL > 0 && tr.Qty > 0 {
			v := tr.Qty * sim.planRisk(tr.Entry, tr.PlanSL)
			sl, tp, risk, r = tr.PlanSL, tr.PlanTP, v, tr.PnL/v
		}
		rows[i+1] = append(rows[i+1], sl, tp, risk, r, float64(tr.ExitTime-tr.EntryTime)/60000, total.net)
	}
	orders := sheets[2].Rows
	orders[0] = append(orders[0], "SL", "TP")
	for i, o := range sim.Orders {
		orders[i+1] = append(orders[i+1], o.SL, o.TP)
	}
	summary := &sheets[0]
	summary.Rows = append(summary.Rows, []any{lang.T("最长连胜"), total.bestRun}, []any{lang.T("最长连亏"), total.worstRun}, []any{lang.T("平仓手续费合计"), total.fees}, []any{lang.T("平均每笔净收益"), total.net / float64(max(1, total.count))}, []any{lang.T("杠杆"), sim.Leverage})
	for i, label := range labels {
		sheet := xlsxSheet{Name: lang.T(label), Rows: [][]any{{lang.T("平仓周期"), lang.T("交易笔数"), lang.T("盈利笔数"), lang.T("亏损笔数"), lang.T("胜率 %"), lang.T("手续费"), lang.T("净盈亏"), lang.T("最长连胜"), lang.T("最长连亏"), lang.T("平均每笔净收益")}}}
		for _, key := range keys[i] {
			s := periods[i][key]
			n := float64(s.count)
			sheet.Rows = append(sheet.Rows, []any{key, s.count, s.wins, s.losses, 100 * float64(s.wins) / n, s.fees, s.net, s.bestRun, s.worstRun, s.net / n})
		}
		sheets = append(sheets, sheet)
	}
	return sheets
}

func (a *application) replayCSV(sim *paperAccount) {
	rows := replayAnalysis(sim, paperTradeSheets(sim, a.symbol, false, paperStats{}))[1].Rows
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	for _, row := range rows {
		fields := make([]string, len(row))
		for i, x := range row {
			fields[i] = fmt.Sprint(x)
			if s, ok := x.(string); ok && strings.IndexAny(strings.TrimSpace(s), "=+-@") == 0 {
				fields[i] = "'" + s
			}
		}
		if err := w.Write(fields); err != nil {
			a.notify(lang.F("CSV 没导出上：%s", err), "")
			return
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		a.notify(lang.F("CSV 没导出上：%s", err), "")
		return
	}
	name := "replay-trades-" + time.Now().Format("20060102-150405") + ".csv"
	switch path, err := a.saveCSV(name, buf.Bytes()); {
	case err != nil:
		a.notify(lang.F("CSV 没导出上：%s", err), "")
	case path != "":
		a.notify(lang.F("已导出 CSV：%s", path), "")
	}
}
