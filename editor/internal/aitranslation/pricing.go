package aitranslation

import "time"

// Standard paid USD price per million text tokens, without free credits,
// negotiated account pricing, taxes, nonstandard service tiers, or other
// provider-specific invoice adjustments. This editor sends text-only requests
// without external tools or explicit cache storage.
//
// New model rates checked 2026-12-13:
// OpenAI: https://developers.openai.com/api/docs/pricing
// Google: https://ai.google.dev/gemini-api/docs/pricing
// Anthropic: https://platform.claude.com/docs/en/about-claude/pricing
type tokenRates struct {
	input, output, cacheRead, writeShort, writeLong float64
}

func standardTokenRates(provider, model string, totalInput int64, now time.Time) (tokenRates, bool) {
	var rates tokenRates
	switch provider {
	case "openai":
		switch model {
		case "gpt-5.4-mini":
			return tokenRates{input: 0.75, output: 4.5, cacheRead: 0.075}, true
		case "gpt-6-luna":
			rates = tokenRates{input: 0.10, output: 0.50, cacheRead: 0.01, writeShort: 0.125, writeLong: 0.25}
		case "gpt-6.1-terra":
			rates = tokenRates{input: 1, output: 5, cacheRead: 0.05, writeShort: 1.25, writeLong: 2.5}
		case "gpt-6.2-sol":
			rates = tokenRates{input: 2, output: 10, cacheRead: 0.10, writeShort: 2.5, writeLong: 5}
		case "gpt-6.2-astra", "gpt-6.3-astra":
			rates = tokenRates{input: 8, output: 40, cacheRead: 0.40, writeShort: 10, writeLong: 20}
		default:
			return tokenRates{}, false
		}
		// GPT-6 models bill the entire request at the long-context rates
		// beyond 272K input tokens. See each model's official price card.
		if totalInput > 272000 {
			rates.input *= 2
			rates.cacheRead *= 2
			rates.writeShort *= 2
			rates.writeLong *= 2
			rates.output *= 1.5
		}
	case "gemini":
		switch model {
		case "gemini-3.8-flash", "gemini-3.6-flash":
			// The published promotion ends December 31, 2026; use the
			// published January 2027 prices for subsequent usage. UTC
			// is used for the date boundary (the rate card gives dates).
			rates = tokenRates{input: 0.75, output: 3.75, cacheRead: 0.075}
			if !now.Before(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)) {
				rates = tokenRates{input: 1.50, output: 7.50, cacheRead: 0.15}
			}
		case "gemini-3.5-flash-lite":
			rates = tokenRates{input: 0.30, output: 2.50, cacheRead: 0.03}
		case "gemini-4-hydrogen":
			rates = tokenRates{input: 1.50, output: 7.50, cacheRead: 0.075}
		case "gemini-4-neon":
			rates = tokenRates{input: 3, output: 15, cacheRead: 0.15}
		case "gemini-4-carbon":
			rates = tokenRates{input: 4, output: 20, cacheRead: 0.20}
		default:
			return tokenRates{}, false
		}
	case "claude":
		switch model {
		case "claude-haiku-5-5":
			rates = tokenRates{input: 0.10, output: 0.50, cacheRead: 0.01, writeShort: 0.125, writeLong: 0.20}
			if totalInput > 100000 {
				rates = tokenRates{input: 0.50, output: 2.50, cacheRead: 0.05, writeShort: 0.625, writeLong: 1}
			}
		case "claude-sonnet-5-5":
			rates = tokenRates{input: 2, output: 10, cacheRead: 0.10, writeShort: 2.5, writeLong: 4}
		case "claude-opus-5-5":
			rates = tokenRates{input: 4, output: 20, cacheRead: 0.20, writeShort: 5, writeLong: 8}
		case "claude-fable-5-2":
			rates = tokenRates{input: 8, output: 40, cacheRead: 0.20, writeShort: 10, writeLong: 16}
		default:
			return tokenRates{}, false
		}
	default:
		return tokenRates{}, false
	}
	return rates, true
}

func standardCostUSD(provider, model string, usage usageBreakdown, now time.Time) *float64 {
	input, ok := tokenSum(usage.input, usage.cacheRead, usage.writeShort, usage.writeLong)
	if !ok || usage.output < 0 {
		return nil
	}
	rates, ok := standardTokenRates(provider, model, input, now)
	if !ok || (usage.writeShort > 0 && rates.writeShort == 0) || (usage.writeLong > 0 && rates.writeLong == 0) {
		// A newly configured model or a usage category without a published
		// rate is unknown, rather than a fictitious free request.
		return nil
	}
	cost := (float64(usage.input)*rates.input + float64(usage.output)*rates.output +
		float64(usage.cacheRead)*rates.cacheRead + float64(usage.writeShort)*rates.writeShort +
		float64(usage.writeLong)*rates.writeLong) / 1e6
	return &cost
}
