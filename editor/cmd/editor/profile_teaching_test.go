package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProfileTeachingRoundTrip(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	var profile map[string]any
	if err := json.Unmarshal(readFixtureFile(t, filepath.Join(root, "data", "profile.json")), &profile); err != nil {
		t.Fatal(err)
	}
	legacy := map[string]any{
		"title_en": "Special course", "title_ko": "",
		"period":    "Spring semester and a winter intensive",
		"detail_en": "First day\nSecond day", "detail_ko": "기존 설명", "visible_in_CV": true,
	}
	teachingRows := []any{legacy}
	for _, item := range []struct{ category, start, end string }{
		{"full_time", "2024", "2025"}, {"lecturer", "2020", ""}, {"guest", "2023", "2023"},
	} {
		teachingRows = append(teachingRows, map[string]any{
			"category": item.category, "title_en": "", "title_ko": "건축환경",
			"audience_en": "Undergraduates", "audience_ko": "학부생",
			"start_year": item.start, "end_year": item.end,
			"notes_en": []any{"Lab and discussion"}, "notes_ko": []any{"설계 연습", "발표"},
			"visible_in_CV": false,
		})
	}
	teachingRows = append(teachingRows, map[string]any{
		"category": "", "title_en": "Earlier course", "title_ko": "",
		"period": "Every other semester", "detail_en": "Old detail",
		"start_year": "", "end_year": "", "notes_en": []any{}, "visible_in_CV": true,
	})
	profile["teaching"] = teachingRows
	input, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	_, saved, err := buildProfileSave(input)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Data["teaching"]; !reflect.DeepEqual(got, teachingRows) {
		t.Fatalf("teaching entries changed on round trip: %#v", got)
	}
}

func TestProfileTeachingRejectsInvalidFields(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	var profile map[string]any
	if err := json.Unmarshal(readFixtureFile(t, filepath.Join(root, "data", "profile.json")), &profile); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		field string
		value any
	}{
		{"missing category", "category", ""},
		{"unrecognized category", "category", "visitor"},
		{"wrong category type", "category", []any{"guest"}},
		{"missing course title", "title_en", " "},
		{"wrong audience type", "audience_ko", false},
		{"non-year start", "start_year", "2024-01"},
		{"year zero", "start_year", "0000"},
		{"end without start", "start_year", ""},
		{"reversed years", "end_year", "2023"},
		{"wrong notes type", "notes_en", "Workshop"},
		{"null notes", "notes_en", nil},
		{"blank note", "notes_en", []any{" "}},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := map[string]any{
				"category": "guest", "title_en": "Workshop", "title_ko": "",
				"start_year": "2024", "end_year": "2025",
			}
			item[test.field] = test.value
			profile["teaching"] = []any{item}
			input, err := json.Marshal(profile)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := buildProfileSave(input); err == nil || !strings.Contains(err.Error(), test.field) {
				t.Fatalf("saving invalid teaching %s returned %v", test.field, err)
			}
		})
	}
}
