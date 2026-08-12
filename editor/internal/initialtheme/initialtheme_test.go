package initialtheme

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestScriptCarriesOnlyThemeSettingsAndEscapesCode(t *testing.T) {
	raw := []byte(`{"color_theme":"custom-2","custom_themes":{"custom-2":{"name":"</script><script>alert(1)</script>","base_theme":"graphite","colors":{"bg":"#010203"},"private_note":"omit"}},"email":"private@example.com","journals":[{"name":"omit"}]}`)
	script, err := Script(raw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(script, []byte("</script>")) || bytes.Contains(script, []byte("private")) || bytes.Contains(script, []byte("journals")) {
		t.Fatalf("export included unrelated data or unescaped markup: %s", script)
	}
	const prefix = "// Generated from data/settings.json.\nwindow.SiteThemes.applyInitial("
	if !strings.HasPrefix(string(script), prefix) || !strings.HasSuffix(string(script), ");\n") {
		t.Fatalf("unexpected bootstrap: %s", script)
	}
	var settings map[string]any
	if err := json.Unmarshal(script[len(prefix):len(script)-3], &settings); err != nil {
		t.Fatal(err)
	}
	if settings["color_theme"] != "custom-2" || len(settings) != 2 {
		t.Fatal(settings)
	}
	theme := settings["custom_themes"].(map[string]any)["custom-2"].(map[string]any)
	if theme["base_theme"] != "graphite" || theme["colors"].(map[string]any)["bg"] != "#010203" || len(theme) != 3 {
		t.Fatal(theme)
	}
}

func TestScriptRejectsInvalidSettings(t *testing.T) {
	for _, raw := range []string{"broken", "[]", "null", `{"version":"2.0.0"}`} {
		if _, err := Script([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	first, err := Script([]byte(`{"color_theme":"sand"}`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Script([]byte(`{"color_theme":"sand","unrelated":{"changed":true}}`))
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("unrelated edits changed initial theme", err)
	}
}

func TestScriptIncludesOnlyActiveInstitutionSnapshots(t *testing.T) {
	raw := []byte(`{
		"color_theme": "custom-1",
		"institution_theme": {"id":"other-campus","name":"Other Campus","colors":{"bg":"#abcdef"},"brand_colors":{"brand":"#abcdef"}},
		"custom_themes": {
			"custom-1": {"name":"Custom","base_theme":"institution","colors":{"accent":"#123456"},
				"institution_theme":{"id":"custom-campus","name":"Custom Campus","colors":{"bg":"#010203"},
					"brand_colors":{"brand":"#111111"},"private_note":"omit"}},
			"custom-2": {"name":"Preset","base_theme":"sage","institution_theme":{"id":"stale-campus"}}
		}
	}`)
	script, err := Script(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(script, []byte(`"institution_theme":{"brand_colors":{"brand":"#111111"},"colors":{"bg":"#010203"},"id":"custom-campus","name":"Custom Campus"}`)) ||
		!bytes.Contains(script, []byte(`"colors":{"accent":"#123456"}`)) ||
		bytes.Contains(script, []byte("private_note")) || bytes.Contains(script, []byte("other-campus")) ||
		bytes.Contains(script, []byte("stale-campus")) {
		t.Fatalf("unexpected institution palette projection: %s", script)
	}
	institution, err := Script(bytes.Replace(raw, []byte(`"color_theme": "custom-1"`), []byte(`"color_theme": "institution"`), 1))
	if err != nil || !bytes.Contains(institution, []byte(`"institution_theme":{"brand_colors":{"brand":"#abcdef"},"colors":{"bg":"#abcdef"},"id":"other-campus","name":"Other Campus"}`)) {
		t.Fatalf("top-level brand palette projection failed: %s, %v", institution, err)
	}
}
