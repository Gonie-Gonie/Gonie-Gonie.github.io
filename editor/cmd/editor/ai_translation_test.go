package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/aitranslation"
)

type fakeAITextGenerator func(context.Context, aitranslation.Options, string, string) (string, error)

func (generate fakeAITextGenerator) Generate(ctx context.Context, opts aitranslation.Options, instruction, input string) (string, error) {
	return generate(ctx, opts, instruction, input)
}

func TestAITranslationRedactsBridgeFailureLogs(t *testing.T) {
	for _, message := range []string{
		`process message error: C{"name":"main.App.SaveAITranslationSettings","args":[{"api_key":"mock-key"}]}`,
		`process message error: C{"name":"main.App.RefreshAITranslationContext","args":[{"api_key":"mock-key"}]}`,
		`process message error: C{"name":"main.App.TranslateToEnglish","args":[{"text":"private field"}]}`,
		`malformed arguments: {"api_key":"mock-key"}`,
		`json call result data: {"result":{"context_summary":"private field"}}`,
	} {
		if result := redactAIBridgeLog(message); result == message || strings.Contains(result, "mock-key") || strings.Contains(result, "private field") {
			t.Fatal("sensitive bridge message was logged")
		}
	}
	if result := redactAIBridgeLog("other editor message"); result != "other editor message" {
		t.Fatal("unrelated editor message was changed")
	}
}

func TestAITranslationPublicContextSummary(t *testing.T) {
	const key = "mock-api-key"
	const summary = "Academic context\nTerminology and tone"
	store := aiTranslationStore{path: "settings.dpapi"}
	for _, test := range []struct {
		name, mode, key, summary, expected string
	}{
		{"profile context", aiContextProfile, key, summary, summary},
		{"text only", aiContextTextOnly, key, summary, summary},
		{"no credential", aiContextTextOnly, "", summary, summary},
		{"no summary", aiContextProfile, key, "", ""},
		{"credential echo", aiContextProfile, key, "Unexpected " + key + " in " + summary, "Unexpected [redacted] in " + summary},
	} {
		t.Run(test.name, func(t *testing.T) {
			prefs := aiTranslationPreferences{Provider: "openai", APIKey: test.key, ContextMode: test.mode, Summary: test.summary}
			response := store.public(prefs)
			if response.ContextSummary != test.expected || response.HasAPIKey != (test.key != "") {
				t.Fatal("wrong readable context or credential availability")
			}
			encoded, err := json.Marshal(response)
			if err != nil || bytes.Contains(encoded, []byte(key)) || bytes.Contains(encoded, []byte(`"api_key"`)) {
				t.Fatal("settings response exposed a credential")
			}
			var payload map[string]any
			if err := json.Unmarshal(encoded, &payload); err != nil || payload["context_summary"] != test.expected {
				t.Fatal("settings response did not provide the expected context summary")
			}
		})
	}
}

func TestAITranslationSentenceCase(t *testing.T) {
	const translation = "Heating demand: A study using EnergyPlus and HVAC data"
	for _, mode := range []string{aiContextTextOnly, aiContextProfile} {
		t.Run(mode, func(t *testing.T) {
			prefs := aiTranslationPreferences{APIKey: "mock-api-key", ContextMode: mode, Summary: "Heating Demand"}
			for _, enabled := range []bool{true, false} {
				generator := fakeAITextGenerator(func(_ context.Context, _ aitranslation.Options, instruction, _ string) (string, error) {
					for _, rule := range []string{"sentence case", "never title case", "colon or semicolon", "proper names, acronyms"} {
						if strings.Contains(instruction, rule) != enabled {
							t.Errorf("sentence case %t: unexpected instruction for %q", enabled, rule)
						}
					}
					return translation, nil
				})
				input := AITranslationInput{Text: "난방 수요: EnergyPlus 및 HVAC 데이터를 활용한 연구", SentenceCase: enabled}
				if got, err := translateAIText(t.Context(), prefs, input, generator); err != nil || got != translation {
					t.Fatalf("translation = %q, %v", got, err)
				}
			}
		})
	}
}

func TestAITranslationSendsOnlySelectedContext(t *testing.T) {
	prefs := aiTranslationPreferences{
		Provider: "gemini", Model: "gemini-3.5-flash-lite", APIKey: "mock-api-key", Thinking: "medium",
		ContextMode: aiContextTextOnly, Summary: "Stored profile context",
	}
	const source = "**한국어 원문**\n[자료](https://example.org) 및 ++설명++"
	for _, test := range []struct {
		name, mode, summary string
		withContext         bool
	}{
		{"text only", aiContextTextOnly, "Stored profile context", false},
		{"profile summary", aiContextProfile, "Stored profile context", true},
		{"profile mode before first refresh", aiContextProfile, "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			prefs.ContextMode, prefs.Summary = test.mode, test.summary
			generator := fakeAITextGenerator(func(_ context.Context, opts aitranslation.Options, instruction, input string) (string, error) {
				if opts != prefs.options() {
					t.Fatalf("wrong configured options")
				}
				if !strings.Contains(instruction, "inline Markdown") || !strings.Contains(instruction, "Keep all URLs") {
					t.Error("missing formatting and link preservation instructions")
				}
				for _, rule := range []string{"interpret ambiguous words", "The source takes precedence", "never add background facts"} {
					if strings.Contains(instruction, rule) != test.withContext {
						t.Errorf("unexpected context instruction for %q", rule)
					}
				}
				if !test.withContext {
					if input != source {
						t.Fatal("text-only mode sent extra data")
					}
				} else {
					var payload map[string]string
					if err := json.Unmarshal([]byte(input), &payload); err != nil ||
						len(payload) != 2 || payload["source"] != source || payload["profile_summary"] != prefs.Summary {
						t.Fatalf("wrong profile context payload: %s", input)
					}
				}
				return "English text", nil
			})
			result, err := translateAIText(t.Context(), prefs, AITranslationInput{Text: source}, generator)
			if err != nil || result != "English text" {
				t.Fatalf("translation = %q, %v", result, err)
			}
		})
	}
}

func TestAITranslationLocalEncryptionProfileFilteringAndDelete(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	realStore, err := aiTranslationStoreForRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(root, realStore.path)
	if err == nil && filepath.IsLocal(relative) {
		t.Fatal("local credentials path is inside the repository")
	}
	store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	profilePath := filepath.Join(root, "data", "profile.json")
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	var profile map[string]any
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	profile["intro"].(map[string]any)["short_ko"] = "연구 소개 [보이는 텍스트](https://example.test/private) " +
		"![사진](photo-abc.png) data:image/png;base64,aaAA== some-user@example.test"
	profile["contact"].(map[string]any)["email"] = "private@example.test"
	profile["profile_card"].(map[string]any)["media"].(map[string]any)["src"] = "never-include-this.png"
	raw, err = json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profilePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	const key = "mock-key-not-plaintext-on-disk"
	const summary = "Saved academic context"
	var calls int
	generator := fakeAITextGenerator(func(_ context.Context, opts aitranslation.Options, _, input string) (string, error) {
		calls++
		if opts.APIKey != key || opts.Provider != "claude" || opts.Model != "claude-sonnet-5-5" {
			t.Fatal("summary request used the wrong credential or model")
		}
		for _, forbidden := range []string{"example.test", "never-include-this", "photo-abc", "data:image", key, "\"contact\""} {
			if strings.Contains(input, forbidden) {
				t.Fatalf("summary request included excluded content: %q", forbidden)
			}
		}
		if !strings.Contains(input, "연구 소개 보이는 텍스트") {
			t.Fatal("summary request omitted the profile text")
		}
		return summary, nil
	})
	// A refresh can use a typed, unsaved key and model selection without saving
	// those options. Later, the user's preferred translation model is saved.
	refreshInput := AITranslationContextInput{
		Provider: "claude", Model: "claude-sonnet-5-5", APIKey: key, Thinking: "high",
	}
	refreshed, err := refreshAITranslationContext(t.Context(), root, store, refreshInput, generator)
	if err != nil || refreshed.ContextSummary != summary || calls != 1 {
		t.Fatalf("unsaved refresh failed: %v", err)
	}
	defaultWithSummary := defaultAITranslationPreferences
	defaultWithSummary.Summary = summary
	if prefs, err := store.load(); err != nil || prefs != defaultWithSummary {
		t.Fatal("refresh persisted its temporary key, model, or settings")
	}
	input := AITranslationSettingsInput{
		Provider: "claude", Model: "claude-haiku-5-5", APIKey: key,
		Thinking: "low", ContextMode: aiContextProfile, AutoTranslateOnBlur: true,
	}
	response, err := saveAITranslationSettings(store, input)
	if err != nil || !response.HasAPIKey || response.Model != input.Model ||
		response.ContextMode != aiContextProfile || response.ContextSummary != summary || !response.AutoTranslateOnBlur || calls != 1 {
		t.Fatalf("save = %#v, %v, calls=%d", response, err, calls)
	}
	if response.StorageDirectory != filepath.Dir(store.path) {
		t.Fatalf("save returned the wrong storage directory: %q", response.StorageDirectory)
	}
	publicJSON, err := json.Marshal(response)
	if err != nil || bytes.Contains(publicJSON, []byte(key)) || bytes.Contains(publicJSON, []byte(`"api_key"`)) || !bytes.Contains(publicJSON, []byte(summary)) {
		t.Fatal("save response exposed secret settings")
	}
	ciphertext, err := os.ReadFile(store.path)
	if err != nil || bytes.Contains(ciphertext, []byte(key)) || bytes.Contains(ciphertext, []byte(summary)) {
		t.Fatal("persisted key or summary was not protected")
	}
	prefs, err := store.load()
	if err != nil || prefs.APIKey != key || prefs.Model != input.Model || prefs.Summary != summary || !prefs.AutoTranslateOnBlur {
		t.Fatal("Windows user could not reopen encrypted settings")
	}
	if store.public(prefs).ContextSummary != summary || calls != 1 {
		t.Fatal("loading settings did not show the saved context, or called the generator again")
	}
	input.APIKey = ""
	input.Thinking = "medium"
	input.AutoTranslateOnBlur = false
	if response, err = saveAITranslationSettings(store, input); err != nil || response.ContextSummary != summary || calls != 1 {
		t.Fatalf("saving translation options unexpectedly changed the summary: %v", err)
	}
	if prefs, err := store.load(); err != nil || prefs.Thinking != "medium" || prefs.AutoTranslateOnBlur || prefs.Summary != summary || prefs.APIKey != key {
		t.Fatal("saving translation options did not retain credentials and summary")
	}
	response, err = saveAITranslationSettings(store, AITranslationSettingsInput{Provider: "gemini", ContextMode: aiContextTextOnly})
	if err != nil || response.HasAPIKey || response.Provider != "gemini" ||
		response.Model != aitranslation.DefaultModel("gemini") || response.ContextSummary != summary || response.AutoTranslateOnBlur || calls != 1 {
		t.Fatalf("provider switch = %#v, %v, calls=%d", response, err, calls)
	}
	// Even unreadable settings can be removed, with no profile or provider action.
	if err := os.WriteFile(store.path, []byte("corrupt mock settings"), 0o600); err != nil {
		t.Fatal(err)
	}
	response, err = saveAITranslationSettings(store, AITranslationSettingsInput{ClearAPIKey: true})
	if err != nil || response.HasAPIKey || response.ContextMode != aiContextTextOnly || response.ContextSummary != "" || response.AutoTranslateOnBlur || response.StorageDirectory != filepath.Dir(store.path) || calls != 1 {
		t.Fatalf("key deletion = %#v, %v, calls=%d", response, err, calls)
	}
	if _, err := os.Stat(store.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("credential file still exists after deletion: %v", err)
	}
}

func TestAITranslationPreservesSummaryUntilKeyDeletion(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	const key = "mock-api-key"
	for _, test := range []struct {
		name     string
		input    AITranslationSettingsInput
		keepsKey bool
	}{
		{"switch to text only", AITranslationSettingsInput{Provider: "openai", ContextMode: aiContextTextOnly}, true},
		{"delete key", AITranslationSettingsInput{ClearAPIKey: true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
			prefs := aiTranslationPreferences{Provider: "openai", Model: aitranslation.DefaultModel("openai"), APIKey: key, ContextMode: aiContextProfile, Summary: "Saved context"}
			if err := store.write(prefs); err != nil {
				t.Fatal(err)
			}
			expectedSummary := ""
			if test.keepsKey {
				expectedSummary = prefs.Summary
			}
			response, err := saveAITranslationSettings(store, test.input)
			if err != nil || response.ContextSummary != expectedSummary || response.HasAPIKey != test.keepsKey || response.ContextMode != aiContextTextOnly {
				t.Fatalf("unexpected summary state: %v", err)
			}
			current, err := store.load()
			if err != nil || current.Summary != expectedSummary || store.public(current).ContextSummary != expectedSummary || (current.APIKey != "") != test.keepsKey {
				t.Fatal("stored summary state did not match the action")
			}
		})
	}
}

func TestAITranslationSaveProfileModeBeforeFirstRefresh(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	input := AITranslationSettingsInput{Provider: "openai", Model: "gpt-6-luna", Thinking: "low", APIKey: "mock-key", ContextMode: aiContextProfile}
	response, err := saveAITranslationSettings(store, input)
	if err != nil || !response.HasAPIKey || response.ContextMode != aiContextProfile || response.ContextSummary != "" || response.Model != input.Model {
		t.Fatalf("first save requested a summary or did not preserve options: %v", err)
	}
	if prefs, err := store.load(); err != nil || prefs.APIKey != input.APIKey || prefs.Summary != "" || prefs.ContextMode != aiContextProfile {
		t.Fatal("first-save settings could not be reopened before generating context")
	}
}

func TestAITranslationSaveRedactsRetiredCredentialFromExistingSummary(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	const oldKey = "mock-old-key"
	const newKey = "mock-new-key"
	prefs := aiTranslationPreferences{Provider: "openai", Model: aitranslation.DefaultModel("openai"), APIKey: oldKey, ContextMode: aiContextProfile, Summary: "Legacy context " + oldKey + " " + newKey}
	if err := store.write(prefs); err != nil {
		t.Fatal(err)
	}
	response, err := saveAITranslationSettings(store, AITranslationSettingsInput{Provider: "gemini", APIKey: newKey, ContextMode: aiContextTextOnly})
	if err != nil || response.ContextSummary != "Legacy context [redacted] [redacted]" {
		t.Fatalf("credential switch failed to protect the retained summary: %v", err)
	}
	if saved, err := store.load(); err != nil || saved.Summary != response.ContextSummary || saved.APIKey != newKey {
		t.Fatal("credential material remains in the retained summary")
	}
}

func TestAITranslationRefreshUsesSavedProfileAndDraftOptions(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	const key = "mock-refresh-api-key"
	const oldSummary = "Old saved context"
	const newSummary = "Refreshed saved context"
	const updatedIntro = "갱신된 연구 소개"
	original := aiTranslationPreferences{
		Provider: "claude", Model: "claude-haiku-5-5", APIKey: key, Thinking: "low",
		ContextMode: aiContextTextOnly, AutoTranslateOnBlur: true, Summary: oldSummary,
	}
	draft := AITranslationContextInput{Provider: "claude", Model: "claude-sonnet-5-5", Thinking: "high"}
	selected := aitranslation.Options{Provider: draft.Provider, Model: draft.Model, Thinking: draft.Thinking, APIKey: key}
	if err := store.write(original); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(root, "data", "profile.json")
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	var profile map[string]any
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	profile["intro"].(map[string]any)["short_ko"] = updatedIntro
	raw, err = json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profilePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	generator := fakeAITextGenerator(func(_ context.Context, opts aitranslation.Options, _, input string) (string, error) {
		calls++
		if opts != selected {
			t.Fatal("refresh did not use the draft provider configuration and matching saved key")
		}
		if !strings.Contains(input, updatedIntro) || strings.Contains(input, oldSummary) || strings.Contains(input, key) {
			t.Fatal("refresh did not send only the current saved profile context")
		}
		return newSummary, nil
	})
	response, err := refreshAITranslationContext(t.Context(), root, store, draft, generator)
	if err != nil || calls != 1 || response.ContextSummary != newSummary {
		t.Fatalf("unexpected refresh response: %v", err)
	}
	publicJSON, err := json.Marshal(response)
	if err != nil || bytes.Contains(publicJSON, []byte(key)) || bytes.Contains(publicJSON, []byte(`"api_key"`)) {
		t.Fatal("refresh response exposed the credential")
	}
	expected := original
	expected.Summary = newSummary
	if saved, err := store.load(); err != nil || saved != expected {
		t.Fatal("refresh changed saved preferences other than the summary")
	}
	ciphertext, err := os.ReadFile(store.path)
	if err != nil || bytes.Contains(ciphertext, []byte(key)) || bytes.Contains(ciphertext, []byte(newSummary)) {
		t.Fatal("refreshed settings were not protected")
	}
	if savedProfile, err := os.ReadFile(profilePath); err != nil || !bytes.Equal(savedProfile, raw) {
		t.Fatal("refresh unexpectedly changed the saved profile")
	}
	providerError := errors.New("synthetic summary refresh failure")
	const transientKey = "mock-temporary-gemini-key"
	otherProvider := AITranslationContextInput{Provider: "gemini", Model: "gemini-4-neon", Thinking: "high", APIKey: transientKey}
	for _, test := range []struct {
		name, summary string
		err           error
	}{
		{"provider error", "", providerError},
		{"empty result", "", nil},
		{"echoed current saved key", "Echoed credential: " + key, nil},
		{"echoed temporary key", "Echoed credential: " + transientKey, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			failed := fakeAITextGenerator(func(context.Context, aitranslation.Options, string, string) (string, error) {
				return test.summary, test.err
			})
			if _, err := refreshAITranslationContext(t.Context(), root, store, otherProvider, failed); err == nil ||
				(test.err != nil && !errors.Is(err, test.err)) {
				t.Fatalf("expected refresh failure: %v", err)
			} else if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), transientKey) {
				t.Fatal("refresh error exposed a credential")
			}
			if saved, err := store.load(); err != nil || saved != expected {
				t.Fatal("failed refresh changed saved settings")
			}
			if savedBytes, err := os.ReadFile(store.path); err != nil || !bytes.Equal(savedBytes, ciphertext) {
				t.Fatal("failed refresh rewrote the existing encrypted settings")
			}
		})
	}
	// A different selected provider may use a typed key for a summary, without
	// replacing the saved translation key or any other preference.
	response, err = refreshAITranslationContext(t.Context(), root, store, otherProvider,
		fakeAITextGenerator(func(_ context.Context, opts aitranslation.Options, _, _ string) (string, error) {
			if opts.Provider != otherProvider.Provider || opts.Model != otherProvider.Model || opts.Thinking != otherProvider.Thinking || opts.APIKey != transientKey {
				t.Fatal("temporary provider selection was ignored")
			}
			return "Context made with another provider", nil
		}))
	if err != nil || response.ContextSummary != "Context made with another provider" {
		t.Fatalf("temporary provider refresh failed: %v", err)
	}
	expected.Summary = response.ContextSummary
	if saved, err := store.load(); err != nil || saved != expected {
		t.Fatal("temporary provider refresh changed saved translation settings")
	}
}

func TestAITranslationRefreshValidatesDraftOptionsBeforeSending(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	for _, test := range []struct {
		name  string
		prefs *aiTranslationPreferences
		input AITranslationContextInput
	}{
		{"no saved settings or typed key", nil, AITranslationContextInput{Provider: "openai"}},
		{"no saved key", &aiTranslationPreferences{Provider: "openai", ContextMode: aiContextTextOnly}, AITranslationContextInput{Provider: "openai"}},
		{"key from different provider", &aiTranslationPreferences{Provider: "openai", APIKey: "mock-key", ContextMode: aiContextTextOnly}, AITranslationContextInput{Provider: "gemini"}},
		{"invalid model", nil, AITranslationContextInput{Provider: "openai", Model: "claude-sonnet-5-5", APIKey: "mock-key"}},
		{"invalid thinking", nil, AITranslationContextInput{Provider: "openai", APIKey: "mock-key", Thinking: "unsupported"}},
		{"invalid typed key", nil, AITranslationContextInput{Provider: "openai", APIKey: "mock key"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
			var before []byte
			if test.prefs != nil {
				if err := store.write(*test.prefs); err != nil {
					t.Fatal(err)
				}
				var err error
				before, err = os.ReadFile(store.path)
				if err != nil {
					t.Fatal(err)
				}
			}
			generator := fakeAITextGenerator(func(context.Context, aitranslation.Options, string, string) (string, error) {
				t.Fatal("refresh unexpectedly called the provider")
				return "", nil
			})
			if _, err := refreshAITranslationContext(t.Context(), "", store, test.input, generator); err == nil {
				t.Fatal("refresh accepted an incomplete profile context configuration")
			}
			after, err := os.ReadFile(store.path)
			if test.prefs == nil {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal("refresh unexpectedly wrote settings")
				}
			} else if err != nil || !bytes.Equal(before, after) {
				t.Fatal("blocked refresh changed existing settings")
			}
		})
	}
}

func TestAITranslationModelSelectionPreservesLegacySettings(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows user DPAPI")
	}
	store := aiTranslationStore{path: filepath.Join(t.TempDir(), "settings.dpapi")}
	legacy := aiTranslationPreferences{Provider: "gemini", APIKey: "test-api-key", ContextMode: aiContextTextOnly}
	if err := store.write(legacy); err != nil {
		t.Fatal(err)
	}
	current, err := store.load()
	if err != nil || current.Model != aitranslation.DefaultModel("gemini") || current.APIKey != legacy.APIKey {
		t.Fatalf("legacy model settings failed to load: %v", err)
	}
	model := "gemini-3.5-flash-lite"
	input := AITranslationSettingsInput{Provider: "gemini", Model: model, ContextMode: aiContextTextOnly}
	response, err := saveAITranslationSettings(store, input)
	if err != nil || !response.HasAPIKey || response.Model != model || len(response.Models) != 3 {
		t.Fatalf("saving selected model failed: %v", err)
	}
	input.Model = ""
	response, err = saveAITranslationSettings(store, input)
	if err != nil || response.Model != model {
		t.Fatalf("an omitted model replaced the saved model: %v", err)
	}
	input.Model = "claude-haiku-5-5"
	if _, err := saveAITranslationSettings(store, input); err == nil {
		t.Fatal("accepted a model from a different provider")
	}
	current, err = store.load()
	if err != nil || current.Model != model || current.APIKey != legacy.APIKey {
		t.Fatal("rejected model changed stored configuration")
	}
}
