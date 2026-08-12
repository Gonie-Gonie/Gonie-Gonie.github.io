package sitebuild

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var presetColorThemes = []string{"sage", "ocean", "violet", "rose", "sand", "slate", "mint", "teal", "sky", "indigo", "amber", "graphite"}
var customColorSlots = []string{"custom-1", "custom-2", "custom-3"}
var customColorKeys = []string{
	"bg", "surface", "surface-muted", "surface-strong", "ink", "ink-soft", "ink-faint", "line", "line-strong",
	"accent", "accent-strong", "accent-soft", "focus", "danger", "on-accent", "on-danger", "on-ink",
	"warning", "warning-soft", "cv-bg", "danger-strong", "danger-soft", "danger-line", "disabled", "info", "info-soft",
}
var institutionBrandColorKeys = []string{
	"brand", "on-brand", "brand-secondary", "on-brand-secondary", "secondary-line",
	"topic-1", "on-topic-1", "topic-line-1",
	"topic-2", "on-topic-2", "topic-line-2",
	"topic-3", "on-topic-3", "topic-line-3",
	"topic-4", "on-topic-4", "topic-line-4",
}
var customHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var institutionThemeID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (v *validator) themeSettings(settings record) {
	selected := "sage"
	if has(settings, "color_theme") {
		selected = str(settings["color_theme"])
	}
	if selected != "institution" && !contains(presetColorThemes, selected) && !contains(customColorSlots, selected) {
		v.fail("settings.json", "color_theme must be a supported website color theme.")
	}
	if selected == "institution" || settings["institution_theme"] != nil {
		v.institutionTheme("settings.json institution_theme", settings["institution_theme"])
	}
	if !has(settings, "custom_themes") {
		return
	}
	themes := obj(settings["custom_themes"])
	if themes == nil {
		v.fail("settings.json", "custom_themes must be an object.")
		return
	}
	for slot, value := range themes {
		context := "settings.json custom_themes " + slot
		if !contains(customColorSlots, slot) {
			v.fail(context, "only custom-1, custom-2 and custom-3 are supported.")
			continue
		}
		theme := obj(value)
		if theme == nil {
			v.fail(context, "must be an object.")
			continue
		}
		name, ok := theme["name"].(string)
		if !ok || strings.TrimSpace(name) == "" || utf8.RuneCountInString(strings.TrimSpace(name)) > 80 || controls.MatchString(name) {
			v.fail(context, "name must be a nonempty string of at most 80 characters without control characters.")
		}
		base := str(theme["base_theme"])
		if base == "institution" {
			v.institutionTheme(context+" institution_theme", theme["institution_theme"])
		} else if !contains(presetColorThemes, base) {
			v.fail(context, "base_theme must be a preset theme or institution.")
		}
		if !has(theme, "colors") {
			continue
		}
		colors := obj(theme["colors"])
		if colors == nil {
			v.fail(context, "colors must be an object.")
			continue
		}
		for key, value := range colors {
			if !contains(customColorKeys, key) {
				v.fail(context, "unsupported colors key '%s'.", key)
			} else if !isString(value) || !customHexColor.MatchString(str(value)) {
				v.fail(context, "colors.%s must use the #RRGGBB format.", key)
			}
		}
	}
}

func (v *validator) institutionTheme(context string, value any) {
	theme := obj(value)
	if theme == nil {
		v.fail(context, "must be an object for an institution color theme.")
		return
	}
	id := str(theme["id"])
	if len(id) > 80 || !institutionThemeID.MatchString(id) {
		v.fail(context, "id must be a lowercase identifier of at most 80 characters.")
	}
	name, ok := theme["name"].(string)
	if !ok || strings.TrimSpace(name) == "" || utf8.RuneCountInString(strings.TrimSpace(name)) > 80 || controls.MatchString(name) {
		v.fail(context, "name must be a nonempty string of at most 80 characters without control characters.")
	}
	v.institutionPalette(context, "colors", theme["colors"], customColorKeys)
	if has(theme, "brand_colors") {
		v.institutionPalette(context, "brand_colors", theme["brand_colors"], institutionBrandColorKeys)
	}
}

func (v *validator) institutionPalette(context, field string, value any, keys []string) {
	colors := obj(value)
	if len(colors) != len(keys) {
		v.fail(context, "%s must contain all supported color keys.", field)
		return
	}
	for _, key := range keys {
		if !customHexColor.MatchString(str(colors[key])) {
			v.fail(context, "%s.%s must use the #RRGGBB format.", field, key)
		}
	}
}
