// Package teaching validates teaching activities stored in profile.json.
package teaching

import (
	"fmt"
	"regexp"
	"strings"
)

var yearPattern = regexp.MustCompile(`^[0-9]{4}$`)

// Validate accepts structured teaching rows and legacy free-text duration and details.
// It never changes the source values.
func Validate(item map[string]any) error {
	titleEN, hasEnglish := item["title_en"].(string)
	titleKO, hasKorean := item["title_ko"].(string)
	if !hasEnglish || !hasKorean {
		return fmt.Errorf("title_en and title_ko must be strings")
	}
	if strings.TrimSpace(titleEN) == "" && strings.TrimSpace(titleKO) == "" {
		return fmt.Errorf("title_en or title_ko must contain a course title")
	}

	legacy := false
	for _, field := range []string{"period", "detail_en", "detail_ko"} {
		if value, exists := item[field]; exists {
			if _, ok := value.(string); !ok {
				return fmt.Errorf("%s must be a string", field)
			}
			legacy = true
		}
	}
	rawCategory, hasCategory := item["category"]
	category, isString := rawCategory.(string)
	if hasCategory && !isString {
		return fmt.Errorf("category must be a string")
	}
	switch category {
	case "full_time", "lecturer", "guest":
	case "":
		if !legacy {
			return fmt.Errorf("category must be full_time, lecturer, or guest")
		}
	default:
		return fmt.Errorf("category must be full_time, lecturer, or guest")
	}

	for _, field := range []string{"audience_en", "audience_ko", "start_year", "end_year"} {
		if value, exists := item[field]; exists {
			if _, ok := value.(string); !ok {
				return fmt.Errorf("%s must be a string", field)
			}
		}
	}
	for _, field := range []string{"start_year", "end_year"} {
		value, _ := item[field].(string)
		if value != "" && (!yearPattern.MatchString(value) || value == "0000") {
			return fmt.Errorf("%s must be a four-digit year", field)
		}
	}
	start, _ := item["start_year"].(string)
	end, _ := item["end_year"].(string)
	if end != "" && (start == "" || end < start) {
		return fmt.Errorf("end_year requires a start_year no later than end_year")
	}

	for _, field := range []string{"notes_en", "notes_ko"} {
		value, exists := item[field]
		if !exists {
			continue
		}
		notes, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be a list of strings", field)
		}
		for _, value := range notes {
			note, ok := value.(string)
			if !ok || strings.TrimSpace(note) == "" {
				return fmt.Errorf("%s must contain only nonblank strings", field)
			}
		}
	}
	return nil
}
