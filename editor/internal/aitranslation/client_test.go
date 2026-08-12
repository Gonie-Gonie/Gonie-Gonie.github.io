package aitranslation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (trans roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return trans(req)
}

func TestGenerateProviderRequestsAndFinalText(t *testing.T) {
	const key = "local-secret-placeholder"
	const instruction = "Translate into English."
	const input = "안녕하세요"
	tests := []struct {
		name, endpoint, header, headerValue, response string
		thinking, defaultOnly                         []string
	}{
		{
			name:        "openai",
			endpoint:    "https://api.openai.com/v1/responses",
			header:      "Authorization",
			headerValue: "Bearer " + key,
			response:    `{"status":"completed","output":[{"type":"reasoning","content":[{"type":"output_text","text":"private thought"}]},{"type":"message","content":[{"type":"output_text","text":"Hello"},{"type":"output_text","text":"!"}]}]}`,
			thinking:    []string{`"reasoning":{"effort":"high"}`},
			defaultOnly: []string{`"model":"gpt-5.4-mini"`, `"store":false`, `"instructions":"Translate into English."`, `"input":"안녕하세요"`},
		},
		{
			name:        "gemini",
			endpoint:    "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.8-flash:generateContent",
			header:      "X-Goog-Api-Key",
			headerValue: key,
			response:    `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"private thought","thought":true},{"text":"Hello"},{"text":"!"}]}}]}`,
			thinking:    []string{`"thinkingConfig":{"thinkingLevel":"HIGH"}`},
			defaultOnly: []string{`"systemInstruction":{"parts":[{"text":"Translate into English."}]}`, `"contents":[{"role":"user","parts":[{"text":"안녕하세요"}]}]`},
		},
		{
			name:        "claude",
			endpoint:    "https://api.anthropic.com/v1/messages",
			header:      "X-Api-Key",
			headerValue: key,
			response:    `{"stop_reason":"end_turn","content":[{"type":"thinking","text":"private thought"},{"type":"text","text":"Hello"},{"type":"text","text":"!"}]}`,
			thinking:    []string{`"thinking":{"display":"omitted","type":"adaptive"}`, `"output_config":{"effort":"high"}`},
			defaultOnly: []string{`"model":"claude-haiku-5-5"`, `"system":"Translate into English."`, `"messages":[{"content":"안녕하세요","role":"user"}]`},
		},
	}
	for _, test := range tests {
		for _, level := range []string{"", "high"} {
			t.Run(test.name+"/"+level+"-level", func(t *testing.T) {
				client := Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.Method != http.MethodPost || req.URL.String() != test.endpoint || req.Header.Get(test.header) != test.headerValue {
						t.Fatal("wrong HTTP method, endpoint or credential header")
					}
					if test.name == "claude" && req.Header.Get("Anthropic-Version") != "2023-06-01" {
						t.Fatal("missing Claude API version")
					}
					raw, err := io.ReadAll(req.Body)
					if err != nil {
						t.Fatal(err)
					}
					body := string(raw)
					if strings.Contains(body, key) {
						t.Fatal("the credential was included in the request body")
					}
					for _, field := range test.defaultOnly {
						if !strings.Contains(body, field) {
							t.Errorf("request is missing %s", field)
						}
					}
					for _, field := range test.thinking {
						if strings.Contains(body, field) != (level != "") {
							t.Errorf("unexpected presence or absence of %s", field)
						}
					}
					if level == "" && (strings.Contains(body, `"reasoning"`) || strings.Contains(body, `"thinkingConfig"`) ||
						strings.Contains(body, `"thinking"`) || strings.Contains(body, `"output_config"`)) {
						t.Error("default reasoning should omit provider options")
					}
					return response(http.StatusOK, test.response), nil
				})}
				got, err := client.Generate(context.Background(), Options{Provider: test.name, APIKey: key, Thinking: level}, instruction, input)
				if err != nil || got != "Hello!" {
					t.Fatalf("Generate() = %q, %v", got, err)
				}
			})
		}
	}
}

func TestGenerateUsesSelectedModel(t *testing.T) {
	const geminiBase = "https://generativelanguage.googleapis.com/v1beta/models/"
	const openAIResponse = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"English"}]}]}`
	const geminiResponse = `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"English"}]}}]}`
	const claudeResponse = `{"stop_reason":"end_turn","content":[{"type":"text","text":"English"}]}`
	tests := []struct {
		provider, model, endpoint, response string
	}{
		{"openai", "gpt-6-luna", "https://api.openai.com/v1/responses", openAIResponse},
		{"openai", "gpt-6.3-astra", "https://api.openai.com/v1/responses", openAIResponse},
		{"gemini", "gemini-4-neon", geminiBase + "gemini-4-neon:generateContent", geminiResponse},
		{"gemini", "gemini-4-hydrogen", geminiBase + "gemini-4-hydrogen:generateContent", geminiResponse},
		{"gemini", "gemini-4-carbon", geminiBase + "gemini-4-carbon:generateContent", geminiResponse},
		{"claude", "claude-sonnet-5-5", "https://api.anthropic.com/v1/messages", claudeResponse},
		{"claude", "claude-fable-5-2", "https://api.anthropic.com/v1/messages", claudeResponse},
	}
	for _, test := range tests {
		t.Run(test.model, func(t *testing.T) {
			client := Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if got := req.URL.String(); got != test.endpoint {
					t.Errorf("request URL = %q, want %q", got, test.endpoint)
				}
				if test.provider != "gemini" {
					var payload struct {
						Model string `json:"model"`
					}
					if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
						t.Fatal(err)
					}
					if payload.Model != test.model {
						t.Errorf("model request = %q, want %q", payload.Model, test.model)
					}
				}
				return response(http.StatusOK, test.response), nil
			})}
			result, err := client.Generate(context.Background(), Options{Provider: test.provider, APIKey: "sample-secret", Model: test.model, Thinking: "low"}, "translate", "한국어")
			if err != nil || result != "English" {
				t.Fatalf("Generate() = %q, %v", result, err)
			}
		})
	}
}

func TestGenerateRejectsOtherProviderOrUnlistedModels(t *testing.T) {
	client := Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatal("invalid model escaped validation")
		return nil, nil
	})}
	for _, model := range []string{"gpt-6-luna", "gemini-unknown", "../models?backend=https://example.net"} {
		opts := Options{Provider: "gemini", APIKey: "sample-secret", Model: model}
		if err := ValidateOptions(opts); err == nil {
			t.Errorf("ValidateOptions() accepted model %q", model)
		}
		if _, err := client.Generate(context.Background(), opts, "translate", "한국어"); err == nil {
			t.Errorf("Generate() accepted model %q", model)
		}
	}
}

func TestGenerateRejectsPartialAndOversizedAnswers(t *testing.T) {
	tests := []struct{ provider, body string }{
		{"openai", `{"status":"incomplete","output":[{"type":"message","content":[{"type":"output_text","text":"part"}]}]}`},
		{"gemini", `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"part"}]}}]}`},
		{"claude", `{"stop_reason":"max_tokens","content":[{"type":"text","text":"part"}]}`},
		{"openai", strings.Repeat("x", maxResponseSize+1)},
	}
	for _, test := range tests {
		client := Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, test.body), nil
		})}
		got, err := client.Generate(context.Background(), Options{Provider: test.provider, APIKey: "key"}, "request", "text")
		if err == nil || got != "" {
			t.Errorf("%s returned a partial answer %q with err %v", test.provider, got, err)
		}
	}
}

func TestGenerateKeepsProviderAndTransportErrorsPrivate(t *testing.T) {
	const sensitive = "sensitive payload"
	opts := Options{Provider: "gemini", APIKey: "example-key"}
	failed := Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusUnauthorized, sensitive), nil
	})}
	if _, err := failed.Generate(context.Background(), opts, "request", "text"); err == nil ||
		!strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), sensitive) {
		t.Fatalf("unexpected error %v", err)
	}
	failed.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New(sensitive) })
	if _, err := failed.Generate(context.Background(), opts, "request", "text"); err == nil || strings.Contains(err.Error(), sensitive) {
		t.Fatalf("unexpected transport error %v", err)
	}
}

func TestGeneratePreventsAPIKeyInPromptAndResult(t *testing.T) {
	const key = "local-secret-placeholder"
	opts := Options{Provider: "openai", APIKey: key}
	calls := 0
	client := Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return response(http.StatusOK, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"My key is `+key+`."}]}]}`), nil
	})}
	for _, prompt := range [][2]string{{"instruction includes " + key, "input"}, {"instruction", "input includes " + key}} {
		_, err := client.Generate(context.Background(), opts, prompt[0], prompt[1])
		if calls != 0 || err == nil || strings.Contains(err.Error(), key) {
			t.Fatalf("key in prompt caused %d requests with error %v", calls, err)
		}
	}
	answer, err := client.Generate(context.Background(), opts, "instruction", "input")
	if calls != 1 || answer != "" || err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("provider returned sensitive output after %d requests, error %v", calls, err)
	}
}

func TestGenerateDoesNotFollowRedirects(t *testing.T) {
	calls := 0
	client := Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		res := response(http.StatusTemporaryRedirect, "")
		res.Header.Set("Location", "https://example.com/")
		return res, nil
	})}
	_, err := client.Generate(context.Background(), Options{Provider: "claude", APIKey: "key"}, "request", "text")
	if calls != 1 || err == nil || !strings.Contains(err.Error(), "307") {
		t.Fatalf("Generate reached %d endpoints with error %v", calls, err)
	}
}

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}
