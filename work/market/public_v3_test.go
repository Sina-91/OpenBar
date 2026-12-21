package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestV3Live(t *testing.T) {
	if os.Getenv("CANDLE_LIVE") != "1" {
		t.Skip()
	}
	for _, id := range []string{"LBANK:BTCUSDT", "LBANK:BTCUSDT.P", "WEEX:BTCUSDT", "WEEX:BTCUSDT.P"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			ex, _ := ExchangeOf(id)
			v := ex.Feed(&http.Client{Timeout: 20 * time.Second}, id)
			s, e := v.Symbols(ctx, id)
			t.Log(s, e)
			if e != nil {
				t.Error(e)
			}
			b, e := v.Klines(ctx, id, "1m", 0, 3)
			if e != nil || len(b) != 3 {
				t.Errorf("recent: %d %v", len(b), e)
			} else {
				old, e := v.Klines(ctx, id, "1m", b[0].T-1, 102)
				if e != nil || len(old) != 102 || old[101].T != b[0].T-60000 {
					t.Errorf("history: %d %v", len(old), e)
				}
			}
			ts, e := v.Tickers(ctx)
			t.Log("markets", len(ts), e)
			for _, x := range ts {
				if x.Symbol == id && x.Last > 0 {
					return
				}
			}
			t.Error("missing ticker")
		})
	}
}

type v3Transport func(*http.Request) (*http.Response, error)

func (f v3Transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func TestV3Pages(t *testing.T) {
	c := &http.Client{Transport: v3Transport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Host {
		case "openapi.lbank.com":
			var a struct {
				Category, Symbol string
				EndTime          int64
			}
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a.Category != "spot" || a.Symbol != "btc_usdt" || a.EndTime != 180000 || r.Header.Get("ex-timestamp") == "" {
				t.Fatalf("request %+v %v", a, err)
			}
			fmt.Fprint(w, `{"code":200,"data":{"list":[{"timestamp":"120000","open":"10","high":"12","low":"9","close":"11","qty":"3"}]}}`)
		case "api-contract.weex.com":
			if !strings.HasSuffix(r.URL.Path, "/historyKlines") || r.URL.Query().Get("startTime") != "60000" {
				t.Fatal(r.URL)
			}
			fmt.Fprint(w, `[[180000,"10","12","9","11","3"],[120000,"10","12","9","11","3"],[60000,"9","12","9","11","3"]]`)
		default:
			t.Fatal(r.URL)
		}
		return w.Result(), nil
	})}
	for _, id := range []string{"LBANK:BTCUSDT", "WEEX:BTCUSDT.P"} {
		ex, _ := ExchangeOf(id)
		f := ex.Feed(c, id)
		n, end := 1, int64(180000)
		if !strings.HasPrefix(id, "LBANK") {
			n, end = 2, 179999
		}
		bars, err := f.Klines(t.Context(), id, "1m", end, n)
		if err != nil || len(bars) != n || bars[n-1].T != 120000 || bars[n-1].C != 11 {
			t.Fatalf("%v %v", bars, err)
		}
	}
}
