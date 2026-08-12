package aitranslation

import (
	"encoding/json"
	"errors"
	"strings"
)

const maxOutputTokens = 16384

var (
	errInvalidResponse = errors.New("결과 형식을 읽을 수 없습니다")
	errIncomplete      = errors.New("모델의 응답이 완료되지 않았습니다")
)

type providerRequest struct {
	name     string
	endpoint string
	headers  map[string]string
	body     map[string]any
	parse    func([]byte) (string, error)
}

func newProviderRequest(opts Options, instruction, input string) providerRequest {
	key := opts.APIKey
	switch opts.Provider {
	case "openai":
		body := map[string]any{
			"model":             opts.Model,
			"instructions":      instruction,
			"input":             input,
			"max_output_tokens": maxOutputTokens,
			"store":             false,
		}
		if opts.Thinking != "" {
			body["reasoning"] = map[string]string{"effort": opts.Thinking}
		}
		return providerRequest{
			name:     "OpenAI",
			endpoint: "https://api.openai.com/v1/responses",
			headers:  map[string]string{"Authorization": "Bearer " + key},
			body:     body,
			parse:    parseOpenAIResponse,
		}
	case "gemini":
		config := map[string]any{"maxOutputTokens": maxOutputTokens}
		if opts.Thinking != "" {
			config["thinkingConfig"] = map[string]string{"thinkingLevel": strings.ToUpper(opts.Thinking)}
		}
		return providerRequest{
			name:     "Gemini",
			endpoint: "https://generativelanguage.googleapis.com/v1beta/models/" + opts.Model + ":generateContent",
			headers:  map[string]string{"X-Goog-Api-Key": key},
			body: map[string]any{
				"systemInstruction": geminiContent{Parts: []geminiPart{{Text: instruction}}},
				"contents":          []geminiContent{{Role: "user", Parts: []geminiPart{{Text: input}}}},
				"generationConfig":  config,
			},
			parse: parseGeminiResponse,
		}
	default: // resolveOptions has already checked that the provider is supported.
		body := map[string]any{
			"model":      opts.Model,
			"max_tokens": maxOutputTokens,
			"system":     instruction,
			"messages":   []map[string]string{{"role": "user", "content": input}},
		}
		if opts.Thinking != "" {
			body["thinking"] = map[string]string{"type": "adaptive", "display": "omitted"}
			body["output_config"] = map[string]string{"effort": opts.Thinking}
		}
		return providerRequest{
			name:     "Claude",
			endpoint: "https://api.anthropic.com/v1/messages",
			headers:  map[string]string{"X-Api-Key": key, "Anthropic-Version": "2023-06-01"},
			body:     body,
			parse:    parseClaudeResponse,
		}
	}
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func parseOpenAIResponse(body []byte) (string, error) {
	var response struct {
		Status string `json:"status"`
		Output []struct {
			Type    string      `json:"type"`
			Content []textBlock `json:"content"`
		} `json:"output"`
	}
	if json.Unmarshal(body, &response) != nil {
		return "", errInvalidResponse
	}
	if response.Status != "completed" {
		return "", errIncomplete
	}
	var answer strings.Builder
	for _, item := range response.Output {
		if item.Type != "message" {
			continue
		}
		for _, block := range item.Content {
			switch block.Type {
			case "output_text":
				answer.WriteString(block.Text)
			case "refusal":
				return "", errors.New("모델이 이 요청에 대한 답변을 제공하지 않았습니다")
			}
		}
	}
	return answer.String(), nil
}

type geminiPart struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

func parseGeminiResponse(body []byte) (string, error) {
	var response struct {
		Candidates []struct {
			FinishReason string        `json:"finishReason"`
			Content      geminiContent `json:"content"`
		} `json:"candidates"`
	}
	if json.Unmarshal(body, &response) != nil {
		return "", errInvalidResponse
	}
	if len(response.Candidates) == 0 || response.Candidates[0].FinishReason != "STOP" {
		return "", errIncomplete
	}
	var answer strings.Builder
	for _, part := range response.Candidates[0].Content.Parts {
		if !part.Thought {
			answer.WriteString(part.Text)
		}
	}
	return answer.String(), nil
}

func parseClaudeResponse(body []byte) (string, error) {
	var response struct {
		StopReason string      `json:"stop_reason"`
		Content    []textBlock `json:"content"`
	}
	if json.Unmarshal(body, &response) != nil {
		return "", errInvalidResponse
	}
	if response.StopReason != "end_turn" {
		return "", errIncomplete
	}
	var answer strings.Builder
	for _, block := range response.Content {
		if block.Type == "text" {
			answer.WriteString(block.Text)
		}
	}
	return answer.String(), nil
}
