package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProfessionalTrainingProfileRoundTrip(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	var profile map[string]any
	if err := json.Unmarshal(readFixtureFile(t, filepath.Join(root, "data", "profile.json")), &profile); err != nil {
		t.Fatal(err)
	}
	guest := map[string]any{"category": "guest", "title_en": "Workshop", "title_ko": "", "start_date": "2026-01-01", "end_date": "2026-01-01", "visible_in_CV": true}
	workshop := map[string]any{
		"category": "guest", "title_en": "Invited lecture with exact dates", "title_ko": "", "start_date": "2026-12-01", "end_date": "2026-12-03", "visible_in_CV": true,
		"notes_en": []any{"Lecture introduction", "", "Third bullet"}, "notes_ko": []any{"강연 소개", "국문만", ""},
	}
	singleDayWorkshop := map[string]any{"category": "guest", "title_en": "Single-day workshop", "title_ko": "", "start_date": "2026-12-01", "end_date": "", "visible_in_CV": true}
	training := map[string]any{
		"category": "professional_training", "title_en": "Energy analysis training", "title_ko": "에너지 분석 교육",
		"audience_en": "Practitioners", "audience_ko": "실무자", "start_date": "2026-12-01", "end_date": "2026-12-03",
		"location_en": "Seoul Station, Conference Room", "location_ko": "서울역 회의실",
		"participant_count": float64(56),
		"notes_en":          []any{"", "Practical energy analysis"}, "notes_ko": []any{"첫 번째 설명", "에너지 분석 실습", "세 번째 설명"}, "visible_in_CV": false,
	}
	profile["teaching"] = []any{guest, workshop, singleDayWorkshop, training}
	input, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := buildProfileSave(input)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := readProfileBytes(saved)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := profileForEditor(loaded)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(editor, &result); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result["teaching"], profile["teaching"]) {
		t.Fatalf("Teaching records changed on round trip: %#v", result["teaching"])
	}
	delete(training, "participant_count")
	withoutCount, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	_, stored, err := buildProfileSave(withoutCount)
	if err != nil {
		t.Fatalf("Training without participant count rejected: %v", err)
	}
	if items, ok := stored.Data["teaching"].([]any); !ok || len(items) != 4 {
		t.Fatalf("Unexpected saved teaching records: %#v", stored.Data["teaching"])
	} else if _, exists := items[3].(map[string]any)["participant_count"]; exists {
		t.Fatal("Participant count was added when omitted")
	}
	training["participant_count"] = ""
	invalidCount, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildProfileSave(invalidCount); err == nil || !strings.Contains(err.Error(), "participant_count") {
		t.Fatalf("Invalid training participant count accepted: %v", err)
	}
	training["participant_count"] = float64(56)
	workshop["notes_en"] = []any{"Introduction", "", ""}
	invalid, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildProfileSave(invalid); err == nil || !strings.Contains(err.Error(), "row 3") {
		t.Fatalf("Entirely blank invited lecture bullet accepted: %v", err)
	}
	workshop["notes_en"] = []any{"Lecture introduction", "", "Third bullet"}
	training["location_en"] = 42
	invalid, err = json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildProfileSave(invalid); err == nil || !strings.Contains(err.Error(), "location_en") {
		t.Fatalf("Invalid training location accepted: %v", err)
	}
	training["location_en"] = "Seoul Station, Conference Room"
	training["end_date"] = "2026-11-30"
	invalid, err = json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildProfileSave(invalid); err == nil || !strings.Contains(err.Error(), "end_date") {
		t.Fatalf("Invalid training dates accepted: %v", err)
	}
	training["end_date"] = ""
	workshop["end_date"] = "2026-11-30"
	invalid, err = json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildProfileSave(invalid); err == nil || !strings.Contains(err.Error(), "end_date") {
		t.Fatalf("Invalid workshop dates accepted: %v", err)
	}
}
