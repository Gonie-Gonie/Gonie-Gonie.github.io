package aitranslation

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func assertUsageCost(t *testing.T, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-12 {
		t.Fatalf("estimated cost = %v; want %.12f USD", got, want)
	}
}

func TestGenerateReportsUsageForAllProviders(t *testing.T) {
	tests := []struct {
		provider, model, body string
		tokens                int64
		cost                  float64
	}{
		{
			"openai", "gpt-6-luna",
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello"}]}],"usage":{"input_tokens":1000,"input_tokens_details":{"cached_tokens":300,"cache_write_tokens":200,"cache_write_tokens_details":{"ttl_30m_tokens":150,"ttl_12h_tokens":50}},"output_tokens":500,"output_tokens_details":{"reasoning_tokens":400},"total_tokens":1500}}`,
			1500, (500*0.10 + 300*0.01 + 150*0.125 + 50*0.25 + 500*0.50) / 1e6,
		},
		{
			"gemini", "gemini-4-neon",
			`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"Hello"}]}}],"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":300,"candidatesTokenCount":100,"thoughtsTokenCount":400,"toolUsePromptTokenCount":50,"totalTokenCount":1550}}`,
			1550, (750*3.0 + 300*0.15 + 500*15.0) / 1e6,
		},
		{
			"claude", "claude-sonnet-5-5",
			`{"stop_reason":"end_turn","content":[{"type":"text","text":"Hello"}],"usage":{"input_tokens":500,"cache_read_input_tokens":300,"cache_creation_input_tokens":200,"cache_creation":{"ephemeral_5m_input_tokens":150,"ephemeral_1h_input_tokens":50},"output_tokens":500}}`,
			1500, (500*2.0 + 300*0.10 + 150*2.5 + 50*4.0 + 500*10.0) / 1e6,
		},
	}
	for _, tc := range tests {
		t.Run(tc.provider, func(t *testing.T) {
			var reports []Usage
			client := Client{
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return response(http.StatusOK, tc.body), nil }),
				OnUsage:   func(usage Usage) { reports = append(reports, usage) },
			}
			answer, err := client.Generate(context.Background(), Options{Provider: tc.provider, Model: tc.model, Thinking: "medium", APIKey: "test-key-secret"}, "Private instruction", "Private profile")
			if err != nil || answer != "Hello" || len(reports) != 1 {
				t.Fatalf("Generate() = %q, %v; usage reports = %d", answer, err, len(reports))
			}
			u := reports[0]
			if u.Provider != tc.provider || u.Model != tc.model || u.Thinking != "medium" || !u.TokensKnown || u.TotalTokens != tc.tokens {
				t.Fatalf("wrong usage report: %+v", u)
			}
			assertUsageCost(t, u.CostUSD, tc.cost)
			encoded, err := json.Marshal(u)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"test-key-secret", "Private instruction", "Private profile", "Hello"} {
				if strings.Contains(string(encoded), secret) {
					t.Fatal("private generation data escaped in the usage metadata")
				}
			}
		})
	}
}

func TestGenerateUsageCountsUnusableHTTPResponsesOnlyOnce(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		wantCalls  int
		known      bool
		wantTokens int64
	}{
		{"incomplete", `{"status":"incomplete","usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`, 200, 1, true, 5},
		{"missing", `{"status":"incomplete"}`, 200, 1, false, 0},
		{"malformed", `not JSON`, 200, 1, false, 0},
		{"oversized", strings.Repeat("x", maxResponseSize+1), 200, 1, false, 0},
		{"provider rejected", `{"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`, 401, 0, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reports []Usage
			client := Client{
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return response(tc.status, tc.body), nil }),
				OnUsage:   func(usage Usage) { reports = append(reports, usage) },
			}
			answer, err := client.Generate(context.Background(), Options{Provider: "openai", APIKey: "test-key"}, "translate", "text")
			if err == nil || answer != "" || len(reports) != tc.wantCalls {
				t.Fatalf("Generate() = %q, %v; usage reports = %d; want %d", answer, err, len(reports), tc.wantCalls)
			}
			if tc.wantCalls == 1 {
				u := reports[0]
				if u.Model != DefaultModel("openai") || u.Thinking != "" || u.TokensKnown != tc.known || u.TotalTokens != tc.wantTokens || (u.CostUSD != nil) != tc.known {
					t.Fatalf("wrong report: %+v", u)
				}
			}
		})
	}
	t.Run("transport failed", func(t *testing.T) {
		client := Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }),
			OnUsage:   func(Usage) { t.Error("reported usage without an accepted response") },
		}
		if _, err := client.Generate(context.Background(), Options{Provider: "openai", APIKey: "test-key"}, "translate", "text"); err == nil {
			t.Fatal("expected transport error")
		}
	})
	t.Run("invalid request", func(t *testing.T) {
		client := Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("invalid request sent"); return nil, nil }),
			OnUsage:   func(Usage) { t.Error("reported usage without a request") },
		}
		if _, err := client.Generate(context.Background(), Options{Provider: "openai"}, "translate", "text"); err == nil {
			t.Fatal("expected validation error")
		}
	})
}

func TestUsageMissingOrMalformedBreakdown(t *testing.T) {
	now := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		provider, body string
		known          bool
		count          int64
		priced         bool
	}{
		{"openai", `{"usage":{"input_tokens":0,"output_tokens":0,"total_tokens":0}}`, true, 0, true},
		{"openai", `{"usage":null}`, false, 0, false},
		{"openai", `{"usage":{"total_tokens":22}}`, true, 22, false},
		{"openai", `{"usage":{"input_tokens":10,"output_tokens":20}}`, true, 30, true},
		{"openai", `{"usage":{"input_tokens":10,"output_tokens":20,"total_tokens":40}}`, true, 40, false},
		{"openai", `{"usage":{"input_tokens":-1,"output_tokens":5,"total_tokens":3}}`, true, 3, false},
		{"openai", `{"usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":11},"output_tokens":20,"total_tokens":30}}`, true, 30, false},
		{"openai", `{"usage":{"input_tokens":10,"input_tokens_details":{"cache_write_tokens":5,"cache_write_tokens_details":{"ttl_30m_tokens":2}},"output_tokens":20,"total_tokens":30}}`, true, 30, false},
		{"openai", `{"usage":{"input_tokens":10,"output_tokens":20,"total_tokens":-1}}`, false, 0, false},
		{"gemini", `{"usageMetadata":{"promptTokenCount":15,"totalTokenCount":15}}`, true, 15, true},
		{"gemini", `{"usageMetadata":{"promptTokenCount":15,"totalTokenCount":19}}`, true, 19, false},
		{"gemini", `{"usageMetadata":{"promptTokenCount":15,"thoughtsTokenCount":4,"totalTokenCount":19}}`, true, 19, true},
		{"gemini", `{"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":9223372036854775807,"thoughtsTokenCount":1}}`, false, 0, false},
		{"claude", `{"usage":{"input_tokens":20,"output_tokens":5,"cache_read_input_tokens":10,"cache_creation_input_tokens":3}}`, true, 38, true},
		{"claude", `{"usage":{"input_tokens":20,"output_tokens":5,"cache_creation_input_tokens":3,"cache_creation":{"ephemeral_5m_input_tokens":4}}}`, false, 0, false},
		{"claude", `{"usage":{"input_tokens":9223372036854775807,"output_tokens":1}}`, false, 0, false},
	} {
		t.Run(tc.provider+tc.body, func(t *testing.T) {
			u := usageForResponse(Options{Provider: tc.provider, Model: DefaultModel(tc.provider)}, []byte(tc.body), now)
			if u.TokensKnown != tc.known || u.TotalTokens != tc.count || (u.CostUSD != nil) != tc.priced {
				t.Fatalf("usage = %+v; expected tokens = %d, known = %v, priced = %v", u, tc.count, tc.known, tc.priced)
			}
		})
	}
}

func TestStandardPricesForModelCatalog(t *testing.T) {
	now := time.Date(2026, time.December, 13, 0, 0, 0, 0, time.UTC)
	for _, provider := range []string{"openai", "gemini", "claude"} {
		for _, model := range ModelChoices(provider) {
			if cost := standardCostUSD(provider, model.ID, usageBreakdown{input: 1, output: 1}, now); cost == nil || *cost <= 0 {
				t.Errorf("missing public price for %s / %s", provider, model.ID)
			}
		}
	}
	if got := standardCostUSD("openai", "new-unpriced-model", usageBreakdown{input: 5}, now); got != nil {
		t.Errorf("unpriced model reported a price: %v", *got)
	}
	if got := standardCostUSD("openai", "gpt-5.4-mini", usageBreakdown{input: 5, writeShort: 5}, now); got != nil {
		t.Errorf("unpriced cache write reported a price: %v", *got)
	}
	counts := usageBreakdown{input: 800, cacheRead: 200, output: 100}
	assertUsageCost(t, standardCostUSD("gemini", "gemini-4-hydrogen", counts, now), (800*1.50+200*0.075+100*7.50)/1e6)
	assertUsageCost(t, standardCostUSD("gemini", "gemini-4-carbon", counts, now), (800*4+200*0.20+100*20)/1e6)
	assertUsageCost(t, standardCostUSD("openai", "gpt-6.3-astra", counts, now), (800*8+200*0.40+100*40)/1e6)
	fable := usageBreakdown{input: 800, cacheRead: 200, output: 100, writeShort: 50, writeLong: 25}
	assertUsageCost(t, standardCostUSD("claude", "claude-fable-5-2", fable, now), (800*8+200*0.20+100*40+50*10+25*16)/1e6)
	// Long context pricing considers cache as part of total prompt length.
	assertUsageCost(t, standardCostUSD("openai", "gpt-6.3-astra", usageBreakdown{input: 272000, cacheRead: 1, output: 100}, now), (272000*16+0.80+100*60)/1e6)
	assertUsageCost(t, standardCostUSD("openai", "gpt-6-luna", usageBreakdown{input: 200000, cacheRead: 73000, output: 100}, now), (200000*0.20+73000*0.02+100*0.75)/1e6)
	assertUsageCost(t, standardCostUSD("openai", "gpt-6-luna", usageBreakdown{input: 272000, output: 100}, now), (272000*0.10+100*0.50)/1e6)
	assertUsageCost(t, standardCostUSD("claude", "claude-haiku-5-5", usageBreakdown{input: 50000, cacheRead: 50001, output: 100}, now), (50000*0.50+50001*0.05+100*2.50)/1e6)
	assertUsageCost(t, standardCostUSD("claude", "claude-haiku-5-5", usageBreakdown{input: 50000, cacheRead: 50000, output: 100}, now), (50000*0.10+50000*0.01+100*0.50)/1e6)
	// Gemini's published standard promotion changes on January 1, 2027.
	for _, model := range []string{"gemini-3.8-flash", "gemini-3.6-flash"} {
		assertUsageCost(t, standardCostUSD("gemini", model, counts, now), (800*0.75+200*0.075+100*3.75)/1e6)
		assertUsageCost(t, standardCostUSD("gemini", model, counts, time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)), (800*1.5+200*0.15+100*7.5)/1e6)
	}
}
