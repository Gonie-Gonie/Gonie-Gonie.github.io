package sitebuild

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProfessionalTrainingProfileValidation(t *testing.T) {
	root, data := repositoryData(t)
	training := record{
		"category": "professional_training", "title_en": "Energy analysis training", "title_ko": "에너지 분석 교육",
		"audience_en": "Practitioners", "audience_ko": "실무자", "start_date": "2026-12-01", "end_date": "2026-12-03",
		"location_en": "Seoul Station, Conference Room", "location_ko": "서울역 회의실",
		"participant_count": json.Number("56"),
		"notes_en":          []any{"", "Practical energy analysis"}, "notes_ko": []any{"첫 번째 설명", "에너지 분석 실습"}, "visible_in_CV": true,
	}
	profile := obj(data["profile"])
	profile["teaching"] = append(array(profile["teaching"]), training)
	if failures := validateData(root, data); len(failures) != 0 {
		t.Fatalf("Valid professional training rejected: %v", failures)
	}
	training["participant_count"] = json.Number("56.5")
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "participant_count must be a positive safe integer") {
		t.Fatalf("Invalid professional training participant count accepted: %v", failures)
	}
	delete(training, "participant_count")
	if failures := validateData(root, data); len(failures) != 0 {
		t.Fatalf("Professional training without participant count rejected: %v", failures)
	}
	training["notes_ko"] = []any{"", "에너지 분석 실습"}
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "notes_en and notes_ko row 1") {
		t.Fatalf("Entirely blank professional training bullet accepted: %v", failures)
	}
	training["notes_ko"] = []any{"첫 번째 설명", "에너지 분석 실습"}
	training["location_ko"] = []any{"서울역"}
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "location_ko must be a string") {
		t.Fatalf("Invalid professional training location accepted: %v", failures)
	}
	training["location_ko"] = ""
	delete(training, "location_en")
	training["end_date"] = ""
	if failures := validateData(root, data); len(failures) != 0 {
		t.Fatalf("Single-day professional training rejected: %v", failures)
	}
	training["end_date"] = "2026-11-30"
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "end_date cannot precede start_date") {
		t.Fatalf("Invalid professional training dates accepted: %v", failures)
	}
}

func TestWorkshopProfileValidation(t *testing.T) {
	root, data := repositoryData(t)
	workshop := record{
		"category": "guest", "title_en": "Energy analysis workshop", "title_ko": "에너지 분석 워크숍",
		"start_date": "2026-12-01", "end_date": "2026-12-03", "visible_in_CV": true,
	}
	profile := obj(data["profile"])
	profile["teaching"] = append(array(profile["teaching"]), workshop)
	if failures := validateData(root, data); len(failures) != 0 {
		t.Fatalf("Workshop date range rejected: %v", failures)
	}
	workshop["end_date"] = ""
	if failures := validateData(root, data); len(failures) != 0 {
		t.Fatalf("Single-day workshop with blank end rejected: %v", failures)
	}
	delete(workshop, "end_date")
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "end_date must be blank or a valid YYYY-MM-DD date") {
		t.Fatalf("Workshop with omitted end accepted: %v", failures)
	}
	workshop["end_date"] = "2026-11-30"
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "end_date cannot precede start_date") {
		t.Fatalf("Invalid workshop dates accepted: %v", failures)
	}
	workshop["end_date"] = ""
	workshop["start_year"] = "2026"
	if failures := validateData(root, data); !strings.Contains(strings.Join(failures, "\n"), "guest must use start_date and end_date instead of start_year") {
		t.Fatalf("Mixed year/date workshop accepted: %v", failures)
	}
}
