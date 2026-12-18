package httpfetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseProviderConfigPrice_OpenAIPSPOverrideAndFallback(t *testing.T) {
	raw := []byte(`{
		"country_code": "CL",
		"currency_config": {
			"symbol_code": "CLP",
			"promax": {
				"month": {
					"amount": 509990.0,
					"tax": "inclusive",
					"psp_override": {"amount": 428563.0, "tax": "exclusive"}
				}
			}
		}
	}`)

	excl, err := ParseProviderConfigPrice(raw, "openai", "CL", "promax", "exclusive")
	if err != nil {
		t.Fatalf("exclusive parse error: %v", err)
	}
	if !excl.UsedPSPOverride || excl.Amount != 428563.0 || excl.Currency != "CLP" || excl.TaxInclusive {
		t.Fatalf("unexpected exclusive quote: %+v", excl)
	}

	incl, err := ParseProviderConfigPrice(raw, "openai", "CL", "promax", "inclusive")
	if err != nil {
		t.Fatalf("inclusive parse error: %v", err)
	}
	if incl.UsedPSPOverride || incl.Amount != 509990.0 || !incl.TaxInclusive {
		t.Fatalf("unexpected inclusive quote: %+v", incl)
	}
}

func TestParseProviderConfigPrice_ClaudePlans(t *testing.T) {
	raw := []byte(`{
		"country": "US",
		"currency": "USD",
		"plans": {
			"pro_monthly": {"amount_minor": 2000, "amount_minor_incl_tax": null, "currency": "USD"},
			"max_20x_monthly": {"amount_minor": 20000, "amount_minor_incl_tax": 22000, "currency": "USD"}
		}
	}`)

	q1, err := ParseProviderConfigPrice(raw, "claude", "US", "pro_monthly", "exclusive")
	if err != nil {
		t.Fatalf("claude parse err: %v", err)
	}
	if q1.Amount != 20.0 || q1.Currency != "USD" || q1.TaxInclusive {
		t.Fatalf("unexpected claude quote: %+v", q1)
	}

	q2, err := ParseProviderConfigPrice(raw, "claude", "US", "max_20x_monthly", "inclusive")
	if err != nil {
		t.Fatalf("claude incl parse err: %v", err)
	}
	if q2.Amount != 220.0 || !q2.TaxInclusive {
		t.Fatalf("unexpected claude incl quote: %+v", q2)
	}
}

func TestFetchCNYRates_FallbackToCoinbase(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer primary.Close()

	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"currency":"CNY","rates":{"USD":"0.149","CLP":"151.05"}}}`))
	}))
	defer fallback.Close()

	fetcher := NewWithEndpoints(http.DefaultClient, "http://127.0.0.1", primary.URL, fallback.URL)
	rates, err := fetcher.FetchCNYRates(context.Background())
	if err != nil {
		t.Fatalf("fetch rates err: %v", err)
	}
	if rates["USD"] != 0.149 || rates["CLP"] != 151.05 || rates["CNY"] != 1 {
		t.Fatalf("unexpected rates: %+v", rates)
	}
}
