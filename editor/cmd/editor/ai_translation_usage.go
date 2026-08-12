package main

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/aitranslation"
)

const (
	aiUsageSummary     = "summary"
	aiUsageTranslation = "translation"
	maxAIUsageSize     = 16 << 20
)

// The usage file is separate from the key and context file. It stores only
// daily counters, token counts and estimated USD costs, never source text,
// output, credentials, provider responses or other private profile data.
type aiUsageStore struct{ path string }

func (store aiTranslationStore) usageStore() aiUsageStore {
	return aiUsageStore{path: strings.TrimSuffix(store.path, ".dpapi") + ".usage.dpapi"}
}

type AITranslationUsageQuery struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type AITranslationUsageBucket struct {
	Count            int64   `json:"count"`
	Tokens           int64   `json:"tokens"`
	UnknownTokens    int64   `json:"unknown_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	UnknownCost      int64   `json:"unknown_cost"`
}

type AITranslationUsageTotals struct {
	Summary     AITranslationUsageBucket `json:"summary"`
	Translation AITranslationUsageBucket `json:"translation"`
}

type AITranslationUsageDay struct {
	Date        string                   `json:"date"`
	Provider    string                   `json:"provider"`
	Model       string                   `json:"model"`
	Thinking    string                   `json:"thinking"`
	Summary     AITranslationUsageBucket `json:"summary"`
	Translation AITranslationUsageBucket `json:"translation"`
}

type AITranslationUsageReport struct {
	Days    []AITranslationUsageDay  `json:"days"`
	Totals  AITranslationUsageTotals `json:"totals"`
	Warning string                   `json:"warning,omitempty"`
}

type aiUsageHistory struct {
	Version int                     `json:"version"`
	Days    []AITranslationUsageDay `json:"days"`
}

func validAIUsageDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() >= 1 && date.Format(time.DateOnly) == value
}

func validAIUsageBucket(bucket AITranslationUsageBucket) bool {
	return bucket.Count >= 0 && bucket.Tokens >= 0 && bucket.UnknownTokens >= 0 && bucket.UnknownTokens <= bucket.Count &&
		bucket.UnknownCost >= 0 && bucket.UnknownCost <= bucket.Count &&
		bucket.EstimatedCostUSD >= 0 && !math.IsNaN(bucket.EstimatedCostUSD) && !math.IsInf(bucket.EstimatedCostUSD, 0)
}

func (store aiUsageStore) load() (aiUsageHistory, error) {
	file, err := os.Open(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return aiUsageHistory{Version: 1, Days: []AITranslationUsageDay{}}, nil
	}
	readError := errors.New("로컬 AI 사용량 기록을 읽을 수 없습니다")
	if err != nil {
		return aiUsageHistory{}, readError
	}
	defer file.Close()
	ciphertext, err := io.ReadAll(io.LimitReader(file, maxAIUsageSize+1))
	if err != nil || len(ciphertext) == 0 || len(ciphertext) > maxAIUsageSize {
		return aiUsageHistory{}, readError
	}
	data, err := unprotectAITranslationData(ciphertext)
	if err != nil {
		return aiUsageHistory{}, readError
	}
	defer clear(data)
	var history aiUsageHistory
	if json.Unmarshal(data, &history) != nil || history.Version != 1 {
		return aiUsageHistory{}, readError
	}
	type rowKey struct{ date, provider, model, thinking string }
	seen := make(map[rowKey]bool, len(history.Days))
	for _, row := range history.Days {
		key := rowKey{row.Date, row.Provider, row.Model, row.Thinking}
		// Historical model IDs need not remain in the current model catalog.
		if seen[key] || !validAIUsageDate(row.Date) || row.Provider == "" || row.Model == "" ||
			!validAIUsageBucket(row.Summary) || !validAIUsageBucket(row.Translation) {
			return aiUsageHistory{}, readError
		}
		seen[key] = true
	}
	return history, nil
}

func (store aiUsageStore) write(history aiUsageHistory) error {
	writeError := errors.New("로컬 AI 사용량 기록을 저장할 수 없습니다")
	data, err := json.Marshal(history)
	if err != nil {
		return writeError
	}
	defer clear(data)
	ciphertext, err := protectAITranslationData(data)
	if err != nil || len(ciphertext) == 0 || len(ciphertext) > maxAIUsageSize {
		return writeError
	}
	if err := os.MkdirAll(filepath.Dir(store.path), 0o700); err != nil {
		return writeError
	}
	if err := writeFileAtomically(store.path, ciphertext); err != nil {
		return writeError
	}
	return nil
}

func (bucket *AITranslationUsageBucket) add(usage aitranslation.Usage) {
	bucket.Count++
	if usage.TokensKnown && usage.TotalTokens >= 0 {
		bucket.Tokens += usage.TotalTokens
	} else {
		bucket.UnknownTokens++
	}
	if usage.CostUSD != nil && *usage.CostUSD >= 0 && !math.IsNaN(*usage.CostUSD) && !math.IsInf(*usage.CostUSD, 0) {
		bucket.EstimatedCostUSD += *usage.CostUSD
	} else {
		bucket.UnknownCost++
	}
}

func (bucket *AITranslationUsageBucket) merge(other AITranslationUsageBucket) {
	bucket.Count += other.Count
	bucket.Tokens += other.Tokens
	bucket.UnknownTokens += other.UnknownTokens
	bucket.EstimatedCostUSD += other.EstimatedCostUSD
	bucket.UnknownCost += other.UnknownCost
}

func (store aiUsageStore) record(date, category string, usage aitranslation.Usage) error {
	if !validAIUsageDate(date) || usage.Provider == "" || usage.Model == "" || (category != aiUsageSummary && category != aiUsageTranslation) {
		return errors.New("AI 사용량 기록 형식이 올바르지 않습니다")
	}
	history, err := store.load()
	if err != nil {
		return err
	}
	index := -1
	for i, row := range history.Days {
		if row.Date == date && row.Provider == usage.Provider && row.Model == usage.Model && row.Thinking == usage.Thinking {
			index = i
			break
		}
	}
	if index < 0 {
		history.Days = append(history.Days, AITranslationUsageDay{
			Date: date, Provider: usage.Provider, Model: usage.Model, Thinking: usage.Thinking,
		})
		index = len(history.Days) - 1
	}
	row := &history.Days[index]
	if category == aiUsageSummary {
		row.Summary.add(usage)
	} else {
		row.Translation.add(usage)
	}
	if !validAIUsageBucket(row.Summary) || !validAIUsageBucket(row.Translation) {
		return errors.New("AI 사용량 합계가 올바르지 않습니다")
	}
	return store.write(history)
}

func (store aiUsageStore) report(query AITranslationUsageQuery) (AITranslationUsageReport, error) {
	if query.StartDate == "" && query.EndDate == "" {
		now := time.Now()
		query.StartDate, query.EndDate = now.AddDate(0, 0, -29).Format(time.DateOnly), now.Format(time.DateOnly)
	}
	if !validAIUsageDate(query.StartDate) || !validAIUsageDate(query.EndDate) || query.StartDate > query.EndDate {
		return AITranslationUsageReport{}, errors.New("사용량 조회 기간을 올바르게 선택해 주세요")
	}
	history, err := store.load()
	if err != nil {
		return AITranslationUsageReport{}, err
	}
	report := AITranslationUsageReport{Days: []AITranslationUsageDay{}}
	for _, row := range history.Days {
		if row.Date < query.StartDate || row.Date > query.EndDate {
			continue
		}
		report.Days = append(report.Days, row)
		report.Totals.Summary.merge(row.Summary)
		report.Totals.Translation.merge(row.Translation)
	}
	sort.Slice(report.Days, func(i, j int) bool {
		a, b := report.Days[i], report.Days[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		// Display provider default, then low, medium, high.
		order := map[string]int{"": 0, "low": 1, "medium": 2, "high": 3}
		if order[a.Thinking] != order[b.Thinking] {
			return order[a.Thinking] < order[b.Thinking]
		}
		return a.Thinking < b.Thinking
	})
	return report, nil
}

// The callback runs once for each successful provider response, even if a
// later step rejects the generated text. Separate locking permits background
// translations and a profile-summary refresh to safely update the same file.
func (a *App) aiUsageClient(store aiTranslationStore, category string) aitranslation.Client {
	return aitranslation.Client{OnUsage: func(usage aitranslation.Usage) {
		a.aiUsageMu.Lock()
		defer a.aiUsageMu.Unlock()
		if err := store.usageStore().record(time.Now().Format(time.DateOnly), category, usage); err != nil {
			// Never cause a paid translation to be retried solely because logging
			// failed. Report the incomplete history on the usage dialog instead.
			a.aiUsageWarning = "저장하지 못한 사용량 기록이 있습니다. 일부 사용량이 집계에서 누락되었을 수 있습니다."
		}
	}}
}

func (a *App) LoadAITranslationUsage(query AITranslationUsageQuery) (AITranslationUsageReport, error) {
	_, store, _, err := a.aiTranslationWorkspace()
	if err != nil {
		return AITranslationUsageReport{}, err
	}
	a.aiUsageMu.Lock()
	defer a.aiUsageMu.Unlock()
	report, err := store.usageStore().report(query)
	if err == nil {
		report.Warning = a.aiUsageWarning
	}
	return report, err
}
