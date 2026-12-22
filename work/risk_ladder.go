package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

const maxTargets = 12

func clampTargets(n int) int { return max(1, min(n, maxTargets)) }
func targetCount(d *drawing) int {
	if d.Targets == 0 {
		return 3
	}
	return clampTargets(d.Targets)
}

func entryGap(d *drawing) float64 {
	if !(d.EntryGap > 0) {
		return 0.15
	}
	return min(0.99, max(0.01, d.EntryGap))
}
func isEntryEdge(v float64) bool    { return v > 0 && v < 1 }
func entryColor(d *drawing) s.Color { return d.Fill.or(s.Hex("#367afa")) }
func riskLevelLabel(d *drawing, v float64) string {
	if isEntryEdge(v) {
		return "Entry 2"
	}
	if v == 0 && !d.SingleEntry {
		return "Entry 1"
	}
	return riskLabel(int(v))
}

func riskLevels(d *drawing) []fibLevel {
	levels := []fibLevel{{V: -1, C: hx("#ef5350")}, {V: 0, C: hx("#4285f4")}}
	if !d.SingleEntry {
		levels = append(levels, fibLevel{V: entryGap(d), C: hx("#4285f4")})
	}
	for i := 1; i <= targetCount(d); i++ {
		levels = append(levels, fibLevel{V: float64(i), C: hx("#14b892")})
	}
	return levels
}

func riskLabel(n int) string {
	switch n {
	case -1:
		return "SL"
	case 0:
		return "Entry"
	}
	return fmt.Sprintf("TP%d · %dR", n, n)
}

// The chart and the message use identical anchors, direction and rounding.
func riskMessage(d *drawing, symbol string, dec int, replay bool) string {
	if d == nil || d.Kind != "risk_steps" || len(d.Pts) != 2 {
		return ""
	}
	base, quote := splitPair(market.Code(symbol))
	pair := strings.TrimSpace(base + "  " + quote)
	side := "BUY LIMIT"
	if d.Pts[1].P > d.Pts[0].P {
		side = "SELL LIMIT"
	}
	prices := make([]string, 0, maxTargets+3)
	seen := map[string]bool{}
	for _, lv := range riskLevels(d) {
		price := fibPrice(d, lv.V)
		value := formatPrice(price, dec)
		if !validPrice(price) || seen[value] || value == formatPrice(0, dec) {
			return ""
		}
		seen[value] = true
		prices = append(prices, value)
	}
	var b strings.Builder
	if replay {
		b.WriteString("[REPLAY] ")
	}
	fmt.Fprintf(&b, "🔸 %s\n\n📈   %s\n\n📌   ENTRY :   %s", pair, side, prices[1])
	start := 2
	if !d.SingleEntry {
		fmt.Fprintf(&b, " – %s", prices[2])
		start++
	}
	fmt.Fprintf(&b, "\n\n🚫  STOP LOSS :   %s\n\n💵   TAKE PROFIT\n", prices[0])
	for i, price := range prices[start:] {
		fmt.Fprintf(&b, "\n%s :  %s", targetEmoji[i], price)
	}
	b.WriteString("\n\n❕ LEVERAGE :  🔠\n\n")
	b.WriteString(signalFooter)
	return b.String()
}

type riskDraft struct {
	open, busy, pending  bool
	revision             uint64
	thumb                *image.RGBA
	token, chat, message string
	image                []byte
}

func (a *application) reviewRisk(id int64) {
	r := &a.riskShare
	d := a.selected()
	if r.busy || r.open || d == nil || d.ID != id || a.cell != a.activeCell() || len(d.Pts) != 2 {
		return
	}
	msg := riskMessage(d, a.symbol, a.chartDecimals(d.Pts[0].P), a.replay.active)
	if msg == "" {
		a.notify(lang.T("检查价格和目标数量"), "")
		return
	}
	if a.replay.active {
		a.replay.playing = false
	}
	r.revision++
	rev := r.revision
	r.message, r.open, r.pending = msg, true, true
	r.image, r.thumb = nil, nil
	a.publishUI()
	cl, sym, iv := a.cell, a.symbol, a.interval
	// MyGo Render must run on the main thread outside the window's frame.
	dispatch := a.postModel
	if dispatch == nil {
		dispatch = a.post
	}
	dispatch(func() {
		if !r.open || r.revision != rev {
			return
		}
		var data []byte
		var thumb *image.RGBA
		if a.activeCell() == cl && a.symbol == sym && a.interval == iv {
			if live := a.drawingByID(id); live != nil && len(live.Pts) == 2 && riskMessage(live, sym, a.chartDecimals(live.Pts[0].P), a.replay.active) == msg {
				data, thumb = safeRiskPreview(func() ([]byte, error) { return a.chartSnapshotPNG(true) })
			}
		}
		a.post(func() {
			if !r.open || r.revision != rev {
				return
			}
			r.image, r.thumb, r.pending = data, thumb, false
			a.publishUI()
		})
	})
}

// An export failure must leave the text-only dialog usable.
func safeRiskPreview(render func() ([]byte, error)) (data []byte, thumb *image.RGBA) {
	defer func() {
		if recover() != nil {
			data, thumb = nil, nil
		}
	}()
	data, err := render()
	if err != nil || len(data) == 0 {
		return nil, nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil
	}
	return data, shrink(img, 480, nil)
}

func (a *application) closeRisk() {
	r := &a.riskShare
	r.open, r.pending, r.thumb = false, false, nil
	r.revision++
	r.image = nil
	r.message = ""
	a.publishUI()
}

func (a *application) riskDialog(t *ui.Theme, k palette) {
	r := &a.riskShare
	if !r.open {
		return
	}
	size := ui.Current().Size()
	dialogBase(&r.open, func(bg, panel ui.Element) {
		bg.Style(s.Background(s.RGBA(0, 0, 0, 0.45)))
		panel.Style(s.Width(720), s.MaxWidth(func() float32 { return size.Get().Width - 24 }), s.Background(k.bg), s.Radius(12)).Label(lang.T("发送前确认"))
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 18, 18, 18)).Children(func() {
			dialogHeader(t, k, "发送前确认", "取消发送", a.closeRisk)
			ui.Row().Style(s.Gap(10), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.ScrollView().Key("signal-preview").Style(s.Grow(1), s.MinWidth(0), s.Height(func() float32 { return max(96, min(360, size.Get().Height-315)) })).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(6, 12, 8, 2)).Children(func() {
						for _, line := range strings.Split(r.message, "\n") {
							if line == "" {
								ui.Box().Style(s.Height(6))
								continue
							}
							item := ui.Text(line).Style(s.Width(s.Fill), s.TextColor(t.Text), s.FontSize(13))
							if strings.HasPrefix(line, "📣") {
								item.Style(s.FontWeight(700))
							}
							if strings.Contains(line, signalCTA) || strings.Contains(line, signalGuide) || strings.Contains(line, signalWarning) {
								item.Style(s.TextColor(k.accent))
							}
						}
					})
				})
				ui.DynamicOn(modelValue(a, func() *image.RGBA { return r.thumb }).Get, func(thumb *image.RGBA) {
					if thumb == nil {
						return
					}
					sz := thumb.Bounds().Size()
					ui.Image(ui.NewBitmap(thumb)).Style(s.Width(float32(sz.X)/2), s.Height(float32(sz.Y)/2), s.Radius(5))
				})
			})
			field := func(key, label string, v *string, hidden bool) {
				ui.Text(label).Style(s.TextColor(t.TextMuted), s.FontSize(12))
				val := ui.NewSignal(*v)
				ui.TextInput(val).OnChange(func() { *v = val.Peek() }).Password(hidden).Key(key).Style(s.Width(s.Fill), s.Height(32), s.Background(k.field)).Label(label)
			}
			field("tg-token", lang.T("机器人令牌（仅本次运行）"), &r.token, true)
			field("tg-chat", lang.T("聊天编号或频道用户名"), &r.chat, false)
			warning := ui.NewSignal("")
			ui.Text(warning.Get).Style(s.TextColor(k.down), s.FontSize(12))
			send := func(photo bool) {
				if !r.open || r.busy {
					return
				}
				token, chat := strings.TrimSpace(r.token), strings.TrimSpace(r.chat)
				if !validDestination(token, chat) {
					warning.Set(lang.T("检查机器人令牌和聊天编号"))
					return
				}
				msg := r.message
				var img []byte
				if photo {
					img = r.image
					if len(img) == 0 {
						return
					}
				}
				r.busy = true
				a.closeRisk()
				a.spawn(func() {
					ok := sendRisk(telegramClient(), token, chat, msg, img)
					a.post(func() {
						r.busy = false
						if ok {
							a.notify(lang.T("已发送至 Telegram"), "")
						} else {
							a.notify(lang.T("未确认发送成功，请检查 Telegram"), "")
						}
					})
				})
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button(lang.T("取消发送")).OnClick(a.closeRisk)
				ui.Button(lang.T("仅发送文字")).OnClick(func() { send(false) })
				ui.DynamicOn(modelValue(a, func() bool { return r.pending }).Get, func(pending bool) {
					if pending {
						ui.Text(lang.T("正在生成图表")).Style(s.TextColor(t.TextMuted))
					} else if len(r.image) > 0 {
						ui.PrimaryButton(lang.T("发送文字和图表")).OnClick(func() { send(true) })
					} else {
						ui.Text(lang.T("图表截图不可用")).Style(s.TextColor(k.down))
					}
				})
			})
		})
	}, a.closeRisk)
}

// Band zero spans SL to entry. Band i ends at target i, for both directions.
func riskBand(d *drawing, i int) s.Color {
	if i < len(d.Bands) && d.Bands[i].set() {
		return s.Color(d.Bands[i])
	}
	if i == 0 {
		return s.Hex("#ef5350")
	}
	return s.Hex([]string{"#14b892", "#388bff", "#ab70ef", "#f4ae38"}[(i-1)%4])
}

func (a *application) riskStyle(d *drawing, key func(string) string) {
	dual := ui.NewSignal(!d.SingleEntry)
	row("双入场", func() {
		ui.Checkbox(dual, lang.T("第二入场")).OnChange(func() { d.SingleEntry = !dual.Peek(); a.previewDrawing() }).Label(lang.T("第二入场"))
	})
	ui.Show(dual.Get, func() {
		row("入场间距", func() {
			gap := ui.NewSignal(entryGap(d))
			ui.NumberInput(gap, 0.01, 0.99, 0.01).OnChange(func() { d.EntryGap = gap.Peek(); a.previewDrawing() }).Style(s.Width(130)).Label(lang.T("入场间距"))
			a.well(key("入场范围颜色"), func() (s.Color, hexColor) { return entryColor(d), d.Fill }, func(c hexColor) { d.Fill = c; d.Back = triOn; a.previewDrawing() }).Label(lang.T("入场范围颜色")).Tooltip(lang.T("入场范围颜色"))
		})
	})
	count := ui.NewSignal(float64(targetCount(d)))
	row("目标数量", func() {
		ui.NumberInput(count, 1, maxTargets, 1).OnChange(func() {
			d.Targets = clampTargets(int(count.Peek()))
			a.previewDrawing()
		}).Style(s.Width(112)).Label(lang.T("目标数量"))
	})
	ui.Text(lang.T("选择颜色以启用背景")).Style(s.FontSize(12), s.TextColor(a.pal.muted))
	ui.DynamicOn(func() int { return clampTargets(int(count.Get())) }, func(n int) {
		for i := 0; i <= n; i++ {
			name := fmt.Sprintf("TP%d → TP%d", i-1, i)
			if i == 0 {
				name = "SL → Entry"
			} else if i == 1 {
				name = "Entry → TP1"
			}
			ui.Row().Style(s.Width(s.Fill), s.MinHeight(36), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					if dual.Get() {
						if i == 0 {
							return "SL → Entry 1"
						}
						if i == 1 {
							return "Entry 2 → TP1"
						}
					}
					return name
				}).Style(s.Width(150), s.FontSize(13))
				a.well(key(name), func() (s.Color, hexColor) {
					c := riskBand(d, i)
					return c, hexColor(c)
				}, func(c hexColor) {
					for len(d.Bands) <= i {
						d.Bands = append(d.Bands, hexColor{})
					}
					d.Bands[i] = c
					d.Back = triOn
					a.previewDrawing()
				}).Label(name).Tooltip(name)
			})
		}
	})
}
