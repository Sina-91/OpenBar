package main

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

const maxTargets = 12

func clampTargets(n int) int { return max(1, min(n, maxTargets)) }
func targetCount(d *drawing) int {
	if d.Targets == 0 {
		return 3
	}
	return clampTargets(d.Targets)
}

func riskLevels(d *drawing) []fibLevel {
	levels := []fibLevel{{V: -1, C: hx("#ef5350")}, {V: 0, C: hx("#4285f4")}}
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
func riskMessage(d *drawing, symbol, interval string, dec int, replay bool) string {
	if d == nil || d.Kind != "risk_steps" || len(d.Pts) != 2 {
		return ""
	}
	side := "LONG"
	if d.Pts[1].P > d.Pts[0].P {
		side = "SHORT"
	}
	var b strings.Builder
	if replay {
		b.WriteString("[REPLAY] ")
	}
	fmt.Fprintf(&b, "%s · %s · %s", symbol, interval, side)
	seen := map[string]bool{}
	for _, n := range append([]int{0, -1}, targetNumbers(d)...) {
		price := fibPrice(d, float64(n))
		value := formatPrice(price, dec)
		if !validPrice(price) || seen[value] || value == formatPrice(0, dec) {
			return ""
		}
		seen[value] = true
		fmt.Fprintf(&b, "\n%s: %s", riskLabel(n), value)
	}
	return b.String()
}

func targetNumbers(d *drawing) []int {
	nums := make([]int, targetCount(d))
	for i := range nums {
		nums[i] = i + 1
	}
	return nums
}

type riskDraft struct {
	open, busy           bool
	token, chat, message string
	image                []byte
}

func (a *application) reviewRisk(id int64) {
	r := &a.riskShare
	d := a.selected()
	if r.busy || r.open || d == nil || d.ID != id || a.cell != a.activeCell() || len(d.Pts) != 2 {
		return
	}
	msg := riskMessage(d, a.symbol, a.interval, a.chartDecimals(d.Pts[0].P), a.replay.active)
	if msg == "" {
		a.notify(lang.T("检查价格和目标数量"), "")
		return
	}
	if a.replay.active {
		a.replay.playing = false
	}
	r.message = msg
	r.image, _ = a.chartSnapshotPNG(d)
	r.open = true
	a.publishUI()
}

func (a *application) closeRisk() {
	r := &a.riskShare
	r.open = false
	r.image = nil
	r.message = ""
	a.publishUI()
}

func (a *application) riskDialog(t *ui.Theme, k palette) {
	r := &a.riskShare
	if !r.open {
		return
	}
	dialogBase(&r.open, func(bg, panel ui.Element) {
		bg.Style(s.Background(s.RGBA(0, 0, 0, 0.45)))
		panel.Style(s.Width(580), s.Background(k.bg), s.Radius(12)).Label(lang.T("发送前确认"))
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 18, 18, 18)).Children(func() {
			dialogHeader(t, k, "发送前确认", "取消发送", a.closeRisk)
			ui.Row().Style(s.Gap(10), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					for _, line := range strings.Split(r.message, "\n") {
						ui.Text(line).Style(s.TextColor(t.Text), s.FontSize(13))
					}
				})
				if img, err := png.Decode(bytes.NewReader(r.image)); err == nil {
					thumb := shrink(img, 480, nil)
					sz := thumb.Bounds().Size()
					ui.Image(ui.NewBitmap(thumb)).Style(s.Width(float32(sz.X)/2), s.Height(float32(sz.Y)/2), s.Radius(5))
				}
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
				if len(r.image) > 0 {
					ui.PrimaryButton(lang.T("发送文字和图表")).OnClick(func() { send(true) })
				} else {
					ui.Text(lang.T("图表截图不可用")).Style(s.TextColor(k.down))
				}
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
				ui.Text(name).Style(s.Width(150), s.FontSize(13))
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

// Reframe the export using actual bar indices so gaps do not count as candles.
// Preserve the right edge, including any empty space beyond the latest bar.
func riskWindow(m mapper, d *drawing) (view, int, int) {
	n := len(m.bars)
	entry := int(math.Round(m.idx(d.Pts[0].T)))
	first := max(0, min(entry-10, n-1))
	right := max(m.v.right(n), float32(entry))
	v := view{spacing: m.w / (right - float32(first) + 1), offset: right - float32(n-1)}
	return v, first, min(n-1, int(math.Ceil(float64(right))))
}
