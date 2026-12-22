package main

import (
	"bytes"
	"candle/lang"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestRiskFullChart(t *testing.T) {
	a, tt := drawApp(t)
	clickTool(t, tt, "整数风险阶梯")
	clickPlot(tt, a, 540, 290)
	clickPlot(tt, a, 722, 332)
	a.set.Chart.Countdown = false
	original, err := a.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	shared, err := a.chartSnapshotPNG(true)
	if err != nil || !bytes.Equal(original, shared) {
		t.Fatal("Telegram framing differs from chart PNG", err)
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
