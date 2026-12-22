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
	if !r.open || !strings.Contains(r.message, "TP3") || !bytes.HasPrefix(r.image, []byte("\x89PNG")) {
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
	if fibPrice(&d, 3) != 106 || len(shownLevels(&d)) != 5 {
		t.Fatal("long")
	}
	d.Pts[1].P = 102
	d.Targets = 5
	msg := riskMessage(&d, "TEST", "1m", 2, true)
	if !strings.HasPrefix(msg, "[REPLAY] TEST · 1m · SHORT") || !strings.HasSuffix(msg, "TP5 · 5R: 90.00") {
		t.Fatal(msg)
	}
	for _, p := range []float64{100, 100.001, 130} {
		d.Pts[1].P = p
		if riskMessage(&d, "TEST", "1m", 2, false) != "" {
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
		client := telegramClient()
		client.Transport = riskTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != "api.telegram.org" || !strings.HasSuffix(req.URL.Path, "/"+method) || req.FormValue("chat_id") != "-123" || req.FormValue(field) != "preview" {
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
		if !sendRisk(client, "123:fake", "-123", "preview", img) {
			t.Fatal(method)
		}
	}
}
