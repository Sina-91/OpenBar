package market

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// publicV3 implements only the public market endpoints of LBank and WEEX.
type publicV3 struct {
	HTTP       *http.Client
	bank, perp bool
}

func (v publicV3) id(raw string) string {
	prefix := "WEEX:"
	if v.bank {
		prefix = "LBANK:"
		if !v.perp {
			raw = strings.ReplaceAll(raw, "_", "")
		}
	}
	if v.perp {
		raw += ".P"
	}
	return prefix + strings.ToUpper(raw)
}

func (v publicV3) raw(id string) string {
	code := Code(id)
	if v.bank && !v.perp {
		for _, q := range []string{"USDT", "USDC", "VUSD", "USD1", "USDE", "USDG", "BTC", "ETH", "BRL"} {
			if base, ok := strings.CutSuffix(code, q); ok {
				return strings.ToLower(base + "_" + q)
			}
		}
	}
	return code
}
func (v publicV3) weex() string {
	if v.perp {
		return "https://api-contract.weex.com/capi/v3/market/"
	}
	return "https://api-spot.weex.com/api/v3/market/"
}
func (v publicV3) lbank(ctx context.Context, path string, args map[string]any, out any) error {
	args["category"] = "spot"
	if v.perp {
		args["category"] = "linear"
	}
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://openapi.lbank.com/api/v3/market/"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("ex-timestamp", strconv.FormatInt(time.Now().UnixNano(), 10))
	body, err := send(v.HTTP, req)
	if err != nil {
		return err
	}
	var res struct {
		Code    int
		Message string
		Data    struct{ List json.RawMessage }
	}
	if err = json.Unmarshal(body, &res); err != nil {
		return err
	}
	if res.Code != 200 {
		return fmt.Errorf("LBank %s: %d %s", path, res.Code, res.Message)
	}
	return json.Unmarshal(res.Data.List, out)
}

type bankPair struct{ Symbol, BaseCoin, QuoteCoin, PricePrecision, Status string }

func (v publicV3) pairs(ctx context.Context) ([]bankPair, error) {
	var pairs []bankPair
	err := v.lbank(ctx, "symbols", map[string]any{}, &pairs)
	return slices.DeleteFunc(pairs, func(p bankPair) bool { return p.Status != "online" }), err
}

// LBankCatalog lists active symbols without waiting for batched 24h quotes.
func LBankCatalog(ctx context.Context, h *http.Client, linear bool) ([]Ticker, error) {
	v := publicV3{HTTP: h, bank: true, perp: linear}
	pairs, err := v.pairs(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]Ticker, 0, len(pairs))
	for _, p := range pairs {
		id := v.id(p.Symbol)
		if p.Symbol != "" && !seen[id] {
			out = append(out, Ticker{Symbol: id})
			seen[id] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty LBank catalog")
	}
	return out, nil
}

func (v publicV3) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	byID := map[string]Symbol{}
	if v.bank {
		pairs, err := v.pairs(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range pairs {
			tick, _ := strconv.ParseFloat(p.PricePrecision, 64)
			id := v.id(p.Symbol)
			byID[id] = Symbol{Name: id, Base: strings.ToUpper(p.BaseCoin), Quote: strings.ToUpper(p.QuoteCoin), Tick: tick}
		}
	} else {
		endpoint := v.weex() + "exchangeInfo"
		if !v.perp {
			endpoint = "https://api-spot.weex.com/api/v3/exchangeInfo"
		}
		data, err := get(ctx, v.HTTP, endpoint)
		if err != nil {
			return nil, err
		}
		var info struct {
			Symbols []struct {
				Symbol, BaseAsset, QuoteAsset, TickSize string
				PricePrecision                          int
			}
		}
		if err = json.Unmarshal(data, &info); err != nil {
			return nil, err
		}
		for _, p := range info.Symbols {
			tick, _ := strconv.ParseFloat(p.TickSize, 64)
			if v.perp && tick <= 0 {
				tick = math.Pow10(-p.PricePrecision)
			}
			id := v.id(p.Symbol)
			byID[id] = Symbol{Name: id, Base: p.BaseAsset, Quote: p.QuoteAsset, Tick: tick}
		}
	}
	var out []Symbol
	for _, id := range names {
		s, ok := byID[id]
		if !ok || !(s.Tick > 0) {
			return nil, fmt.Errorf("unknown market or tick size: %s", id)
		}
		out = append(out, s)
	}
	return out, nil
}

func (v publicV3) Tickers(ctx context.Context) ([]Ticker, error) {
	if !v.bank {
		body, err := get(ctx, v.HTTP, v.weex()+"ticker/24hr")
		if err != nil {
			return nil, err
		}
		got, err := parseTickers(body, 0)
		for i := range got {
			got[i].Symbol = v.id(got[i].Symbol)
		}
		return got, err
	}
	pairs, err := v.pairs(ctx)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(pairs))
	for _, p := range pairs {
		codes = append(codes, p.Symbol)
	}
	// Preserve the symbol catalogue even if a quote batch times out.
	quotes, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	got, _ := v.bankQuotes(quotes, codes)
	seen := map[string]bool{}
	for _, q := range got {
		seen[q.Symbol] = true
	}
	for _, code := range codes {
		id := v.id(code)
		if !seen[id] {
			got = append(got, Ticker{Symbol: id})
		}
	}
	return got, nil
}

// Without explicit symbols LBank truncates to the first 100 markets.
func (v publicV3) bankQuotes(ctx context.Context, codes []string) ([]Ticker, error) {
	groups := slices.Collect(slices.Chunk(codes, 100))
	results := make([][]Ticker, len(groups))
	errs := make([]error, len(groups))
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	var delay pollDelay
	for i, group := range groups {
		if i > 0 && delay.wait(ctx, 240*time.Millisecond) != nil {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			var rows []struct{ Symbol, OpenPrice24, LastPrice, Turnover24 string }
			for attempt := 0; attempt < 2; attempt++ {
				errs[i] = v.lbank(ctx, "tickers", map[string]any{"symbols": group}, &rows)
				if errs[i] == nil || ctx.Err() != nil {
					break
				}
			}
			for _, p := range rows {
				t, err := ticker(v.id(p.Symbol), p.OpenPrice24, p.LastPrice, p.Turnover24)
				if err == nil && t.Last > 0 {
					results[i] = append(results[i], t)
				}
			}
		})
	}
	wg.Wait()
	out := slices.Concat(results...)
	for _, err := range errs {
		if err != nil {
			return out, err
		}
	}
	return out, ctx.Err()
}

func (v publicV3) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	var delay pollDelay
	var codes []string
	for _, id := range symbols {
		codes = append(codes, v.raw(id))
	}
	for {
		var ts []Ticker
		var err error
		if v.bank {
			ts, err = v.bankQuotes(ctx, codes)
		} else {
			ts, err = v.Tickers(ctx)
		}
		if err != nil {
			return err
		}
		for _, t := range ts {
			if slices.Contains(symbols, t.Symbol) {
				fn(t)
			}
		}
		if err = delay.wait(ctx, 5*time.Second); err != nil {
			return err
		}
	}
}

func (v publicV3) grouping(interval string) (grouping, bool, error) {
	if v.bank {
		return groupingOf(interval, binanceLengths, time.UTC)
	}
	if interval == "1M" {
		return grouping{iv: Interval{N: 1, Unit: 'M'}, base: "1d", n: 31, loc: time.UTC}, true, nil
	}
	return groupingOf(interval, []string{"1m", "5m", "15m", "30m", "1h", "4h", "12h", "1d", "1w", "1M"}, time.UTC)
}
func (v publicV3) page(ctx context.Context, id, interval string, end int64, n int) ([]Bar, error) {
	if !v.bank {
		path := "klines"
		q := url.Values{"symbol": {v.raw(id)}, "interval": {interval}, "limit": {strconv.Itoa(n)}}
		if end > 0 {
			path = "historyKlines"
			iv, _ := ParseInterval(interval)
			q.Set("endTime", strconv.FormatInt(end, 10))
			q.Set("startTime", strconv.FormatInt(max(0, end-iv.Ms()*int64(n)+1), 10))
		}
		data, err := get(ctx, v.HTTP, v.weex()+path+"?"+q.Encode())
		if err != nil {
			return nil, err
		}
		return parseKlines(data)
	}
	if interval == "1M" {
		interval = "1o"
	}
	args := map[string]any{"symbol": v.raw(id), "interval": interval, "limit": n}
	if end > 0 {
		args["endTime"] = end
	}
	var rows []struct{ Timestamp, Open, High, Low, Close, Qty string }
	if err := v.lbank(ctx, "kline", args, &rows); err != nil {
		return nil, err
	}
	var out []Bar
	for _, p := range rows {
		ts, err := strconv.ParseInt(p.Timestamp, 10, 64)
		if err != nil {
			return nil, err
		}
		b, err := ohlcv(ts, [5]string{p.Open, p.High, p.Low, p.Close, p.Qty})
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (v publicV3) Klines(ctx context.Context, id, interval string, end int64, limit int) ([]Bar, error) {
	if g, ok, err := v.grouping(interval); err != nil || ok {
		if err != nil {
			return nil, err
		}
		return g.klines(ctx, v, id, end, limit, 1<<30)
	}
	var bars []Bar
	var delay pollDelay
	for len(bars) < limit {
		n := min(limit-len(bars), 1000)
		if !v.bank && end > 0 {
			n = min(n, 100)
		}
		page, err := v.page(ctx, id, interval, end, n)
		if err != nil {
			return nil, err
		}
		slices.SortFunc(page, func(a, b Bar) int { return cmp.Compare(a.T, b.T) })
		page = slices.CompactFunc(page, func(a, b Bar) bool { return a.T == b.T })
		page = slices.DeleteFunc(page, func(b Bar) bool { return b.T <= 0 || end > 0 && b.T > end })
		if len(page) == 0 {
			break
		}
		page = page[max(0, len(page)-n):]
		bars = append(page, bars...)
		end = page[0].T - 1
		if end <= 0 || len(bars) >= limit {
			break
		}
		if err := delay.wait(ctx, 120*time.Millisecond); err != nil {
			return nil, err
		}
	}
	return bars, nil
}
func (b publicV3) Stream(ctx context.Context, symbol, interval string, fn func(bar Bar, closed bool, at int64)) error {
	if g, ok, err := b.grouping(interval); err != nil || ok {
		if err != nil {
			return err
		}
		return g.stream(ctx, b, symbol, fn)
	}
	var wait pollDelay
	for {
		got, err := b.Klines(ctx, symbol, interval, 0, 2)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		for _, bar := range got {
			fn(bar, false, now)
		}
		if err := wait.wait(ctx, 3*time.Second); err != nil {
			return err
		}
	}
}
