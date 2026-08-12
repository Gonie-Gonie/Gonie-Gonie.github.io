package main

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/aitranslation"
)

func usageTestStore(t *testing.T) aiUsageStore {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	return aiUsageStore{path: filepath.Join(t.TempDir(), "usage.dpapi")}
}

func usageTestCost(cost float64) *float64 { return &cost }

func usageTestRecord(t *testing.T, store aiUsageStore, date, category, provider, model, thinking string, tokens int64, tokensKnown bool, cost *float64) {
	t.Helper()
	if err := store.record(date, category, aitranslation.Usage{
		Provider: provider, Model: model, Thinking: thinking,
		TotalTokens: tokens, TokensKnown: tokensKnown, CostUSD: cost,
	}); err != nil {
		t.Fatalf("record %s/%s/%s/%s/%s: %v", date, category, provider, model, thinking, err)
	}
}

func usageTestCheckBucket(t *testing.T, got, want AITranslationUsageBucket) {
	t.Helper()
	if got.Count != want.Count || got.Tokens != want.Tokens || got.UnknownTokens != want.UnknownTokens ||
		got.UnknownCost != want.UnknownCost || math.Abs(got.EstimatedCostUSD-want.EstimatedCostUSD) > 1e-12 {
		t.Fatalf("usage bucket = %+v, want %+v", got, want)
	}
}

func TestAITranslationUsageGroupsDatesModelsAndThinking(t *testing.T) {
	store := usageTestStore(t)
	const luna = "gpt-6-luna"
	const sol = "gpt-6.2-sol"
	const gemini = "gemini-3.8-flash"

	usageTestRecord(t, store, "2026-12-06", aiUsageSummary, "openai", luna, "medium", 999, true, usageTestCost(.10))
	usageTestRecord(t, store, "2026-12-07", aiUsageSummary, "openai", luna, "medium", 100, true, usageTestCost(.012))
	usageTestRecord(t, store, "2026-12-07", aiUsageSummary, "openai", luna, "medium", 60, true, nil)
	usageTestRecord(t, store, "2026-12-07", aiUsageTranslation, "openai", luna, "medium", 0, false, nil)
	usageTestRecord(t, store, "2026-12-07", aiUsageTranslation, "openai", luna, "medium", 12, true, usageTestCost(.0012))
	// Another model or thinking level on the same date must start another row.
	usageTestRecord(t, store, "2026-12-07", aiUsageTranslation, "openai", luna, "low", 10, true, usageTestCost(.0002))
	usageTestRecord(t, store, "2026-12-07", aiUsageSummary, "openai", sol, "medium", 37, true, usageTestCost(.004))
	usageTestRecord(t, store, "2026-12-07", aiUsageSummary, "gemini", gemini, "", 50, true, usageTestCost(.002))
	usageTestRecord(t, store, "2026-12-08", aiUsageSummary, "openai", luna, "medium", 200, true, usageTestCost(.024))
	usageTestRecord(t, store, "2026-12-09", aiUsageTranslation, "openai", luna, "medium", 103, true, nil)
	usageTestRecord(t, store, "2026-12-10", aiUsageTranslation, "openai", sol, "medium", 888, true, usageTestCost(.12))

	// A new store instance must read the persisted records, not an in-memory cache.
	report, err := (aiUsageStore{path: store.path}).report(AITranslationUsageQuery{
		StartDate: "2026-12-07", EndDate: "2026-12-09",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Days) != 6 {
		t.Fatalf("got %d usage groups; want six", len(report.Days))
	}
	if report.Days[0].Date != "2026-12-09" || report.Days[len(report.Days)-1].Date != "2026-12-07" {
		t.Fatalf("inclusive date range was not returned in descending order: %+v", report.Days)
	}
	type group struct{ date, provider, model, thinking string }
	rows := make(map[group]AITranslationUsageDay)
	for i, row := range report.Days {
		if i > 0 && report.Days[i-1].Date < row.Date {
			t.Fatal("usage groups are not sorted descending by date")
		}
		key := group{row.Date, row.Provider, row.Model, row.Thinking}
		if _, exists := rows[key]; exists {
			t.Fatalf("duplicate group: %+v", key)
		}
		rows[key] = row
	}
	checkRow := func(key group, summary, translation AITranslationUsageBucket) {
		t.Helper()
		row, exists := rows[key]
		if !exists {
			t.Fatalf("missing group: %+v", key)
		}
		usageTestCheckBucket(t, row.Summary, summary)
		usageTestCheckBucket(t, row.Translation, translation)
	}
	zero := AITranslationUsageBucket{}
	checkRow(group{"2026-12-07", "openai", luna, "medium"},
		AITranslationUsageBucket{Count: 2, Tokens: 160, UnknownCost: 1, EstimatedCostUSD: .012},
		AITranslationUsageBucket{Count: 2, Tokens: 12, UnknownTokens: 1, UnknownCost: 1, EstimatedCostUSD: .0012})
	checkRow(group{"2026-12-07", "openai", luna, "low"}, zero,
		AITranslationUsageBucket{Count: 1, Tokens: 10, EstimatedCostUSD: .0002})
	checkRow(group{"2026-12-07", "openai", sol, "medium"},
		AITranslationUsageBucket{Count: 1, Tokens: 37, EstimatedCostUSD: .004}, zero)
	checkRow(group{"2026-12-07", "gemini", gemini, ""},
		AITranslationUsageBucket{Count: 1, Tokens: 50, EstimatedCostUSD: .002}, zero)
	checkRow(group{"2026-12-08", "openai", luna, "medium"},
		AITranslationUsageBucket{Count: 1, Tokens: 200, EstimatedCostUSD: .024}, zero)
	checkRow(group{"2026-12-09", "openai", luna, "medium"}, zero,
		AITranslationUsageBucket{Count: 1, Tokens: 103, UnknownCost: 1})
	usageTestCheckBucket(t, report.Totals.Summary,
		AITranslationUsageBucket{Count: 5, Tokens: 447, UnknownCost: 1, EstimatedCostUSD: .042})
	usageTestCheckBucket(t, report.Totals.Translation,
		AITranslationUsageBucket{Count: 4, Tokens: 125, UnknownTokens: 1, UnknownCost: 2, EstimatedCostUSD: .0014})

	sameDate, err := store.report(AITranslationUsageQuery{StartDate: "2026-12-07", EndDate: "2026-12-07"})
	if err != nil || len(sameDate.Days) != 4 {
		t.Fatalf("single-day date range: %+v, %v", sameDate, err)
	}
	usageTestCheckBucket(t, sameDate.Totals.Summary, AITranslationUsageBucket{Count: 4, Tokens: 247, UnknownCost: 1, EstimatedCostUSD: .018})
	usageTestCheckBucket(t, sameDate.Totals.Translation, AITranslationUsageBucket{Count: 3, Tokens: 22, UnknownTokens: 1, UnknownCost: 1, EstimatedCostUSD: .0014})
}

func TestAITranslationUsageEmptyAndInvalidRanges(t *testing.T) {
	store := usageTestStore(t)
	valid := AITranslationUsageQuery{StartDate: "2026-12-07", EndDate: "2026-12-09"}
	report, err := store.report(valid)
	if err != nil || len(report.Days) != 0 {
		t.Fatalf("empty usage store: %+v, %v", report, err)
	}
	usageTestCheckBucket(t, report.Totals.Summary, AITranslationUsageBucket{})
	usageTestCheckBucket(t, report.Totals.Translation, AITranslationUsageBucket{})
	for _, query := range []AITranslationUsageQuery{
		{StartDate: "2026-12-09", EndDate: "2026-12-07"},
		{StartDate: "2026-12-32", EndDate: "2027-01-01"},
		{StartDate: "2026-2-07", EndDate: "2026-12-09"},
		{StartDate: "2026-12-07", EndDate: "not-a-date"},
	} {
		if _, err := store.report(query); err == nil {
			t.Errorf("invalid date range accepted: %+v", query)
		}
	}
	usage := aitranslation.Usage{Provider: "openai", Model: "gpt-6-luna", Thinking: "medium", TotalTokens: 3, TokensKnown: true}
	if err := store.record("bad-date", aiUsageTranslation, usage); err == nil {
		t.Error("invalid record date accepted")
	}
	if err := store.record("2026-12-07", "unrecognized-category", usage); err == nil {
		t.Error("invalid record category accepted")
	}
	report, err = store.report(valid)
	if err != nil || len(report.Days) != 0 {
		t.Fatalf("invalid records changed store: %+v, %v", report, err)
	}
}

func TestAITranslationUsageStoreIsEncryptedAndIndependentOfKeyDeletion(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	settings := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	store := settings.usageStore()
	if store.path == settings.path || filepath.Dir(store.path) != filepath.Dir(settings.path) {
		t.Fatal("usage history must be a separate file in the local settings directory")
	}
	const key = "mock-usage-test-key-not-on-disk"
	const summary = "private context not stored in usage log"
	if err := settings.write(aiTranslationPreferences{
		Provider: "openai", Model: "gpt-6-luna", APIKey: key,
		Thinking: "medium", ContextMode: aiContextProfile, Summary: summary,
	}); err != nil {
		t.Fatal(err)
	}
	usageTestRecord(t, store, "2026-12-09", aiUsageSummary, "openai", "gpt-6-luna", "medium", 400, true, usageTestCost(.041))
	ciphertext, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(ciphertext) || bytes.Contains(ciphertext, []byte("gpt-6-luna")) || bytes.Contains(ciphertext, []byte("2026-12-09")) {
		t.Fatal("usage history is plaintext")
	}
	plaintext, err := unprotectAITranslationData(ciphertext)
	if err != nil || !json.Valid(plaintext) {
		t.Fatal("usage history could not be decrypted as JSON")
	}
	defer clear(plaintext)
	for _, forbidden := range []string{key, summary, `"api_key"`, `"context_summary"`} {
		if bytes.Contains(plaintext, []byte(forbidden)) {
			t.Fatal("usage history contains a private credential or context")
		}
	}
	// The actual key deletion code must delete the settings file only.
	if _, err := saveAITranslationSettings(settings, AITranslationSettingsInput{ClearAPIKey: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(settings.path); !os.IsNotExist(err) {
		t.Fatalf("key file remains after deletion: %v", err)
	}
	retained, err := os.ReadFile(store.path)
	if err != nil || !bytes.Equal(ciphertext, retained) {
		t.Fatal("key deletion changed independent usage history")
	}
	report, err := settings.usageStore().report(AITranslationUsageQuery{StartDate: "2026-12-09", EndDate: "2026-12-09"})
	if err != nil || len(report.Days) != 1 {
		t.Fatalf("history disappeared after key deletion: %+v, %v", report, err)
	}
	usageTestCheckBucket(t, report.Totals.Summary, AITranslationUsageBucket{Count: 1, Tokens: 400, EstimatedCostUSD: .041})
}

func TestAITranslationUsageDoesNotSilentlyReplaceCorruptHistory(t *testing.T) {
	store := usageTestStore(t)
	corrupt := []byte("corrupt usage store")
	if err := os.WriteFile(store.path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.report(AITranslationUsageQuery{StartDate: "2026-12-09", EndDate: "2026-12-09"}); err == nil {
		t.Error("corrupt history silently treated as empty")
	}
	if err := store.record("2026-12-09", aiUsageTranslation, aitranslation.Usage{
		Provider: "openai", Model: "gpt-6-luna", Thinking: "medium", TotalTokens: 200, TokensKnown: true,
	}); err == nil {
		t.Error("corrupt usage history silently replaced")
	}
	got, err := os.ReadFile(store.path)
	if err != nil || !bytes.Equal(got, corrupt) {
		t.Fatal("corrupt history unexpectedly changed")
	}
}

type usageTestTransport func(*http.Request) (*http.Response, error)

func (transport usageTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func usageTestResponse(code int, body string) usageTestTransport {
	return func(req *http.Request) (*http.Response, error) {
		// No network call: the provider HTTP response is supplied directly.
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func TestAITranslationUsageRecordsOnlyExplicitSummaryWithDraftModel(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	settings := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	app := &App{}
	startDate := time.Now().Format(time.DateOnly)
	input := AITranslationSettingsInput{Provider: "openai", APIKey: "mock-api-key", Model: "gpt-6-luna", Thinking: "low", ContextMode: aiContextProfile}
	if _, err := saveAITranslationSettings(settings, input); err != nil {
		t.Fatal(err)
	}
	draft := AITranslationContextInput{Provider: "openai", Model: "gpt-6.2-astra", Thinking: "high"}
	client := app.aiUsageClient(settings, aiUsageSummary)
	client.Transport = usageTestResponse(http.StatusOK, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Profile glossary"}]}],"usage":{"input_tokens":100,"output_tokens":20,"total_tokens":120}}`)
	result, err := refreshAITranslationContext(t.Context(), root, settings, draft, client)
	if err != nil || result.ContextSummary != "Profile glossary" {
		t.Fatalf("explicit summary refresh failed: %v", err)
	}
	input.APIKey = ""
	input.Thinking = "medium"
	if result, err := saveAITranslationSettings(settings, input); err != nil || result.ContextSummary != "Profile glossary" {
		t.Fatalf("subsequent save did not preserve the explicit summary: %v", err)
	}
	report, err := settings.usageStore().report(AITranslationUsageQuery{StartDate: startDate, EndDate: time.Now().Format(time.DateOnly)})
	if err != nil || len(report.Days) != 1 || report.Totals.Summary.Count != 1 || report.Totals.Summary.Tokens != 120 || report.Totals.Translation.Count != 0 {
		t.Fatalf("usage was not limited to the explicit summary refresh: %v", err)
	}
	if day := report.Days[0]; day.Model != draft.Model || day.Provider != draft.Provider || day.Thinking != draft.Thinking {
		t.Fatal("usage did not identify the model selected when refreshing")
	}
}

func TestAITranslationUsageClientAccountsForConcurrentProviderResponses(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	settings := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	app := &App{}
	startDate := time.Now().Format(time.DateOnly)
	const responseWithUsage = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"English"}]}],"usage":{"input_tokens":100,"output_tokens":20,"total_tokens":120,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`
	opts := aitranslation.Options{Provider: "openai", APIKey: "mock-api-key", Model: "gpt-6-luna", Thinking: "medium"}
	summary := app.aiUsageClient(settings, aiUsageSummary)
	summary.Transport = usageTestResponse(http.StatusOK, responseWithUsage)
	translation := app.aiUsageClient(settings, aiUsageTranslation)
	translation.Transport = usageTestResponse(http.StatusOK, responseWithUsage)

	// Simulate separate translation and context-summary responses finishing
	// together. All increments should survive the shared read/modify/write.
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		client := translation
		if i < 4 {
			client = summary
		}
		wg.Add(1)
		go func(client aitranslation.Client) {
			defer wg.Done()
			answer, err := client.Generate(t.Context(), opts, "Translate", "안녕하세요")
			if err != nil || answer != "English" {
				t.Errorf("mock Generate = %q, %v", answer, err)
			}
		}(client)
	}
	wg.Wait()

	// Provider returned billable tokens but text was unusable. It still
	// belongs in usage. A non-2xx response has no usable accounting data.
	translation.Transport = usageTestResponse(http.StatusOK, `{"status":"incomplete","usage":{"input_tokens":5,"output_tokens":7,"total_tokens":12}}`)
	if _, err := translation.Generate(t.Context(), opts, "Translate", "한국어"); err == nil {
		t.Error("incomplete response unexpectedly returned a translation")
	}
	translation.Transport = usageTestResponse(http.StatusUnauthorized, `{}`)
	if _, err := translation.Generate(t.Context(), opts, "Translate", "한국어"); err == nil {
		t.Error("unauthorized response unexpectedly succeeded")
	}
	endDate := time.Now().Format(time.DateOnly)
	report, err := settings.usageStore().report(AITranslationUsageQuery{StartDate: startDate, EndDate: endDate})
	if err != nil {
		t.Fatal(err)
	}
	if report.Totals.Summary.Count != 4 || report.Totals.Summary.Tokens != 480 || report.Totals.Summary.UnknownTokens != 0 ||
		report.Totals.Translation.Count != 9 || report.Totals.Translation.Tokens != 972 || report.Totals.Translation.UnknownTokens != 0 {
		t.Fatalf("concurrent calls lost or misclassified usage: %+v", report.Totals)
	}
	if len(report.Days) > 2 {
		t.Fatalf("identical model/thinking calls were unnecessarily split: %+v", report.Days)
	}
	if app.aiUsageWarning != "" {
		t.Fatalf("recording unexpectedly failed: %s", app.aiUsageWarning)
	}
}

func TestAITranslationUsageClientRecordingFailureDoesNotDiscardTranslation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	settings := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	// A corrupt usage log exercises the same failure path as unavailable disk.
	corrupt := []byte("corrupt usage log")
	if err := os.WriteFile(settings.usageStore().path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	translation := app.aiUsageClient(settings, aiUsageTranslation)
	translation.Transport = usageTestResponse(http.StatusOK, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"English"}]}],"usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}`)
	answer, err := translation.Generate(t.Context(), aitranslation.Options{Provider: "openai", APIKey: "mock-api-key", Model: "gpt-6-luna"}, "Translate", "한국어")
	if err != nil || answer != "English" {
		t.Fatalf("a recording failure discarded a paid API response: %q, %v", answer, err)
	}
	if app.aiUsageWarning == "" {
		t.Fatal("recording failure did not set a usage warning")
	}
	file, err := os.ReadFile(settings.usageStore().path)
	if err != nil || !bytes.Equal(file, corrupt) {
		t.Fatal("recording failure unexpectedly overwrote corrupted history")
	}
}
