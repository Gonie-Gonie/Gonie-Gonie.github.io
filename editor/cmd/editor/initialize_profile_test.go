package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/sitebuild"
)

func TestInitializeProfile(t *testing.T) {
	settings, err := decodeSettings(fixtureSettingsJSON())
	if err != nil {
		t.Fatal(err)
	}
	if err := normaliseLoadedSettings(&settings); err != nil {
		t.Fatal(err)
	}
	settings.ColorTheme = "ocean"
	settings.CVTemplate = "ledger"
	settings.CVColorMode = "monotone"
	settings.HiddenWebPages = []string{"board"}
	settings.HiddenWebSections = []string{"project_timeline"}
	settings.EditorShortcuts["save"] = "Ctrl+Shift+S"
	settings.Journals = []PublicationVenue{{ID: "old-journal", NameEN: "Old Journal"}}
	settings.Conferences = []PublicationVenue{{ID: "old-conference", NameEN: "Old Conference"}}
	settings.extraFields["future_display_option"] = json.RawMessage(`true`)
	raw, err := marshalSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	root := newTempRepoFixture(t, raw)
	path := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	for _, directory := range []string{"data/media", "data/document", "exports"} {
		if err := os.Mkdir(path(directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fixtureFiles := map[string]string{
		"data/version.json":                  "{\"version\":\"1.0.0\"}\n",
		"data/media/profile.jpg":             "old photo",
		"data/media/site-image.jpg":          "referenced from site source",
		"data/document/unused.pdf":           "old PDF",
		"index.html":                         "<img src=\"data/media/site-image.jpg\">\n",
		"data/publication-citations.json":    "{\"records\":{\"old\":{}}}\n",
		"exports/publication-citations.json": "{\"records\":{\"old\":{}}}\n",
		"exports/publications.bib":           "old bibliography",
		"exports/publications.ris":           "old RIS",
		"exports/publications.csl.json":      "[\"old CSL\"]\n",
		"exports/unrelated.txt":              "keep custom export",
		"CNAME":                              "keep.example.org\n",
	}
	for name, contents := range fixtureFiles {
		if err := os.WriteFile(path(name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := &App{repoRoot: root}
	beforeProfile := readFixtureFile(t, path("data/profile.json"))
	if _, err := app.InitializeProfile(InitializeProfileRequest{}); err == nil {
		t.Fatal("initialization succeeded without confirmation")
	}
	app.dirty = true
	req := InitializeProfileRequest{Confirmed: true}
	if _, err := app.InitializeProfile(req); err == nil {
		t.Fatal("initialization succeeded with outstanding changes")
	}
	if !bytes.Equal(readFixtureFile(t, path("data/profile.json")), beforeProfile) {
		t.Fatal("a rejected request changed the profile")
	}
	app.dirty = false
	reset, err := app.InitializeProfile(req)
	if err != nil {
		t.Fatal(err)
	}
	if reset.AttachmentCleanup == nil || reset.AttachmentCleanup.Warning != "" || reset.AttachmentCleanup.MediaRemoved != 1 || reset.AttachmentCleanup.DocumentsRemoved != 1 {
		t.Fatalf("attachment cleanup = %#v", reset.AttachmentCleanup)
	}
	reopened, err := app.LoadEditorData()
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.People) != 1 || !reopened.People[0].IsSelf || reopened.People[0].NameEN != "Your Name" {
		t.Fatalf("initialized people = %#v", reopened.People)
	}
	if len(reopened.Projects)+len(reopened.Publications)+len(reopened.Software)+len(reopened.Board)+len(reopened.Awards)+len(reopened.AcademicActivities) != 0 {
		t.Fatal("old portfolio content is still available through the editor")
	}
	got := reopened.Settings
	if got.ColorTheme != settings.ColorTheme || got.CVTemplate != settings.CVTemplate || got.CVColorMode != settings.CVColorMode ||
		!reflect.DeepEqual(got.EditorShortcuts, settings.EditorShortcuts) ||
		!reflect.DeepEqual(got.HiddenWebPages, settings.HiddenWebPages) || !reflect.DeepEqual(got.HiddenWebSections, settings.HiddenWebSections) {
		t.Fatalf("initialization changed display or editor preferences: %#v", got)
	}
	if len(got.MainPageSections) != 0 || len(got.CVSections) != 0 ||
		len(got.HiddenMainPageSections) != len(supportedMainPageSections) || len(got.HiddenCVSections) != len(supportedCVSections) {
		t.Fatalf("empty sections did not start hidden: %#v", got)
	}
	if len(got.Topics)+len(got.Journals)+len(got.Conferences) != 0 {
		t.Fatal("old categorization or venues were retained")
	}
	if string(got.extraFields["future_display_option"]) != "true" {
		t.Fatal("unknown configuration was unexpectedly removed")
	}
	for _, name := range []string{"data/media/profile.jpg", "data/document/unused.pdf"} {
		if _, err := os.Stat(path(name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", name, err)
		}
	}
	for _, name := range []string{"index.html", "CNAME", "data/version.json", "data/media/site-image.jpg", "exports/unrelated.txt"} {
		if string(readFixtureFile(t, path(name))) != fixtureFiles[name] {
			t.Fatalf("initialization changed %s", name)
		}
	}
	for name, expected := range map[string]string{
		"exports/publications.bib": "\n", "exports/publications.ris": "\n", "exports/publications.csl.json": "[]\n",
		"data/publication-citations.json": "{\n  \"records\": {}\n}\n", "exports/publication-citations.json": "{\n  \"records\": {}\n}\n",
	} {
		if actual := string(readFixtureFile(t, path(name))); actual != expected {
			t.Fatalf("%s = %q, want %q", name, actual, expected)
		}
	}
	profile, err := readProfile(path("data/profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	profile.Data["identity"].(map[string]any)["name_en"] = "New Owner"
	save := saveRequestRevisions(reopened)
	save.SaveProfile = true
	save.Profile, err = json.Marshal(profile.Data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveEditorData(save); err != nil {
		t.Fatalf("initialized profile cannot be edited: %v", err)
	}
	if err := sitebuild.Validate(root); err != nil {
		t.Fatal(err)
	}
}
