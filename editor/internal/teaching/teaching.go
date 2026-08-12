// Package teaching validates teaching activities stored in profile.json.
package teaching

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/profiledates"
)

var yearPattern = regexp.MustCompile(`^[0-9]{4}$`)

// These counts are also read as JavaScript numbers by the editor and site.
const maxSafeInteger = 9007199254740991

func validParticipantCount(value any) bool {
	var count int64
	switch number := value.(type) {
	case json.Number:
		var err error
		count, err = number.Int64()
		if err != nil {
			return false
		}
	case int:
		count = int64(number)
	case int64:
		count = number
	case float64:
		return number >= 1 && number <= maxSafeInteger && number == math.Trunc(number)
	default:
		return false
	}
	return count > 0 && count <= maxSafeInteger
}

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
	case "full_time", "lecturer", "guest", "professional_training":
	case "":
		if !legacy {
			return fmt.Errorf("category must be full_time, lecturer, guest, or professional_training")
		}
	default:
		return fmt.Errorf("category must be full_time, lecturer, guest, or professional_training")
	}
	dateBased := category == "professional_training" || category == "guest"

	textFields := []string{"audience_en", "audience_ko", "start_year", "end_year"}
	if category == "professional_training" {
		textFields = append(textFields, "location_en", "location_ko")
		if value, exists := item["participant_count"]; exists && !validParticipantCount(value) {
			return fmt.Errorf("participant_count must be a positive safe integer")
		}
	}
	for _, field := range textFields {
		if value, exists := item[field]; exists {
			if _, ok := value.(string); !ok {
				return fmt.Errorf("%s must be a string", field)
			}
		}
	}
	for _, field := range []string{"start_year", "end_year"} {
		value, _ := item[field].(string)
		if dateBased && value != "" {
			return fmt.Errorf("%s must use start_date and end_date instead of %s", category, field)
		}
		if value != "" && (!yearPattern.MatchString(value) || value == "0000") {
			return fmt.Errorf("%s must be a four-digit year", field)
		}
	}
	if dateBased {
		if err := profiledates.Validate(item); err != nil {
			return err
		}
	}
	start, _ := item["start_year"].(string)
	end, _ := item["end_year"].(string)
	if end != "" && (start == "" || end < start) {
		return fmt.Errorf("end_year requires a start_year no later than end_year")
	}

	// Date-based teaching edits paired bilingual bullets. A row can be
	// untranslated, but it must contain text in at least one language.
	// Uneven existing arrays represent missing translations, not empty rows.
	var nonblank [2][]bool
	for language, field := range []string{"notes_en", "notes_ko"} {
		value, exists := item[field]
		if !exists {
			continue
		}
		notes, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be a list of strings", field)
		}
		nonblank[language] = make([]bool, len(notes))
		for index, value := range notes {
			note, ok := value.(string)
			if dateBased {
				if !ok {
					return fmt.Errorf("%s must contain only strings", field)
				}
				nonblank[language][index] = strings.TrimSpace(note) != ""
				continue
			}
			if !ok || strings.TrimSpace(note) == "" {
				return fmt.Errorf("%s must contain only nonblank strings", field)
			}
		}
	}
	if dateBased {
		for index := 0; index < max(len(nonblank[0]), len(nonblank[1])); index++ {
			english := index < len(nonblank[0]) && nonblank[0][index]
			korean := index < len(nonblank[1]) && nonblank[1][index]
			if !english && !korean {
				return fmt.Errorf("notes_en and notes_ko row %d must contain text in at least one language", index+1)
			}
		}
	}
	return nil
}
