package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type CustomTheme struct {
	Name             string            `json:"name"`
	BaseTheme        string            `json:"base_theme"`
	InstitutionTheme *InstitutionTheme `json:"institution_theme,omitempty"`
	Colors           map[string]string `json:"colors,omitempty"`

	extraFields map[string]json.RawMessage
}

type InstitutionTheme struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Colors      map[string]string `json:"colors"`
	BrandColors map[string]string `json:"brand_colors,omitempty"`
}

var customThemeColorKeys = map[string]bool{
	"bg": true, "surface": true, "surface-muted": true, "surface-strong": true,
	"ink": true, "ink-soft": true, "ink-faint": true, "line": true, "line-strong": true,
	"accent": true, "accent-strong": true, "accent-soft": true, "focus": true, "danger": true,
	"on-accent": true, "on-danger": true, "on-ink": true, "warning": true, "warning-soft": true,
	"cv-bg": true, "danger-strong": true, "danger-soft": true, "danger-line": true,
	"disabled": true, "info": true, "info-soft": true,
}

var institutionBrandColorKeys = map[string]bool{
	"brand": true, "on-brand": true, "brand-secondary": true, "on-brand-secondary": true, "secondary-line": true,
	"topic-1": true, "on-topic-1": true, "topic-line-1": true,
	"topic-2": true, "on-topic-2": true, "topic-line-2": true,
	"topic-3": true, "on-topic-3": true, "topic-line-3": true,
	"topic-4": true, "on-topic-4": true, "topic-line-4": true,
}

func (document *SettingsDocument) UnmarshalJSON(raw []byte) error {
	type settingsJSON SettingsDocument
	var decoded settingsJSON
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	fields, err := decodeObject(raw)
	if err != nil {
		return err
	}
	if value, exists := fields["custom_themes"]; exists && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return fmt.Errorf("custom_themes는 JSON 객체여야 합니다")
	}
	for _, field := range []string{"hidden_web_pages", "hidden_web_sections"} {
		if value, exists := fields[field]; exists && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s는 JSON 배열이어야 합니다", field)
		}
	}
	*document = SettingsDocument(decoded)
	return nil
}

func (theme *CustomTheme) UnmarshalJSON(raw []byte) error {
	fields, err := decodeObject(raw)
	if err != nil {
		return fmt.Errorf("사용자 테마는 JSON 객체여야 합니다: %w", err)
	}
	for _, field := range []string{"name", "base_theme"} {
		if value, exists := fields[field]; exists {
			if _, err := decodeRequiredString(value, "사용자 테마 "+field); err != nil {
				return err
			}
		}
	}
	if value, exists := fields["colors"]; exists {
		colors, err := decodeObject(value)
		if err != nil {
			return fmt.Errorf("사용자 테마 colors는 JSON 객체여야 합니다: %w", err)
		}
		for key, value := range colors {
			if _, err := decodeRequiredString(value, "사용자 테마 colors."+key); err != nil {
				return err
			}
		}
	}
	type themeJSON CustomTheme
	var decoded struct {
		themeJSON
		Institution json.RawMessage `json:"institution_theme"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if decoded.BaseTheme == "institution" && len(decoded.Institution) > 0 {
		if err := json.Unmarshal(decoded.Institution, &decoded.InstitutionTheme); err != nil {
			return fmt.Errorf("사용자 테마 institution_theme: %w", err)
		}
	}
	*theme = CustomTheme(decoded.themeJSON)
	theme.extraFields = withoutKnownFields(fields, "name", "base_theme", "institution_theme", "colors")
	return nil
}

func (theme CustomTheme) MarshalJSON() ([]byte, error) {
	known := map[string]any{"name": theme.Name, "base_theme": theme.BaseTheme}
	if len(theme.Colors) > 0 {
		known["colors"] = theme.Colors
	}
	hasInstitution := theme.BaseTheme == "institution" && theme.InstitutionTheme != nil
	if hasInstitution {
		known["institution_theme"] = theme.InstitutionTheme
	}
	fields, err := mergeObjectFields(theme.extraFields, known)
	if err != nil {
		return nil, err
	}
	if !hasInstitution {
		delete(fields, "institution_theme")
	}
	return json.Marshal(fields)
}

func (theme *InstitutionTheme) UnmarshalJSON(raw []byte) error {
	fields, err := decodeObject(raw)
	if err != nil {
		return err
	}
	if value, exists := fields["brand_colors"]; exists && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return fmt.Errorf("institution_theme.brand_colors는 JSON 객체여야 합니다")
	}
	type institutionJSON InstitutionTheme
	var decoded institutionJSON
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*theme = InstitutionTheme(decoded)
	return nil
}

func isCustomThemeSlot(value string) bool {
	return value == "custom-1" || value == "custom-2" || value == "custom-3"
}

func isPresetColorTheme(value string) bool {
	switch value {
	case "sage", "ocean", "violet", "rose", "sand", "slate", "mint", "teal", "sky", "indigo", "amber", "graphite":
		return true
	}
	return false
}

func normaliseInstitutionTheme(input *InstitutionTheme, selected string) (*InstitutionTheme, error) {
	if input == nil {
		if selected == "institution" {
			return nil, fmt.Errorf("기관별 테마를 적용하려면 institution_theme에 기관을 선택해 주세요")
		}
		return nil, nil
	}
	name := strings.TrimSpace(input.Name)
	if len(input.ID) > 80 || !taxonomyIDPattern.MatchString(input.ID) {
		return nil, fmt.Errorf("institution_theme.id는 80자 이하의 영문 소문자·숫자·하이픈 형식이어야 합니다")
	}
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(input.Name, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("institution_theme.name은 제어문자 없는 80자 이하 문자열이어야 합니다")
	}
	colors, err := normaliseInstitutionPalette(input.Colors, customThemeColorKeys, "colors")
	if err != nil {
		return nil, err
	}
	var brandColors map[string]string
	if input.BrandColors != nil {
		brandColors, err = normaliseInstitutionPalette(input.BrandColors, institutionBrandColorKeys, "brand_colors")
		if err != nil {
			return nil, err
		}
	}
	return &InstitutionTheme{ID: input.ID, Name: name, Colors: colors, BrandColors: brandColors}, nil
}

func normaliseInstitutionPalette(input map[string]string, keys map[string]bool, field string) (map[string]string, error) {
	if len(input) != len(keys) {
		return nil, fmt.Errorf("institution_theme.%s에는 전체 색상 속성이 필요합니다", field)
	}
	colors := make(map[string]string, len(input))
	for key, value := range input {
		if !keys[key] || !taxonomyColorPattern.MatchString(value) {
			return nil, fmt.Errorf("institution_theme.%s에 올바르지 않은 색상 속성 %q가 있습니다", field, key)
		}
		colors[key] = strings.ToLower(value)
	}
	return colors, nil
}

func normaliseCustomThemes(input, current map[string]CustomTheme) (map[string]CustomTheme, error) {
	// Older clients omit the optional map; an explicit {} resets all slots.
	if input == nil {
		input = current
	}
	if input == nil {
		return nil, nil
	}
	result := make(map[string]CustomTheme, len(input))
	for slot, theme := range input {
		if !isCustomThemeSlot(slot) {
			return nil, fmt.Errorf("custom_themes 슬롯이 올바르지 않습니다: %s", slot)
		}
		if !utf8.ValidString(theme.Name) || strings.IndexFunc(theme.Name, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("%s 이름에는 제어문자를 사용할 수 없습니다", slot)
		}
		theme.Name = strings.TrimSpace(theme.Name)
		if theme.Name == "" || utf8.RuneCountInString(theme.Name) > 80 {
			return nil, fmt.Errorf("%s 이름은 비어 있지 않은 80자 이하 문자열이어야 합니다", slot)
		}
		switch {
		case theme.BaseTheme == "institution":
			institution, err := normaliseInstitutionTheme(theme.InstitutionTheme, theme.BaseTheme)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", slot, err)
			}
			theme.InstitutionTheme = institution
		case isPresetColorTheme(theme.BaseTheme):
			theme.InstitutionTheme = nil
		default:
			return nil, fmt.Errorf("%s base_theme에는 기본 색상 테마 또는 기관별 테마를 선택해 주세요", slot)
		}
		if theme.Colors != nil {
			colors := make(map[string]string, len(theme.Colors))
			for key, value := range theme.Colors {
				if !customThemeColorKeys[key] {
					return nil, fmt.Errorf("%s colors에 지원하지 않는 색상 속성이 있습니다: %s", slot, key)
				}
				if !taxonomyColorPattern.MatchString(value) {
					return nil, fmt.Errorf("%s colors.%s는 #RRGGBB 형식이어야 합니다", slot, key)
				}
				colors[key] = value
			}
			theme.Colors = colors
		}
		extras := cloneExtraFields(current[slot].extraFields)
		if extras == nil {
			extras = make(map[string]json.RawMessage)
		}
		for key, value := range theme.extraFields {
			extras[key] = cloneRawMessage(value)
		}
		delete(extras, "institution_theme")
		theme.extraFields = extras
		result[slot] = theme
	}
	return result, nil
}
