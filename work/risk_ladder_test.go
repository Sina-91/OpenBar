package main

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWatchAddMany(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	sym := a.symbol
	click(t, tt, "添加品种到自选")
	for _, s := range []string{"ADAUSDT", "SOLUSDT", "ADAUSDT"} {
		a.choose(s)
		tt.Frame()
	}
	if !a.symSearch || a.symbol != sym || !a.watched("ADAUSDT") || !a.watched("SOLUSDT") {
		t.Fatal("multi-add")
	}
	click(t, tt, "关闭搜索")
	if a.watchAdding || a.symSearch {
		t.Fatal("mode persisted")
	}
}

func TestRiskLadderReview(t *testing.T) {
	a, tt := drawApp(t)
	clickTool(t, tt, "整数风险阶梯")
	clickPlot(tt, a, 300, 200)
	clickPlot(tt, a, 500, 230)
	if a.riskShare.open || a.riskShare.busy {
		t.Fatal("drawing must not send")
	}
	click(t, tt, "Telegram")
	r := &a.riskShare
	if !r.open || !strings.Contains(r.message, "3️⃣ :") || !bytes.HasPrefix(r.image, []byte("\x89PNG")) {
		t.Fatalf("missing preview: %s", r.message)
	}
	click(t, tt, "仅发送文字")
	if !r.open || r.busy {
		t.Fatal("empty credentials accepted")
	}
	a.closeRisk()
	tt.Frame()
	if r.open || r.busy || r.image != nil {
		t.Fatal("cancel")
	}
}

func TestRiskLadderTargets(t *testing.T) {
	d := drawing{Kind: "risk_steps", Pts: []point{{P: 100}, {P: 98}}}
	if fibPrice(&d, 3) != 106 || len(shownLevels(&d)) != 6 {
		t.Fatal("long")
	}
	d.Pts[1].P = 102
	d.Targets = 5
	msg := riskMessage(&d, "TEST", 2, true)
	if !strings.HasPrefix(msg, "[REPLAY] 🔸 TEST") || !strings.Contains(msg, "SELL LIMIT") || !strings.Contains(msg, "5️⃣ :  90.00") {
		t.Fatal(msg)
	}
	for _, p := range []float64{100, 100.001, 130} {
		d.Pts[1].P = p
		if riskMessage(&d, "TEST", 2, false) != "" {
			t.Fatal("invalid risk")
		}
	}
}

type riskTransport func(*http.Request) (*http.Response, error)

func (f riskTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestRiskTelegramOffline(t *testing.T) {
	for _, photo := range []bool{false, true} {
		method, field := "sendMessage", "text"
		var img []byte
		if photo {
			method, field = "sendPhoto", "caption"
			img = []byte("fixture")
		}
		msg := riskMessage(&drawing{Kind: "risk_steps", Pts: []point{{P: 100}, {P: 98}}, Targets: 2}, "LBANK:BTCUSDT.P", 2, false)
		client := telegramClient()
		client.Transport = riskTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != "api.telegram.org" || !strings.HasSuffix(req.URL.Path, "/"+method) || req.FormValue("chat_id") != "-123" || req.FormValue(field) != signalHTML(msg) || req.FormValue("parse_mode") != "HTML" {
				t.Fatal("incorrect request")
			}
			if photo {
				f, _, err := req.FormFile("photo")
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				got, _ := io.ReadAll(f)
				if !bytes.Equal(img, got) {
					t.Fatal("image")
				}
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
		})
		if !sendRisk(client, "123:fake", "-123", msg, img) {
			t.Fatal(method)
		}
	}
}

func TestRiskReferenceEntries(t *testing.T) {
	d := drawing{Kind: "risk_steps", Pts: []point{{P: 3587.647}, {P: 3581.770}}, Targets: 2}
	msg := riskMessage(&d, "XAUUSD", 3, false)
	if !strings.Contains(msg, "ENTRY :   3587.647 – 3588.529\n\n🚫  STOP LOSS :   3581.770") {
		t.Fatal(msg)
	}
	d.Pts = []point{{P: 100}, {P: 105}}
	d.EntryGap = .2
	msg = riskMessage(&d, "TEST", 2, false)
	if !strings.Contains(msg, "SELL LIMIT\n\n📌   ENTRY :   100.00 – 99.00\n\n🚫  STOP LOSS :   105.00\n\n💵   TAKE PROFIT\n\n1️⃣ :  95.00") {
		t.Fatal(msg)
	}
	d.SingleEntry = true
	if strings.Contains(riskMessage(&d, "TEST", 2, false), " – ") || len(shownLevels(&d)) != 4 {
		t.Fatal("single entry")
	}
}

func TestRiskDeferredPreview(t *testing.T) {
	a, tt := drawApp(t)
	clickTool(t, tt, "整数风险阶梯")
	clickPlot(tt, a, 540, 290)
	clickPlot(tt, a, 722, 332)
	var queued func()
	a.postModel = func(fn func()) { queued = fn }
	click(t, tt, "Telegram")
	r := &a.riskShare
	if queued == nil || !r.open || !r.pending || r.image != nil || !tt.HasText("仅发送文字") {
		t.Fatal("must open text before image")
	}
	old := queued
	a.closeRisk()
	tt.Frame()
	click(t, tt, "Telegram")
	old()
	if !r.pending || len(r.image) != 0 {
		t.Fatal("stale render")
	}
	queued()
	tt.Frame()
	tt.Frame()
	if r.pending || !tt.HasText("发送文字和图表") || len(r.image) == 0 || r.thumb == nil {
		t.Fatal("missing photo action")
	}
	a.closeRisk()
	tt.Frame()
	click(t, tt, "Telegram")
	a.selected().Pts[0].P += 1
	queued()
	tt.Frame()
	if r.pending || !r.open || len(r.image) != 0 || !tt.HasText("仅发送文字") || !tt.HasText("图表截图不可用") {
		t.Fatal("unsafe mismatch")
	}
}

func TestRiskBrokenPreview(t *testing.T) {
	for _, render := range []func() ([]byte, error){
		func() ([]byte, error) { panic("render failure") },
		func() ([]byte, error) { return []byte("bad png"), nil },
	} {
		if b, thumb := safeRiskPreview(render); b != nil || thumb != nil {
			t.Fatal("expected text-only fallback")
		}
	}
}

func TestRiskTemplate(t *testing.T) {
	d := drawing{Kind: "risk_steps", Pts: []point{{P: 100}, {P: 105}}, Targets: 2, EntryGap: 0.2}
	msg := riskMessage(&d, "WEEX:BTCUSDT.P", 2, false)
	if !strings.HasPrefix(msg, "🔸 BTC  USDT\n\n📈   SELL LIMIT") || !strings.Contains(msg, "1️⃣ :  95.00\n2️⃣ :  90.00\n\n❕ LEVERAGE :  🔠\n\n") || strings.Contains(msg, "3️⃣") {
		t.Fatal(msg)
	}
	markup := signalHTML(msg)
	for _, want := range []string{"<b>توجه توجه :</b>", "https://lbank.com/ref/5JU1Z", "https://t.me/nekoumoku_crypto/2287", "https://t.me/nekoumoku_crypto/1385"} {
		if strings.Count(markup, want) != 1 {
			t.Fatal(want)
		}
	}
	d.Targets = maxTargets
	d.Pts[1].P = 98
	msg = riskMessage(&d, "LBANK:ETHUSDT.P", 8, false)
	if !strings.Contains(msg, "BUY LIMIT") || !strings.Contains(msg, "1️⃣2️⃣ :  124.00000000") || len([]rune(msg)) > 1024 {
		t.Fatal(msg)
	}
	if strings.Contains(signalHTML(riskMessage(&d, "<b>FAKE</b>", 2, false)), "<b>FAKE") {
		t.Fatal("unescaped symbol")
	}
}
