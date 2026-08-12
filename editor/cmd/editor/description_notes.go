package main

import (
	"encoding/json"
	"fmt"
)

const (
	maxDescriptionPairs  = 100
	maxDescriptionLength = 5_000
)

func decodeDescriptionNotes(raw json.RawMessage, contextLabel string) ([]string, error) {
	var values []*string
	if err := json.Unmarshal(raw, &values); err != nil || values == nil {
		return nil, fmt.Errorf("%s는 문자열 배열이어야 합니다", contextLabel)
	}
	notes := make([]string, len(values))
	for index, value := range values {
		if value == nil {
			return nil, fmt.Errorf("%s의 %d번째 설명은 문자열이어야 합니다", contextLabel, index+1)
		}
		notes[index] = *value
	}
	return notes, nil
}

func validateDescriptionNotes(notesEN, notesKR []string, contextLabel string) error {
	if len(notesEN) == 0 || len(notesKR) == 0 {
		return fmt.Errorf("%s에는 하나 이상의 설명 행이 필요합니다", contextLabel)
	}
	count := max(len(notesEN), len(notesKR))
	if count > maxDescriptionPairs {
		return fmt.Errorf("%s의 설명은 최대 %d행까지 입력할 수 있습니다", contextLabel, maxDescriptionPairs)
	}
	for _, language := range []struct {
		label string
		notes []string
	}{{"영문", notesEN}, {"국문", notesKR}} {
		for index, note := range language.notes {
			if note != "" {
				label := fmt.Sprintf("%s %d번째 %s 설명", contextLabel, index+1, language.label)
				if err := validateSoftwareText(note, label, maxDescriptionLength, true, false); err != nil {
					return err
				}
			}
		}
	}
	for index := range count {
		englishEmpty := index >= len(notesEN) || notesEN[index] == ""
		koreanEmpty := index >= len(notesKR) || notesKR[index] == ""
		if englishEmpty && koreanEmpty {
			return fmt.Errorf("%s의 %d번째 설명에는 영문 또는 국문을 입력해 주세요", contextLabel, index+1)
		}
	}
	return nil
}
