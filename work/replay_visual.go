package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

func (f *replayTicket) levels() (float64, float64, float64) {
	parse := func(x string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if !validPrice(v) {
			return 0
		}
		return v
	}
	return parse(f.entry), parse(f.sl), parse(f.tp)
}
func levelString(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (a *application) seedVisual(side float64) {
	f := &a.replay.ticket
	mark := a.bars[len(a.bars)-1].C
	e, sl, tp := f.levels()
	step := max((a.shown.hi-a.shown.lo)*.085, a.tick(a.symbol))
	if step <= 0 {
		step = mark * .01
	}
	if e == 0 {
		e = a.roundPrice(a.symbol, mark-side*max(a.tick(a.symbol), step*.45))
		if e <= 0 {
			e = mark
		}
		f.entry = levelString(e)
	}
	if sl > 0 {
		side = math.Copysign(1, e-sl)
	} else {
		sl = a.roundPrice(a.symbol, e-side*step)
		f.sl = levelString(sl)
	}
	if tp == 0 {
		f.tp = levelString(a.roundPrice(a.symbol, e+2*(e-sl)))
	}
}

func (a *application) flipVisual() {
	f := &a.replay.ticket
	e, sl, tp := f.levels()
	if e <= 0 || sl <= 0 || tp <= 0 {
		return
	}
	f.sl = levelString(a.roundPrice(a.symbol, 2*e-sl))
	f.tp = levelString(a.roundPrice(a.symbol, 2*e-tp))
	f.err = ""
}

// A zero ID identifies an unsubmitted draft. A queued order retains its
// original cash risk when its stop or entry is moved.
func (a *application) moveReplayLevel(g paperGrab, mark float64) {
	r := &a.replay
	f := &r.ticket
	if !r.active || r.lead != nil || !validPrice(g.price) {
		return
	}
	f.err = ""
	f.revision++
	if g.id == 0 {
		if !f.visual {
			return
		}
		old, sl, tp := f.levels()
		switch g.part {
		case partEntry:
			f.entry = levelString(g.price)
		case partPlanSL:
			f.sl = levelString(g.price)
		case partPlanTP:
			f.tp = levelString(g.price)
		}
		if f.locked && f.ratio > 0 {
			switch g.part {
			case partEntry:
				f.sl = levelString(a.roundPrice(a.symbol, sl+g.price-old))
				f.tp = levelString(a.roundPrice(a.symbol, tp+g.price-old))
			case partPlanSL:
				f.tp = levelString(a.roundPrice(a.symbol, old+(old-g.price)*f.ratio))
			case partPlanTP:
				f.sl = levelString(a.roundPrice(a.symbol, old-(g.price-old)/f.ratio))
			}
		}
		return
	}
	for i := range r.sim.Orders {
		o := &r.sim.Orders[i]
		if o.ID != g.id {
			continue
		}
		next := *o
		switch g.part {
		case partEntry:
			next.Price = g.price
		case partPlanSL:
			next.SL = g.price
		case partPlanTP:
			next.TP = g.price
		}
		if next.Price == mark || !stopFits(o.Side, true, next.SL, next.Price) || !stopFits(o.Side, false, next.TP, next.Price) {
			a.notify(lang.T("请检查方向、价格和风险比例"), "")
			return
		}
		next.Kind = orderLimit
		if float64(next.Side)*(next.Price-mark) > 0 {
			next.Kind = orderStop
		}
		next.Qty = o.Qty * r.sim.planRisk(o.Price, o.SL) / r.sim.planRisk(next.Price, next.SL)
		if !validPrice(next.Qty) || next.Qty*(next.Price+r.sim.cost(next.Price)) > r.sim.buyingPower("", mark) {
			a.notify(lang.T("可用保证金不够，开不了新仓"), "")
			return
		}
		next.Placed = a.replayAt()
		*o = next
		return
	}
}

func (a *application) drawReplayPlan(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette, id int, e, sl, tp float64) {
	if a.replay.lead != nil || !a.replay.active || a.replay.picking {
		return
	}
	entry := lang.T("入场价")
	prefix := ""
	if id != 0 {
		prefix = fmt.Sprintf("#%d ", id)
	}
	for _, line := range []struct {
		part   paperPart
		price  float64
		label  string
		col    s.Color
		offset float32
	}{
		{partPlanSL, sl, "SL", k.down, .37}, {partPlanTP, tp, "TP", k.up, .65}, {partEntry, e, entry, k.accent, .48}} {
		at := line.price
		active := a.drag == dragPaper && a.grab.id == id && a.grab.part == line.part
		if active && a.grab.price > 0 {
			at = a.grab.price
		}
		if !validPrice(at) {
			continue
		}
		yy := y(at)
		if yy < plot.Y || yy > plot.Y+plot.H {
			continue
		}
		col := line.col
		width := float32(1)
		if active {
			width = 2
		}
		dash(p, plot.X, yy, plot.X+plot.W, yy, width, col, "dotted")
		tag := span(prefix+line.label+"  "+a.commaPrice(a.symbol, at), 11, onColor(col), 600)
		w, _ := paintTextSize(p, 0, tag)
		x := plot.X + max(0, min(plot.W-w-15, plot.W*line.offset))
		p.Fill(ui.Rect{X: x, Y: yy - 10, W: w + 14, H: 20}, col, 4)
		label(p, x+7, yy, tag, alignStart)
		a.paperHits = append(a.paperHits, paperHit{ui.Rect{X: 0, Y: yy - plot.Y - 4, W: plot.W, H: 8}, id, line.part}, paperHit{ui.Rect{X: x - plot.X, Y: yy - plot.Y - 10, W: w + 14, H: 20}, id, line.part})
	}
}
