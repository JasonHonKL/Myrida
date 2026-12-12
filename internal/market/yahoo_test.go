package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JasonHonKL/Myrida/internal/domain"
	"github.com/shopspring/decimal"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestYahooProviderQuotesHistoryAndFX(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/v8/finance/chart/AAPL"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"chart": {
					"result": [{
						"meta": {
							"currency": "USD",
							"symbol": "AAPL",
							"shortName": "Apple Inc.",
							"regularMarketPrice": 242.50,
							"chartPreviousClose": 235.00
						},
						"timestamp": [1765324800, 1765411200],
						"indicators": {
							"quote": [{
								"close": [240.00, 242.50]
							}]
						}
					}],
					"error": null
				}
			}`))
		case strings.Contains(r.URL.Path, "/v8/finance/chart/EURUSD=X") || strings.Contains(r.URL.Path, "/v8/finance/chart/EURUSD%3DX"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"chart": {
					"result": [{
						"meta": {
							"currency": "USD",
							"symbol": "EURUSD=X",
							"shortName": "EUR/USD",
							"regularMarketPrice": 1.085,
							"chartPreviousClose": 1.080
						},
						"timestamp": [1765411200],
						"indicators": {"quote": [{"close": [1.085]}]}
					}],
					"error": null
				}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found"}}}`))
		}
	})

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	yp := NewYahooProviderWithBaseURL("https://mock.yahoo.local", mockClient)
	ctx := context.Background()

	quotes, err := yp.FetchQuotes(ctx, []string{"aapl", "EURUSD=X"})
	if err != nil {
		t.Fatalf("FetchQuotes failed: %v", err)
	}
	if len(quotes) != 2 {
		t.Fatalf("expected 2 quotes, got %d", len(quotes))
	}

	qMap := make(map[string]domain.Quote)
	for _, q := range quotes {
		qMap[q.Symbol] = q
	}
	if !qMap["AAPL"].Price.Equal(decimal.RequireFromString("242.5")) || !qMap["AAPL"].PrevClose.Equal(decimal.RequireFromString("235")) {
		t.Fatalf("unexpected AAPL quote: %+v", qMap["AAPL"])
	}

	// Direct & inverse FX lookup.
	eurToUSD, ok := ResolveFXRate("EUR", "USD", qMap)
	if !ok || !eurToUSD.Equal(decimal.RequireFromString("1.085")) {
		t.Fatalf("expected EUR->USD 1.085, got %s (ok=%v)", eurToUSD, ok)
	}
	usdToEUR, ok := ResolveFXRate("USD", "EUR", qMap)
	if !ok || !usdToEUR.Round(4).Equal(decimal.RequireFromString("0.9217")) {
		t.Fatalf("expected inverse USD->EUR ~0.9217, got %s (ok=%v)", usdToEUR.Round(4), ok)
	}

	// History test: on multi-day range, prevClose uses second-to-last bar (240.00) rather than 1mo-ago chartPreviousClose (235.00).
	hist, hq, err := yp.FetchHistory(ctx, "AAPL", domain.Range1M)
	if err != nil {
		t.Fatalf("FetchHistory failed: %v", err)
	}
	if len(hist) != 2 || !hist[0].ClosePrice.Equal(decimal.RequireFromString("240")) {
		t.Fatalf("unexpected history: %+v", hist)
	}
	if hq == nil || !hq.PrevClose.Equal(decimal.RequireFromString("240")) {
		t.Fatalf("expected multi-day FetchHistory prevClose=240, got %+v", hq)
	}
}
