package main

import (
	"candle/market"
	"math"
	"slices"
	"sort"
)

// Trade history and the balance curve are append-only. Store their lengths
// and copy only mutable positions and orders, including any moved stops.
type replayFrame struct {
	At                  int64
	Cash, Peak, DD      float64
	Seq, Closed, Points int
	Positions           []paperPosition
	Orders              []paperOrder
}

func (r *replayState) remember(at int64) {
	a := &r.sim
	if !a.busy() && len(a.Trades) == 0 && len(r.history) == 0 {
		return
	}
	n := len(r.history)
	if n > 0 {
		last := r.history[n-1]
		if last.At == at {
			r.history = r.history[:n-1]
		} else if last.At > at {
			return
		}
		if last.At < at && last.Seq == a.Seq && last.Closed == len(a.Trades) && last.Peak == a.PeakEquity && last.DD == a.MaxDDPct && last.Cash == a.Cash && slices.Equal(last.Positions, a.Positions) && slices.Equal(last.Orders, a.Orders) {
			return
		}
	}
	r.history = append(r.history, replayFrame{at, a.Cash, a.PeakEquity, a.MaxDDPct, a.Seq, len(a.Trades), len(a.Curve), slices.Clone(a.Positions), slices.Clone(a.Orders)})
}

func (r *replayState) rewind(at int64, price float64) {
	i := sort.Search(len(r.history), func(i int) bool { return r.history[i].At > at })
	r.history = slices.Delete(r.history, i, len(r.history))
	a := &r.sim
	if i == 0 {
		a.reset()
	} else {
		h := r.history[i-1]
		a.Cash, a.PeakEquity, a.MaxDDPct, a.Seq = h.Cash, h.Peak, h.DD, h.Seq
		a.Positions = slices.Clone(h.Positions)
		a.Orders = slices.Clone(h.Orders)
		a.Trades = a.Trades[:h.Closed]
		a.Curve = a.Curve[:h.Points]
	}
	a.mark("", price)
	r.playing = false
	r.ticket.revision++
	r.ticket.err = ""
	r.ticket.visual = false
	r.ticket.entry, r.ticket.sl, r.ticket.tp = "", "", ""
}
func (r *replayState) advance(b market.Bar) {
	r.sim.onBar("", b)
	// Trail only after processing the bar. Its close cannot affect earlier fills.
	for i := range r.sim.Positions {
		p := &r.sim.Positions[i]
		if p.Trail > 0 {
			stop := b.C - float64(p.Side)*p.Trail
			if stop > 0 && (p.SL == 0 || float64(p.Side)*(stop-p.SL) > 0) {
				p.SL = stop
			}
		}
	}
	r.remember(b.T)
}

func (r *replayState) barEnd(i int) int64 {
	if i+1 < len(r.full) {
		return r.full[i+1].T - 1
	}
	return math.MaxInt64
}
