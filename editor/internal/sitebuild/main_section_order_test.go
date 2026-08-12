package sitebuild

import "testing"

func TestMainPageSectionOrderValidation(t *testing.T) {
	order := []any{}
	visible := []any{}
	hidden := []any{}
	for i, section := range mainSections {
		order = append(order, section)
		if i%2 == 0 {
			visible = append(visible, section)
		} else {
			hidden = append(hidden, section)
		}
	}
	for _, test := range []struct {
		name  string
		order any
		valid bool
	}{
		{"legacy", nil, true},
		{"intermixed", order, true},
		{"missing section", order[1:], false},
		{"duplicate section", append(append([]any{}, order[1:]...), order[1]), false},
		{"visible order mismatch", append(append([]any{}, order[1:]...), order[0]), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings := record{"main_page_sections": visible, "hidden_main_page_sections": hidden, "main_page_section_order": test.order}
			v := &validator{}
			v.mainPageSectionOrder(settings)
			if (len(v.errors) == 0) != test.valid {
				t.Fatalf("errors = %v, valid = %v", v.errors, test.valid)
			}
		})
	}
}
