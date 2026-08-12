package sitebuild

import "testing"

func TestSoftwareLinkValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		links any
		valid bool
	}{
		{"bare URL", []any{"https://example.org"}, true},
		{"shared label", []any{record{"url": "https://example.org/docs", "label": "Documentation"}}, true},
		{"optional label", []any{record{"url": "https://example.org/docs"}}, true},
		{"legacy labels", []any{record{"url": "https://example.org/docs", "label_en": "Documentation", "label_ko": "문서"}}, true},
		{"invalid shared label", []any{record{"url": "https://example.org", "label": 42}}, false},
		{"invalid legacy label", []any{record{"url": "https://example.org", "label_ko": true}}, false},
		{"invalid URL", []any{record{"url": "javascript:alert(1)", "label": "Invalid"}}, false},
		{"missing URL", []any{record{"label": "Invalid"}}, false},
		{"invalid shape", "https://example.org", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &validator{}
			v.softwareLinks(tc.links, "fixture")
			if (len(v.errors) == 0) != tc.valid {
				t.Fatalf("valid = %v, errors = %v", tc.valid, v.errors)
			}
		})
	}
}
