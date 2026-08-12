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
		`process message error: C{"name":"main.App.TranslateToEnglish","args":[{"text":"private field"}]}`,
		`malformed arguments: {"api_key":"mock-key"}`,
	} {
		if result := redactAIBridgeLog(message); result == message || strings.Contains(result, "mock-key") || strings.Contains(result, "private field") {
			t.Fatal("sensitive bridge message was logged")
		}
	}
	if result := redactAIBridgeLog("other editor message"); result != "other editor message" {
		t.Fatal("unrelated editor message was changed")
	}
}

func TestAITranslationSendsOnlySelectedContext(t *testing.T) {
	prefs := aiTranslationPreferences{
		Provider: "gemini", Model: "gemini-3.5-flash-lite", APIKey: "mock-api-key", Thinking: "medium",
		ContextMode: aiContextTextOnly, Summary: "Stored profile context",
	}
	const source = "한국어 원문\n새 줄"
	for _, mode := range []string{aiContextTextOnly, aiContextProfile} {
		t.Run(mode, func(t *testing.T) {
			prefs.ContextMode = mode
			generator := fakeAITextGenerator(func(_ context.Context, opts aitranslation.Options, _, input string) (string, error) {
				if opts != prefs.options() {
					t.Fatalf("wrong configured options")
				}
				if mode == aiContextTextOnly {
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
	input := AITranslationSettingsInput{
		Provider: "claude", Model: "claude-sonnet-5-5", APIKey: key,
		Thinking: "high", ContextMode: aiContextProfile, AutoTranslateOnBlur: true,
	}
	response, err := saveAITranslationSettings(t.Context(), root, store, input, generator)
	if err != nil || !response.HasAPIKey || response.Model != input.Model ||
		response.ContextMode != aiContextProfile || !response.AutoTranslateOnBlur || calls != 1 {
		t.Fatalf("save = %#v, %v, calls=%d", response, err, calls)
	}
	if response.StorageDirectory != filepath.Dir(store.path) {
		t.Fatalf("save returned the wrong storage directory: %q", response.StorageDirectory)
	}
	publicJSON, err := json.Marshal(response)
	if err != nil || bytes.Contains(publicJSON, []byte(key)) || bytes.Contains(publicJSON, []byte(summary)) {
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
	original := prefs
	fail := errors.New("synthetic provider failure")
	failedGenerator := fakeAITextGenerator(func(context.Context, aitranslation.Options, string, string) (string, error) {
		return "", fail
	})
	input.APIKey = ""
	input.Thinking = "low"
	input.AutoTranslateOnBlur = false
	if _, err := saveAITranslationSettings(t.Context(), root, store, input, failedGenerator); !errors.Is(err, fail) {
		t.Fatalf("profile API failure = %v", err)
	}
	if prefs, err := store.load(); err != nil || prefs != original {
		t.Fatal("failed save changed the last working settings")
	}
	response, err = saveAITranslationSettings(t.Context(), root, store,
		AITranslationSettingsInput{Provider: "gemini", ContextMode: aiContextTextOnly}, generator)
	if err != nil || response.HasAPIKey || response.Provider != "gemini" ||
		response.Model != aitranslation.DefaultModel("gemini") || response.AutoTranslateOnBlur || calls != 1 {
		t.Fatalf("provider switch = %#v, %v, calls=%d", response, err, calls)
	}
	// Even unreadable settings can be removed, with no profile or provider action.
	if err := os.WriteFile(store.path, []byte("corrupt mock settings"), 0o600); err != nil {
		t.Fatal(err)
	}
	response, err = saveAITranslationSettings(t.Context(), root, store, AITranslationSettingsInput{ClearAPIKey: true}, generator)
	if err != nil || response.HasAPIKey || response.ContextMode != aiContextTextOnly || response.AutoTranslateOnBlur || response.StorageDirectory != filepath.Dir(store.path) || calls != 1 {
		t.Fatalf("key deletion = %#v, %v, calls=%d", response, err, calls)
	}
	if _, err := os.Stat(store.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("credential file still exists after deletion: %v", err)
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
	response, err := saveAITranslationSettings(t.Context(), "", store, input, nil)
	if err != nil || !response.HasAPIKey || response.Model != model || len(response.Models) != 3 {
		t.Fatalf("saving selected model failed: %v", err)
	}
	input.Model = ""
	response, err = saveAITranslationSettings(t.Context(), "", store, input, nil)
	if err != nil || response.Model != model {
		t.Fatalf("an omitted model replaced the saved model: %v", err)
	}
	input.Model = "claude-haiku-5-5"
	if _, err := saveAITranslationSettings(t.Context(), "", store, input, nil); err == nil {
		t.Fatal("accepted a model from a different provider")
	}
	current, err = store.load()
	if err != nil || current.Model != model || current.APIKey != legacy.APIKey {
		t.Fatal("rejected model changed stored configuration")
	}
}
