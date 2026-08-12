package aitranslation

import (
	"encoding/json"
	"math"
	"time"
)

// Usage is the accounting metadata for one successful HTTP response. It does
// not include the key, prompt, generated text or any provider response ID.
// TokensKnown distinguishes a reported zero from unreported usage, and a nil
// CostUSD indicates that the response could not be priced. Cost is an estimate
// at standard paid token rates (not the provider's actual account invoice).
type Usage struct {
	Provider    string
	Model       string
	Thinking    string
	TotalTokens int64
	TokensKnown bool
	CostUSD     *float64
}

// Keep disjoint categories for costing; reasoning is already included in
// output for OpenAI/Claude, and is added to output for Gemini.
type usageBreakdown struct {
	input, output                    int64
	cacheRead, writeShort, writeLong int64
}

func tokenSum(counts ...int64) (int64, bool) {
	var total int64
	for _, count := range counts {
		if count < 0 || count > math.MaxInt64-total {
			return 0, false
		}
		total += count
	}
	return total, true
}

func usageForResponse(opts Options, body []byte, now time.Time) Usage {
	result := Usage{Provider: opts.Provider, Model: opts.Model, Thinking: opts.Thinking}
	var breakdown usageBreakdown
	var total *int64
	var ok bool
	switch opts.Provider {
	case "openai":
		breakdown, total, ok = openAIUsage(body)
	case "gemini":
		breakdown, total, ok = geminiUsage(body)
	case "claude":
		breakdown, total, ok = claudeUsage(body)
	}
	// A reported total is useful even without a complete pricing breakdown.
	if total != nil && *total >= 0 {
		result.TotalTokens, result.TokensKnown = *total, true
	}
	if !ok {
		return result
	}
	count, ok := tokenSum(breakdown.input, breakdown.output, breakdown.cacheRead, breakdown.writeShort, breakdown.writeLong)
	if !ok || (total != nil && (!result.TokensKnown || count != *total)) {
		return result
	}
	result.TotalTokens, result.TokensKnown = count, true
	result.CostUSD = standardCostUSD(opts.Provider, opts.Model, breakdown, now)
	return result
}

// OpenAI's total input already includes cache reads and writes, and total
// output includes reasoning tokens. Both cache write TTL counts are disjoint.
// https://developers.openai.com/api/reference/resources/responses/methods/retrieve
// https://developers.openai.com/api/docs/guides/prompt-caching
func openAIUsage(body []byte) (usageBreakdown, *int64, bool) {
	var response struct {
		Usage *struct {
			Input        *int64 `json:"input_tokens"`
			Output       *int64 `json:"output_tokens"`
			Total        *int64 `json:"total_tokens"`
			InputDetails struct {
				Cached       int64  `json:"cached_tokens"`
				CacheWrite   *int64 `json:"cache_write_tokens"`
				WriteDetails *struct {
					Short int64 `json:"ttl_30m_tokens"`
					Long  int64 `json:"ttl_12h_tokens"`
				} `json:"cache_write_tokens_details"`
			} `json:"input_tokens_details"`
			OutputDetails struct {
				Reasoning int64 `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &response) != nil || response.Usage == nil {
		return usageBreakdown{}, nil, false
	}
	u := response.Usage
	if u.Input == nil || u.Output == nil || *u.Input < 0 || *u.Output < 0 || u.OutputDetails.Reasoning < 0 || u.OutputDetails.Reasoning > *u.Output {
		return usageBreakdown{}, u.Total, false
	}
	d := u.InputDetails
	var short, long int64
	if d.WriteDetails != nil {
		short, long = d.WriteDetails.Short, d.WriteDetails.Long
		writes, ok := tokenSum(short, long)
		if !ok || (d.CacheWrite != nil && writes != *d.CacheWrite) {
			return usageBreakdown{}, u.Total, false
		}
	} else if d.CacheWrite != nil {
		// Default paid write lifetime is 30 minutes. Explicit longer writes
		// are not requested by this client.
		short = *d.CacheWrite
	}
	cached, ok := tokenSum(d.Cached, short, long)
	if !ok || cached > *u.Input {
		return usageBreakdown{}, u.Total, false
	}
	return usageBreakdown{input: *u.Input - cached, output: *u.Output, cacheRead: d.Cached, writeShort: short, writeLong: long}, u.Total, true
}

// Gemini returns cached tokens as part of the prompt count, whereas thought
// and tool-use prompt counts are separate from prompt/candidate counts.
// https://ai.google.dev/api/generate-content#UsageMetadata
func geminiUsage(body []byte) (usageBreakdown, *int64, bool) {
	var response struct {
		Usage *struct {
			Prompt     *int64 `json:"promptTokenCount"`
			Cached     int64  `json:"cachedContentTokenCount"`
			Candidates *int64 `json:"candidatesTokenCount"`
			Thoughts   int64  `json:"thoughtsTokenCount"`
			Tools      int64  `json:"toolUsePromptTokenCount"`
			Total      *int64 `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(body, &response) != nil || response.Usage == nil {
		return usageBreakdown{}, nil, false
	}
	u := response.Usage
	if u.Prompt == nil || *u.Prompt < 0 || u.Cached < 0 || u.Cached > *u.Prompt {
		return usageBreakdown{}, u.Total, false
	}
	var candidates int64
	if u.Candidates != nil {
		candidates = *u.Candidates
	} else if u.Total == nil {
		// Scalar zero values may be omitted from the API JSON. Only infer
		// zero candidates if the remaining breakdown reconciles with a total.
		return usageBreakdown{}, nil, false
	}
	input, inputOK := tokenSum(*u.Prompt-u.Cached, u.Tools)
	output, outputOK := tokenSum(candidates, u.Thoughts)
	if !inputOK || !outputOK {
		return usageBreakdown{}, u.Total, false
	}
	return usageBreakdown{input: input, output: output, cacheRead: u.Cached}, u.Total, true
}

// Claude counts uncached inputs, cache reads and cache writes separately.
// Output includes billable thinking even if display is omitted.
// https://platform.claude.com/docs/en/build-with-claude/prompt-caching#tracking-cache-performance
func claudeUsage(body []byte) (usageBreakdown, *int64, bool) {
	var response struct {
		Usage *struct {
			Input        *int64 `json:"input_tokens"`
			Output       *int64 `json:"output_tokens"`
			CacheRead    int64  `json:"cache_read_input_tokens"`
			CacheWrite   *int64 `json:"cache_creation_input_tokens"`
			WriteDetails *struct {
				Short int64 `json:"ephemeral_5m_input_tokens"`
				Long  int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &response) != nil || response.Usage == nil {
		return usageBreakdown{}, nil, false
	}
	u := response.Usage
	if u.Input == nil || u.Output == nil || *u.Input < 0 || *u.Output < 0 || u.CacheRead < 0 {
		return usageBreakdown{}, nil, false
	}
	var short, long int64
	if u.WriteDetails != nil {
		short, long = u.WriteDetails.Short, u.WriteDetails.Long
		writes, ok := tokenSum(short, long)
		if !ok || (u.CacheWrite != nil && writes != *u.CacheWrite) {
			return usageBreakdown{}, nil, false
		}
	} else if u.CacheWrite != nil {
		// 5-minute TTL is the Claude API default.
		short = *u.CacheWrite
	}
	return usageBreakdown{input: *u.Input, output: *u.Output, cacheRead: u.CacheRead, writeShort: short, writeLong: long}, nil, true
}
