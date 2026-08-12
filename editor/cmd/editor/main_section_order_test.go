package main

import (
	"reflect"
	"testing"
)

func TestMainPageSectionOrderRoundTrip(t *testing.T) {
	app := &App{repoRoot: newTempRepoFixture(t, fixtureSettingsJSON())}
	loaded, err := app.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.MainPageSectionOrder != nil {
		t.Fatal("legacy settings unexpectedly contained a total order")
	}
	draft := loaded.Settings
	order := []string{"experience", "education", "skills", "academic_activities", "awards", "patents", "teaching", "certifications", "scholarships"}
	draft.MainPageSectionOrder = order
	draft.MainPageSections, draft.HiddenMainPageSections = partitionMainPageSectionOrder(order, []string{"education", "patents"})
	saved, err := app.SaveSettings(SaveSettingsRequest{Revision: loaded.Revision, Settings: draft})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Settings.MainPageSectionOrder, order) {
		t.Fatalf("saved order = %v, want %v", saved.Settings.MainPageSectionOrder, order)
	}
	loaded, err = app.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Settings.MainPageSectionOrder, order) {
		t.Fatalf("reloaded order = %v, want %v", loaded.Settings.MainPageSectionOrder, order)
	}
	// Removing only the visibility flag restores the original position.
	loaded.Settings.MainPageSections, loaded.Settings.HiddenMainPageSections = partitionMainPageSectionOrder(order, []string{"patents"})
	if err := validateMainPageSectionOrder(loaded.Settings.MainPageSectionOrder, loaded.Settings.MainPageSections, loaded.Settings.HiddenMainPageSections); err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.MainPageSections[1] != "education" {
		t.Fatal("changing visibility did not restore the original location")
	}
	counts := map[string]int{}
	for _, section := range order {
		counts[section] = 1
	}
	counts["skills"] = 0
	autoHideEmptyMainSections(&loaded.Settings, counts)
	if !reflect.DeepEqual(loaded.Settings.MainPageSectionOrder, order) || !reflect.DeepEqual(loaded.Settings.HiddenMainPageSections, []string{"skills", "patents"}) {
		t.Fatalf("auto-hide changed ordering: %#v", loaded.Settings)
	}
	if err := validateMainPageSectionOrder(loaded.Settings.MainPageSectionOrder, loaded.Settings.MainPageSections, loaded.Settings.HiddenMainPageSections); err != nil {
		t.Fatal(err)
	}
}

func TestMainPageSectionOrderValidation(t *testing.T) {
	order := append([]string{}, supportedMainPageSections...)
	visible, hidden := partitionMainPageSectionOrder(order, []string{order[1], order[3]})
	for _, test := range []struct {
		name  string
		order []string
		valid bool
	}{
		{"legacy order absent", nil, true},
		{"intermixed", order, true},
		{"missing", order[1:], false},
		{"duplicate", append(append([]string{}, order[1:]...), order[1]), false},
		{"misordered", append(append([]string{}, order[1:]...), order[0]), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateMainPageSectionOrder(test.order, visible, hidden); (err == nil) != test.valid {
				t.Fatalf("validation result = %v, valid = %v", err, test.valid)
			}
		})
	}
}
