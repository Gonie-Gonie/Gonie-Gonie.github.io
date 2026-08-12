package aitranslation

import (
	"errors"
	"slices"
	"strings"
)

// ModelChoice is a text-generation model supported by the editor.
type ModelChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// The first model in each provider's list is also the default for existing
// settings. All listed models support low, medium, and high reasoning.
var providerModels = map[string][]ModelChoice{
	"openai": {
		{ID: "gpt-5.4-mini", Label: "GPT-5.4 mini"},
		{ID: "gpt-6-luna", Label: "GPT-6 Luna"},
		{ID: "gpt-6.1-terra", Label: "GPT-6.1 Terra"},
		{ID: "gpt-6.2-sol", Label: "GPT-6.2 Sol"},
		{ID: "gpt-6.2-astra", Label: "GPT-6.2 Astra"},
		{ID: "gpt-6.3-astra", Label: "GPT-6.3 Astra"},
	},
	"gemini": {
		{ID: "gemini-3.8-flash", Label: "Gemini 3.8 Flash"},
		{ID: "gemini-3.5-flash-lite", Label: "Gemini 3.5 Flash-Lite"},
		{ID: "gemini-3.6-flash", Label: "Gemini 3.6 Flash"},
		{ID: "gemini-4-hydrogen", Label: "Gemini 4 Hydrogen"},
		{ID: "gemini-4-neon", Label: "Gemini 4 Neon"},
		{ID: "gemini-4-carbon", Label: "Gemini 4 Carbon"},
	},
	"claude": {
		{ID: "claude-haiku-5-5", Label: "Claude Haiku 5.5"},
		{ID: "claude-sonnet-5-5", Label: "Claude Sonnet 5.5"},
		{ID: "claude-opus-5-5", Label: "Claude Opus 5.5"},
		{ID: "claude-fable-5-2", Label: "Claude Fable 5.2"},
	},
}

// ModelChoices returns a copy of the choices for the selected provider.
func ModelChoices(provider string) []ModelChoice {
	return slices.Clone(providerModels[provider])
}

// DefaultModel returns the default model, or an empty value for an unknown provider.
func DefaultModel(provider string) string {
	choices := providerModels[provider]
	if len(choices) == 0 {
		return ""
	}
	return choices[0].ID
}

// ResolveModel fills an omitted model and validates explicit IDs against the
// selected provider's choices.
func ResolveModel(provider, model string) (string, error) {
	defaultModel := DefaultModel(provider)
	if defaultModel == "" {
		return "", errors.New("OpenAI, Gemini, Claude 중 번역 서비스 한 곳을 선택해 주세요")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return defaultModel, nil
	}
	for _, choice := range providerModels[provider] {
		if choice.ID == model {
			return model, nil
		}
	}
	return "", errors.New("선택한 번역 서비스에서 사용할 수 있는 모델을 선택해 주세요")
}
