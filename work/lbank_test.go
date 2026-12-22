package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"candle/market"
)

func TestLBankSearch(t *testing.T) {
	a := testApp()
	const id = "LBANK:BTCUSDT.P"
	a.others = []market.Ticker{{Symbol: "LBANK:BTCUSDT"}, {Symbol: id}, {Symbol: "WEEX:BTCUSDT.P"}}
	for _, q := range []string{"btcusdt.p", "BTC/USDT.P", "LBANK:BTCUSDT.P", "lbank:btc_usdt.p"} {
		groups := a.searchGroups(searchFilter{query: q, exchange: "LBank"})
		if len(groups) != 1 || len(groups[0].hits) != 1 || groups[0].hits[0].Symbol != id {
			t.Fatalf("%s: %+v", q, groups)
		}
	}
	if hits := a.findings("LBANK:btc_usdt", 10); len(hits) == 0 || hits[0].Symbol != "LBANK:BTCUSDT" {
		t.Fatal(hits)
	}
	st := newTester(a, true)
	a.openSymSearch(id)
	st.Frame()
	st.Frame()
	if !symbolRowShown(t, a, st, id) {
		t.Fatal("missing LBank contract row")
	}
}

func TestLBankPartialRefresh(t *testing.T) {
	a := testApp()
	a.others = []market.Ticker{{Symbol: "LBANK:OLDUSDT"}, {Symbol: "LBANK:BTCUSDT.P"}}
	a.othersFetch = func(context.Context) ([]market.Ticker, error) { return []market.Ticker{{Symbol: "WEEX:ETHUSDT"}}, nil }
	a.bin.HTTP = &http.Client{Transport: riskTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "linear") {
			return nil, io.EOF
		}
		if r.URL.Path != "/api/v3/market/symbols" {
			t.Fatalf("unexpected %s", r.URL.Path)
		}
		data := `{"code":200,"data":{"list":[{"symbol":"btc_usdt","status":"online"},{"symbol":"btc_usdt","status":"online"},{"symbol":"old_usdt","status":"offline"}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}, Request: r}, nil
	})}
	a.spawn = func(f func()) { f() }
	a.loadExchanges()
	if len(a.others) != 3 || len(a.findings("LBANK:BTCUSDT", 10)) != 2 {
		t.Fatal(a.others)
	}
}
