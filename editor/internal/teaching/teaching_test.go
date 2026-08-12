package teaching

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func trainingFixture() map[string]any {
	return map[string]any{
		"category":    "professional_training",
		"title_en":    "Building energy training",
		"title_ko":    "건물 에너지 실무 교육",
		"audience_en": "Industry professionals",
		"audience_ko": "실무자",
		"start_date":  "2028-02-29",
		"end_date":    "2028-03-01",
		"notes_en":    []any{"Practical energy modeling"},
		"notes_ko":    []any{"에너지 모델링 실습"},
	}
}

func TestProfessionalTrainingDates(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"completed", func(item map[string]any) {}, ""},
		{"same day", func(item map[string]any) { item["end_date"] = item["start_date"] }, ""},
		{"single day with blank end", func(item map[string]any) { item["end_date"] = "" }, ""},
		{"empty inactive years", func(item map[string]any) { item["start_year"], item["end_year"] = "", "" }, ""},
		{"missing start", func(item map[string]any) { delete(item, "start_date") }, "start_date"},
		{"empty start", func(item map[string]any) { item["start_date"] = "" }, "start_date"},
		{"invalid leap day", func(item map[string]any) { item["start_date"] = "2027-02-29" }, "start_date"},
		{"zero year", func(item map[string]any) { item["start_date"] = "0000-01-01" }, "start_date"},
		{"partial date", func(item map[string]any) { item["start_date"] = "2028-02" }, "start_date"},
		{"date type", func(item map[string]any) { item["start_date"] = 2028 }, "start_date"},
		{"missing end", func(item map[string]any) { delete(item, "end_date") }, "end_date"},
		{"invalid end", func(item map[string]any) { item["end_date"] = "2028-02-30" }, "end_date"},
		{"end before start", func(item map[string]any) { item["end_date"] = "2028-02-28" }, "end_date"},
		{"conflicting start year", func(item map[string]any) { item["start_year"] = "2028" }, "start_year"},
		{"conflicting end year", func(item map[string]any) { item["end_year"] = "2028" }, "end_year"},
		{"invalid audience", func(item map[string]any) { item["audience_ko"] = nil }, "audience_ko"},
		{"invalid notes", func(item map[string]any) { item["notes_ko"] = []any{"", ""} }, "notes_ko"},
		{"blank title", func(item map[string]any) { item["title_en"], item["title_ko"] = "", "" }, "title"},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := trainingFixture()
			test.change(item)
			err := Validate(item)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, expected error containing %q", err, test.want)
			}
		})
	}
}

func TestExistingTeachingCategoriesRemainValid(t *testing.T) {
	for _, category := range []string{"full_time", "lecturer"} {
		t.Run(category, func(t *testing.T) {
			item := map[string]any{"category": category, "title_en": "Course", "title_ko": ""}
			if err := Validate(item); err != nil {
				t.Fatalf("existing row with no year period rejected: %v", err)
			}
			item["start_year"], item["end_year"] = "2024", "2026"
			if err := Validate(item); err != nil {
				t.Fatalf("existing year-based row rejected: %v", err)
			}
			item["end_year"] = "2023"
			if err := Validate(item); err == nil {
				t.Fatal("end year before start year accepted")
			}
		})
	}
	legacy := map[string]any{"title_en": "Course", "title_ko": "", "period": "2024 Fall", "detail_en": "Seminar"}
	if err := Validate(legacy); err != nil {
		t.Fatalf("legacy teaching rejected: %v", err)
	}
}

func TestProfessionalTrainingLocation(t *testing.T) {
	for _, test := range []struct {
		name   string
		fields map[string]any
		want   string
	}{
		{"absent", nil, ""},
		{"blank", map[string]any{"location_en": "", "location_ko": ""}, ""},
		{"Korean only", map[string]any{"location_ko": "서울역"}, ""},
		{"English only", map[string]any{"location_en": "Seoul Station"}, ""},
		{"bilingual", map[string]any{"location_en": "Seoul Station, Conference Room", "location_ko": "서울역 회의실"}, ""},
		{"invalid Korean", map[string]any{"location_ko": 42}, "location_ko"},
		{"invalid English", map[string]any{"location_en": []any{"Seoul"}}, "location_en"},
		{"null location", map[string]any{"location_en": nil}, "location_en"},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := trainingFixture()
			for field, value := range test.fields {
				item[field] = value
			}
			err := Validate(item)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, expected error containing %q", err, test.want)
			}
		})
	}
}

func TestProfessionalTrainingParticipantCount(t *testing.T) {
	if err := Validate(trainingFixture()); err != nil {
		t.Fatalf("training without participant_count rejected: %v", err)
	}
	for _, test := range []struct {
		name  string
		value any
		valid bool
	}{
		{"one participant", json.Number("1"), true},
		{"ordinary number", json.Number("56"), true},
		{"maximum safe integer", json.Number("9007199254740991"), true},
		{"in-memory int", 56, true},
		{"in-memory int64", int64(56), true},
		{"in-memory float64", 56.0, true},
		{"zero", json.Number("0"), false},
		{"negative", json.Number("-56"), false},
		{"fraction", json.Number("56.5"), false},
		{"noninteger float64", 56.5, false},
		{"above maximum", json.Number("9007199254740992"), false},
		{"above int64 range", json.Number("9223372036854775808"), false},
		{"integer-like string", "56", false},
		{"empty string", "", false},
		{"null", nil, false},
		{"boolean", true, false},
		{"array", []any{56}, false},
		{"infinite", math.Inf(1), false},
		{"not a number", math.NaN(), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := trainingFixture()
			item["participant_count"] = test.value
			err := Validate(item)
			if test.valid {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "participant_count") {
				t.Fatalf("Validate() = %v, expected participant_count error", err)
			}
		})
	}
	for _, category := range []string{"guest", "full_time", "lecturer"} {
		item := trainingFixture()
		item["category"] = category
		item["participant_count"] = "unrecognized metadata"
		if err := Validate(item); err != nil {
			t.Fatalf("validation changed for %s: %v", category, err)
		}
	}
}

func TestWorkshopDates(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"date range", func(item map[string]any) {}, ""},
		{"same day", func(item map[string]any) { item["end_date"] = item["start_date"] }, ""},
		{"single day with blank end", func(item map[string]any) { item["end_date"] = "" }, ""},
		{"missing end", func(item map[string]any) { delete(item, "end_date") }, "end_date"},
		{"empty inactive years", func(item map[string]any) { item["start_year"], item["end_year"] = "", "" }, ""},
		{"old years", func(item map[string]any) {
			delete(item, "start_date")
			delete(item, "end_date")
			item["start_year"], item["end_year"] = "2022", "2025"
		}, "start_year"},
		{"old free-text period", func(item map[string]any) {
			delete(item, "start_date")
			delete(item, "end_date")
			item["period"] = "2022 Fall"
		}, "start_date"},
		{"missing start", func(item map[string]any) { delete(item, "start_date") }, "start_date"},
		{"empty start", func(item map[string]any) { item["start_date"] = "" }, "start_date"},
		{"partial start", func(item map[string]any) { item["start_date"] = "2028-02" }, "start_date"},
		{"invalid start", func(item map[string]any) { item["start_date"] = "2027-02-29" }, "start_date"},
		{"invalid start type", func(item map[string]any) { item["start_date"] = nil }, "start_date"},
		{"invalid end", func(item map[string]any) { item["end_date"] = "2028-02-30" }, "end_date"},
		{"invalid end type", func(item map[string]any) { item["end_date"] = nil }, "end_date"},
		{"end before start", func(item map[string]any) { item["end_date"] = "2028-02-28" }, "end_date"},
		{"conflicting start year", func(item map[string]any) { item["start_year"] = "2028" }, "start_year"},
		{"conflicting end year", func(item map[string]any) { item["end_year"] = "2028" }, "end_year"},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := trainingFixture()
			item["category"] = "guest"
			test.change(item)
			_, hadEnd := item["end_date"]
			err := Validate(item)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if _, hasEnd := item["end_date"]; hasEnd != hadEnd {
					t.Fatal("date validation changed the source record")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, expected error containing %q", err, test.want)
			}
		})
	}
}

func TestDateBasedTeachingPairedNotes(t *testing.T) {
	for _, category := range []string{"guest", "professional_training"} {
		t.Run(category, func(t *testing.T) {
			for _, test := range []struct {
				name  string
				notes map[string]any
				want  string
			}{
				{"both omitted", nil, ""},
				{"both empty", map[string]any{"notes_en": []any{}, "notes_ko": []any{}}, ""},
				{"untranslated Korean row", map[string]any{"notes_en": []any{""}, "notes_ko": []any{"국문 설명"}}, ""},
				{"untranslated English row", map[string]any{"notes_en": []any{"English description"}, "notes_ko": []any{" \t"}}, ""},
				{"middle untranslated rows", map[string]any{
					"notes_en": []any{"", "English second", "English third"},
					"notes_ko": []any{"첫 번째 설명", "", "세 번째 설명"},
				}, ""},
				{"uneven lengths", map[string]any{"notes_en": []any{"First"}, "notes_ko": []any{"첫 번째", "두 번째"}}, ""},
				{"one omitted", map[string]any{"notes_ko": []any{"국문만"}}, ""},
				{"blank pair", map[string]any{"notes_en": []any{"  "}, "notes_ko": []any{""}}, "row 1"},
				{"uneven blank tail", map[string]any{"notes_en": []any{"First", " "}, "notes_ko": []any{"첫 번째"}}, "row 2"},
				{"blank untranslated gap", map[string]any{"notes_en": []any{"First", "", "Third"}, "notes_ko": []any{"첫 번째"}}, "row 2"},
				{"wrong array type", map[string]any{"notes_en": "English"}, "notes_en"},
				{"wrong member type", map[string]any{"notes_ko": []any{42}, "notes_en": []any{"English"}}, "notes_ko"},
				{"null member", map[string]any{"notes_en": []any{nil}, "notes_ko": []any{"국문"}}, "notes_en"},
				{"null array", map[string]any{"notes_en": nil}, "notes_en"},
			} {
				t.Run(test.name, func(t *testing.T) {
					item := trainingFixture()
					item["category"] = category
					delete(item, "notes_en")
					delete(item, "notes_ko")
					for key, value := range test.notes {
						item[key] = value
					}
					err := Validate(item)
					if test.want == "" {
						if err != nil {
							t.Fatal(err)
						}
					} else if err == nil || !strings.Contains(err.Error(), test.want) {
						t.Fatalf("Validate() = %v, expected error containing %q", err, test.want)
					}
				})
			}
		})
	}
}

func TestAnnualTeachingNotesRemainNonblank(t *testing.T) {
	for _, category := range []string{"full_time", "lecturer"} {
		item := map[string]any{
			"category": category, "title_en": "Teaching", "title_ko": "",
			"start_year": "2024", "end_year": "2025",
			"notes_en": []any{""}, "notes_ko": []any{"국문 설명"},
		}
		if err := Validate(item); err == nil || !strings.Contains(err.Error(), "notes_en") {
			t.Fatalf("%s: annual teaching accepts blank note: %v", category, err)
		}
	}
}
