package sitebuild

import "testing"

func TestPersonNotesRequireOneLanguagePerPair(t *testing.T) {
	tests := []struct {
		name       string
		en, ko     any
		wantErrors bool
	}{
		{"empty arrays", []any{}, []any{}, false},
		{"legacy uneven arrays", []any{"First", "Second"}, []any{"첫 번째"}, false},
		{"paired untranslated values", []any{"", "Second", "Third"}, []any{"첫 번째", "", "세 번째"}, false},
		{"blank pair", []any{"First", ""}, []any{"첫 번째", ""}, true},
		{"empty tail", []any{"First", ""}, []any{"첫 번째"}, true},
		{"null member", []any{nil}, []any{"국문"}, true},
		{"invalid text", []any{42}, []any{"국문"}, true},
		{"whitespace-only placeholder", []any{"  "}, []any{"국문"}, true},
		{"missing array", nil, []any{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := validator{}
			v.personNotes(record{"notes_en": tt.en, "notes_ko": tt.ko}, "test")
			if got := len(v.errors) > 0; got != tt.wantErrors {
				t.Fatalf("personNotes() errors = %v, want errors: %t", v.errors, tt.wantErrors)
			}
		})
	}
}
