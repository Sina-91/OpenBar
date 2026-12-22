package main

import (
	"candle/lang"
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

func TestRiskExportWindow(t *testing.T) {
	bars := fakeBars(100, 60000)
	for i := range bars[80:] {
		bars[80+i].T += 86400000
	}
	m := mapper{bars: bars, w: 800, v: view{spacing: 8, offset: 4}, iv: 60000}
	for _, i := range []int{5, 82, 99} {
		d := drawing{Pts: []point{{T: bars[i].T}, {T: bars[i].T}}}
		v, first, last := riskWindow(m, &d)
		if first != max(0, i-10) || last != 99 || math.Abs(float64(v.x(first, m.w, len(bars))-v.spacing/2)) > 0.001 || v.offset != 4 {
			t.Fatalf("entry %d, window %d…%d, %+v", i, first, last, v)
		}
	}
	m.v.offset = -20
	d := drawing{Pts: []point{{T: bars[75].T}, {T: bars[77].T}}}
	if _, first, last := riskWindow(m, &d); first != 65 || last != 79 {
		t.Fatal(first, last)
	}
}

func TestRiskStyleUI(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a, tt := drawApp(t)
	clickTool(t, tt, "Risk ladder (1R, 2R, 3R…)")
	clickPlot(tt, a, 540, 290)
	clickPlot(tt, a, 722, 332)
	d := a.selected()
	if d.ExtL || d.ExtR {
		t.Fatal("unexpected extension")
	}
	click(t, tt, "Drawing settings")
	click(t, tt, "Extend right")
	if !d.ExtR {
		t.Fatal("right")
	}
	click(t, tt, "Cancel")
	if a.selected().ExtR {
		t.Fatal("cancel")
	}
	click(t, tt, "Drawing settings")
	if !tt.HasText("Target count") {
		t.Fatal("no count")
	}
	openDrawingColors(t, tt, "TP1 → TP2")
	click(t, tt, "#2962FF")
	d = a.selected()
	if !backOn(d) || hexColor(riskBand(d, 2)) != hx("#2962ff") || riskBand(d, 1) == riskBand(d, 2) {
		t.Fatal("band selection")
	}
	tt.Frame()
	shot(t, tt, "Risk-Colors")
	press(tt, 0, ui.KeyEscape)
	tt.Frame()
	shot(t, tt, "Risk-Settings")
	click(t, tt, "OK")
	next := a.newDrawing("risk_steps", 88, 2)
	if riskBand(&next, 2) != riskBand(d, 2) || !backOn(&next) {
		t.Fatal("default style")
	}
	next.Bands[2] = hx("#abcdef")
	if riskBand(&next, 2) == riskBand(d, 2) {
		t.Fatal("shared color")
	}
	tt.Frame()
	shot(t, tt, "Risk-Ladder")
	m := a.mapper()
	click(t, tt, "Telegram")
	if !a.riskShare.open || len(a.riskShare.image) == 0 || m.v != a.mapper().v || m.sc != a.mapper().sc {
		t.Fatal("image or interactive scale")
	}
	shot(t, tt, "Telegram-Preview")
}
