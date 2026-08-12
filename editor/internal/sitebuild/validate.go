package sitebuild

import (
	"encoding/json"
	"fmt"
	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/dataversion"
	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/profiledates"
	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/publicationdates"
	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/teaching"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type validator struct {
	root   string
	errors []string
}

func (v *validator) fail(context, format string, args ...any) {
	v.errors = append(v.errors, context+": "+fmt.Sprintf(format, args...))
}
func (v *validator) rows(value any, label string) []record {
	values, ok := value.([]any)
	if !ok {
		v.fail(label, "top-level value must be an array.")
		return nil
	}
	out := []record{}
	for i, x := range values {
		r := obj(x)
		if r == nil {
			v.fail(fmt.Sprintf("%s item %d", label, i+1), "must be an object.")
		} else {
			out = append(out, r)
		}
	}
	return out
}
func (v *validator) fields(value any, expected, optional []string, label string) []record {
	rows := v.rows(value, label)
	for i, r := range rows {
		context := fmt.Sprintf("%s item %d", label, i+1)
		missing, unexpected := []string{}, []string{}
		for _, key := range expected {
			if !has(r, key) {
				missing = append(missing, key)
			}
		}
		for key := range r {
			if !contains(expected, key) && !contains(optional, key) {
				unexpected = append(unexpected, key)
			}
		}
		sort.Strings(unexpected)
		if len(missing) > 0 {
			v.fail(context, "missing field(s): %s.", strings.Join(missing, ", "))
		}
		if len(unexpected) > 0 {
			v.fail(context, "unexpected field(s): %s.", strings.Join(unexpected, ", "))
		}
	}
	return rows
}
func (v *validator) ids(rows []record, label string, required bool) map[string]bool {
	ids, duplicates := map[string]bool{}, map[string]bool{}
	for i, r := range rows {
		if !required && !has(r, "id") {
			continue
		}
		if !validID(r["id"]) {
			v.fail(fmt.Sprintf("%s item %d", label, i+1), "id must be a JSON string matching ^[a-z0-9]+(?:-[a-z0-9]+)*$ exactly.")
			continue
		}
		s := str(r["id"])
		if ids[s] {
			duplicates[s] = true
		}
		ids[s] = true
	}
	if len(duplicates) > 0 {
		keys := []string{}
		for k := range duplicates {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		v.fail(label, "duplicate id(s): %s.", strings.Join(keys, ", "))
	}
	return ids
}
func (v *validator) visibility(r record, context string) {
	if has(r, "visible_in_CV") {
		if _, ok := r["visible_in_CV"].(bool); !ok {
			v.fail(context, "visible_in_CV must be a boolean when present.")
		}
	}
}

func (v *validator) softwareLinks(value any, context string) {
	links, ok := value.([]any)
	if !ok {
		v.fail(context, "links must be a list.")
		return
	}
	for index, value := range links {
		label := fmt.Sprintf("%s link %d", context, index+1)
		address, bareURL := value.(string)
		if !bareURL {
			link := obj(value)
			if link == nil {
				v.fail(label, "must be a URL string or an object with a url field.")
				continue
			}
			address = str(link["url"])
			// A shared label is the canonical field. Older data may still contain
			// localized labels until the editor migrates the link when saving.
			for _, field := range []string{"label", "label_en", "label_ko"} {
				if value, present := link[field]; present && !isString(value) {
					v.fail(label, "%s must be a string.", field)
				}
			}
		}
		address = strings.TrimSpace(address)
		parsed, err := url.Parse(address)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || len(address) > 4096 || strings.IndexFunc(address, unicode.IsControl) >= 0 {
			v.fail(label, "must contain a valid http(s) URL.")
		}
	}
}

func (v *validator) stringFields(r record, fields []string, context string) {
	for _, key := range fields {
		if !isString(r[key]) {
			v.fail(context, "%s must be a string.", key)
		}
	}
}
func (v *validator) localizedPair(r record, a, b, context string) {
	if !(isString(r[a]) && strings.TrimSpace(str(r[a])) != "") && !(isString(r[b]) && strings.TrimSpace(str(r[b])) != "") {
		v.fail(context, "at least one localized value is required for %s/%s.", a, b)
	}
}
func stringList(value any) bool {
	values, ok := value.([]any)
	if !ok {
		return false
	}
	for _, x := range values {
		if !isString(x) || strings.TrimSpace(str(x)) == "" {
			return false
		}
	}
	return true
}
func (v *validator) personNotes(r record, context string) {
	fields := [2]string{"notes_en", "notes_ko"}
	var notes [2][]any
	for language, field := range fields {
		values, ok := r[field].([]any)
		if !ok || len(values) > 100 {
			v.fail(context, "%s must be an array of at most 100 strings.", field)
			return
		}
		notes[language] = values
	}
	for index := range max(len(notes[0]), len(notes[1])) {
		hasText := false
		for language, values := range notes {
			if index >= len(values) {
				continue
			}
			note, ok := values[index].(string)
			trimmed := strings.TrimSpace(note)
			if !ok || (note != "" && trimmed == "") {
				v.fail(context, "%s item %d must be a string with text or an empty string.", fields[language], index+1)
			}
			hasText = hasText || trimmed != ""
		}
		if !hasText {
			v.fail(context, "note %d must have text in notes_en or notes_ko.", index+1)
		}
	}
}
func (v *validator) notes(r record, context string) {
	for _, field := range []string{"summary", "summary_en", "summary_ko"} {
		if has(r, field) {
			v.fail(context, "use notes_en and notes_kr instead of summary.")
			break
		}
	}
	fields := [2]string{"notes_en", "notes_kr"}
	var notes [2][]any
	for language, field := range fields {
		values, ok := r[field].([]any)
		if !ok || len(values) == 0 || len(values) > 100 {
			v.fail(context, "%s must be an array of 1 to 100 strings.", field)
			return
		}
		notes[language] = values
	}
	for index := range max(len(notes[0]), len(notes[1])) {
		hasDescription := false
		for language, values := range notes {
			if index >= len(values) {
				continue
			}
			description, ok := values[index].(string)
			trimmed := strings.TrimSpace(description)
			if !ok || (description != "" && trimmed == "") {
				v.fail(context, "%s item %d must be a string with text or an empty string.", fields[language], index+1)
			}
			hasDescription = hasDescription || trimmed != ""
		}
		if !hasDescription {
			v.fail(context, "description %d must have text in notes_en or notes_kr.", index+1)
		}
	}
}
func sectionSet(visible, hidden any, supported []string) bool {
	a, aok := visible.([]any)
	b, bok := hidden.([]any)
	if !aok || !bok || len(a)+len(b) != len(supported) {
		return false
	}
	seen := map[string]bool{}
	for _, x := range append(append([]any{}, a...), b...) {
		s, ok := x.(string)
		if !ok || !contains(supported, s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	return true
}
func (v *validator) sectionSettings(settings record, visible, hidden string, supported []string, legacy bool) {
	if legacy && settings[visible] == nil && settings[hidden] == nil {
		return
	}
	if value, exists := settings[hidden]; exists && value == nil && sectionSet(settings[visible], []any{}, supported) {
		settings[hidden] = []any{}
		return
	}
	if !sectionSet(settings[visible], settings[hidden], supported) {
		v.fail("settings.json", "%s and %s must together contain each supported section exactly once: %s.", visible, hidden, strings.Join(supported, ", "))
	}
}

func (v *validator) mainPageSectionOrder(settings record) {
	const field = "main_page_section_order"
	if settings[field] == nil {
		return
	}
	order, ok := settings[field].([]any)
	if !ok || !sectionSet(order, []any{}, mainSections) {
		v.fail("settings.json", "%s must contain each supported profile section exactly once.", field)
		return
	}
	visible, hidden := array(settings["main_page_sections"]), array(settings["hidden_main_page_sections"])
	hiddenSet := map[string]bool{}
	for _, section := range hidden {
		if id, ok := section.(string); ok {
			hiddenSet[id] = true
		}
	}
	visibleIndex, hiddenIndex := 0, 0
	for _, section := range order {
		id := section.(string) // The validated section set contains only string IDs.
		if hiddenSet[id] {
			if hiddenIndex >= len(hidden) || hidden[hiddenIndex] != id {
				v.fail("settings.json", "%s must agree with the visible and hidden profile section lists.", field)
				return
			}
			hiddenIndex++
		} else {
			if visibleIndex >= len(visible) || visible[visibleIndex] != id {
				v.fail("settings.json", "%s must agree with the visible and hidden profile section lists.", field)
				return
			}
			visibleIndex++
		}
	}
}

func (v *validator) webVisibilitySettings(settings record) {
	v.hiddenWebIDs(settings, "hidden_web_pages", "page", []string{"publications", "projects", "software", "board"})
	v.hiddenWebIDs(settings, "hidden_web_sections", "section", []string{"publication_timeline", "publication_collaborators", "project_timeline"})
}

func (v *validator) hiddenWebIDs(settings record, field, label string, supported []string) {
	if !has(settings, field) {
		settings[field] = []any{}
		return
	}
	ids, ok := settings[field].([]any)
	if !ok {
		v.fail("settings.json", "%s must be an array of supported Web %s IDs.", field, label)
		return
	}
	seen := map[string]bool{}
	for _, value := range ids {
		id, ok := value.(string)
		if !ok || !contains(supported, id) || seen[id] {
			v.fail("settings.json", "%s must contain unique supported Web %s IDs: %s.", field, label, strings.Join(supported, ", "))
			return
		}
		seen[id] = true
	}
}
func (v *validator) normalizeTopics(settings record) {
	if !has(settings, "topics") {
		merged := []any{}
		positions := map[string]int{}
		for _, key := range []string{"project_themes", "publication_topics"} {
			rows := v.rows(settings[key], "settings.json "+key)
			v.ids(rows, "settings.json "+key, true)
			for _, r := range rows {
				identifier, ok := r["id"].(string)
				if !ok {
					continue
				}
				if position, found := positions[identifier]; found {
					current := obj(merged[position])
					next := copyRecord(r)
					for k, x := range current {
						next[k] = x
					}
					if !pyBool(current["color"]) && pyBool(r["color"]) {
						next["color"] = r["color"]
					}
					merged[position] = next
				} else {
					positions[identifier] = len(merged)
					merged = append(merged, copyRecord(r))
				}
			}
		}
		settings["topics"] = merged
		fallback := record{}
		for _, key := range []string{"publication_topic_fallback", "project_theme_fallback"} {
			if pyBool(settings[key]) && obj(settings[key]) == nil {
				v.fail("settings.json", "%s must be an object.", key)
			}
			for k, x := range obj(settings[key]) {
				fallback[k] = x
			}
		}
		settings["topic_fallback"] = fallback
	}
	for _, key := range []string{"project_themes", "publication_topics", "project_theme_fallback", "publication_topic_fallback"} {
		delete(settings, key)
	}
}
func normalizeMainSections(settings record) {
	version, ok := integer(settings["schema_version"])
	legacyMainSections := []string{"experience", "education", "scholarships", "certifications", "awards", "teaching", "skills"}
	if ok && version <= 5 && sectionSet(settings["main_page_sections"], settings["hidden_main_page_sections"], legacyMainSections) {
		settings["hidden_main_page_sections"] = append(array(settings["hidden_main_page_sections"]), "academic_activities")
	}
	if !ok || version > 8 {
		return
	}
	for _, partition := range []struct {
		visible, hidden string
		supported       []string
	}{
		{"main_page_sections", "hidden_main_page_sections", mainSections},
		{"cv_sections", "hidden_cv_sections", cvSections},
	} {
		previous := []string{}
		for _, section := range partition.supported {
			if section != "patents" {
				previous = append(previous, section)
			}
		}
		if version <= 4 && partition.visible == "cv_sections" && settings[partition.visible] == nil && settings[partition.hidden] == nil {
			visible := []any{}
			for _, section := range previous {
				visible = append(visible, section)
			}
			settings[partition.visible], settings[partition.hidden] = visible, []any{}
		}
		if sectionSet(settings[partition.visible], settings[partition.hidden], previous) {
			settings[partition.hidden] = append(array(settings[partition.hidden]), "patents")
		}
	}
}

func (v *validator) patent(item record, context string) {
	for _, field := range patentStringFields {
		if has(item, field) && !isString(item[field]) {
			v.fail(context, "%s must be a string.", field)
		}
	}
	v.localizedPair(item, "title_en", "title_ko", context)
	if !contains(patentTypes, str(item["type"])) {
		v.fail(context, "type must be one of %s.", strings.Join(patentTypes, ", "))
	}
	if strings.TrimSpace(str(item["application_number"])) == "" && strings.TrimSpace(str(item["publication_number"])) == "" && strings.TrimSpace(str(item["registration_number"])) == "" {
		v.fail(context, "at least one application_number, publication_number or registration_number is required.")
	}
	if !has(item, "inventor_ids") {
		item["inventor_ids"] = []any{}
	}
	refs, ok := item["inventor_ids"].([]any)
	if !ok {
		v.fail(context, "inventor_ids must be an array of canonical people IDs.")
	}
	seen := map[string]bool{}
	for index, reference := range refs {
		if !validID(reference) {
			v.fail(context, "inventor_ids reference at position %d must be a canonical ID string.", index+1)
			continue
		}
		id := str(reference)
		if seen[id] {
			v.fail(context, "duplicate inventor_ids reference '%s' at position %d.", id, index+1)
		}
		seen[id] = true
	}
	for _, field := range []string{"application_date", "publication_date", "registration_date"} {
		if date := str(item[field]); date != "" && !validDate(date, false) {
			v.fail(context, "%s must be blank or a valid YYYY-MM-DD date.", field)
		}
	}
	applicationDate := str(item["application_date"])
	for _, field := range []string{"publication_date", "registration_date"} {
		if date := str(item[field]); applicationDate != "" && date != "" && applicationDate > date {
			v.fail(context, "%s cannot be earlier than application_date.", field)
		}
	}
	if link := str(item["url"]); link != "" {
		if !validPatentURL(link) {
			v.fail(context, "url must be an http(s) URL.")
		}
	}
}

func validPatentURL(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > 4096 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || (strings.ToLower(parsed.Scheme) != "http" && strings.ToLower(parsed.Scheme) != "https") || parsed.Hostname() == "" {
		return false
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 0 || number > 65535 {
			return false
		}
	}
	return true
}

func httpURL(s string) bool {
	// Match urlsplit(...).hostname validation: neither a numeric port nor
	// percent-escaped path is required by the existing schema.
	s = strings.TrimLeft(s, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f ")
	s = strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(s)
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok || !contains([]string{"http", "https"}, strings.ToLower(scheme)) {
		return false
	}
	netloc := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '?' || r == '#' })
	authority := rest
	if n := strings.IndexAny(rest, "/?#"); n >= 0 {
		authority = rest[:n]
	}
	if len(netloc) == 0 || authority == "" {
		return false
	}
	check := strings.NewReplacer("@", "", ":", "", "#", "", "?", "").Replace(authority)
	normalized := norm.NFKC.String(check)
	if normalized != check && strings.ContainsAny(normalized, "/?#@:") {
		return false
	}
	if i := strings.LastIndex(authority, "@"); i >= 0 {
		authority = authority[i+1:]
	}
	if strings.ContainsAny(authority, "[]") {
		if !strings.HasPrefix(authority, "[") {
			return false
		}
		end := strings.IndexByte(authority, ']')
		if end < 0 || strings.Contains(authority[end+1:], "]") {
			return false
		}
		host := authority[1:end]
		if strings.HasPrefix(host, "v") {
			return regexp.MustCompile(`^v[0-9A-Fa-f]+\..+$`).MatchString(host)
		}
		return strings.Contains(host, ":") && net.ParseIP(strings.SplitN(host, "%", 2)[0]) != nil
	}
	host := strings.SplitN(authority, ":", 2)[0]
	return host != ""
}

var issnPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{3}[0-9Xx]$`)
var hangulPattern = regexp.MustCompile(`[\x{1100}-\x{11ff}\x{3130}-\x{318f}\x{a960}-\x{a97f}\x{ac00}-\x{d7ff}]`)

func (v *validator) catalogs(settings record) {
	for _, kind := range []string{"journals", "conferences"} {
		value := settings[kind]
		if !has(settings, kind) {
			value = []any{}
		}
		items, ok := value.([]any)
		if !ok || len(items) > 1000 {
			v.fail("settings.json", "%s must be an array of at most 1000 items.", kind)
			continue
		}
		seen := map[string]bool{}
		fields := []string{"id", "name_en", "name_ko", "url", "abbreviation"}
		if kind == "journals" {
			fields = append(fields, "publisher_en", "publisher_ko", "issn")
		} else {
			fields = append(fields, "start_date", "end_date", "location_en", "location_ko", "proceedings_publisher_en", "proceedings_publisher_ko", "proceedings_title_en", "proceedings_title_ko", "proceedings_volume", "proceedings_issue", "proceedings_series_en", "proceedings_series_ko", "proceedings_series_volume", "proceedings_date", "proceedings_issn")
		}
		for i, x := range items {
			context := fmt.Sprintf("settings.json %s item %d", kind, i+1)
			raw := obj(x)
			if raw == nil {
				v.fail(context, "must be an object.")
				continue
			}
			r := copyRecord(raw)
			for _, base := range []string{"name", "publisher", "location", "proceedings_publisher", "proceedings_title", "proceedings_series"} {
				if has(r, base) && !has(r, base+"_en") && !has(r, base+"_ko") {
					if !isString(r[base]) {
						v.fail(context, "%s must be a string.", base)
						continue
					}
					lang := "_en"
					if hangulPattern.MatchString(str(r[base])) {
						lang = "_ko"
					}
					r[base+lang] = r[base]
				}
			}
			identifier := str(r["id"])
			if !validCatalogID(kind, r["id"]) {
				v.fail(context, "id must use valid %s ID characters.", kind)
			} else if seen[identifier] {
				v.fail(context, "duplicate id '%s'.", identifier)
			} else {
				seen[identifier] = true
			}
			v.localizedPair(r, "name_en", "name_ko", context)
			for _, field := range fields {
				value := ""
				if has(r, field) {
					if !isString(r[field]) {
						v.fail(context, "%s must be a string.", field)
						continue
					}
					value = str(r[field])
				}
				value = strings.TrimSpace(value)
				if field == "abbreviation" {
					value = strings.ToLower(value)
					if value != "" && (len(value) > 30 || !validID(value)) {
						v.fail(context, "abbreviation must be blank or a canonical ID up to 30 characters.")
					}
					if has(raw, field) {
						raw[field] = value
					}
					continue
				}
				maximum := 500
				if field == "url" {
					maximum = 4096
				}
				if utf8.RuneCountInString(value) > maximum || controls.MatchString(value) {
					v.fail(context, "%s must be a string of at most %d characters without control characters.", field, maximum)
					continue
				}
				if strings.HasSuffix(field, "issn") && value != "" && !issnPattern.MatchString(value) {
					v.fail(context, "%s must use the 1234-567X format.", field)
				}
				if field == "proceedings_date" {
					normalized, err := publicationdates.NormalizeProceedingsDate(value)
					if err != nil {
						v.fail(context, "%v", err)
						continue
					}
					value = normalized
					if has(raw, field) {
						raw[field] = normalized
					}
				}
				if strings.HasSuffix(field, "date") && value != "" && !validDate(value, false) {
					v.fail(context, "%s must be a valid date.", field)
				}
				if field == "url" && value != "" && !httpURL(value) {
					v.fail(context, "url must be an http(s) URL.")
				}
			}
			start, sok := r["start_date"].(string)
			end, eok := r["end_date"].(string)
			if !has(r, "start_date") {
				sok = true
			}
			if !has(r, "end_date") {
				eok = true
			}
			if sok && eok && end != "" && (start == "" || start > end) {
				v.fail(context, "start_date is required with end_date and cannot be later.")
			}
			indexing := r["indexing"]
			if !has(r, "indexing") {
				indexing = []any{}
			}
			values, ok := indexing.([]any)
			valid := ok && len(values) <= 1
			for _, value := range values {
				if !isString(value) || !contains([]string{"SCIE", "SCOPUS", "KCI"}, str(value)) {
					valid = false
				}
			}
			if !valid {
				v.fail(context, "indexing must be an array with at most one of SCIE, SCOPUS or KCI.")
			}
		}
	}
}
func (v *validator) references(rows []record, field string, valid map[string]bool, label string) {
	for i, r := range rows {
		name := text(r["id"])
		if name == "" {
			name = fmt.Sprintf("item %d", i+1)
		}
		context := label + " '" + name + "'"
		refs, ok := r[field].([]any)
		if !ok || len(refs) == 0 {
			v.fail(context, "%s must be a non-empty array of canonical ID strings.", field)
			continue
		}
		seen := map[string]bool{}
		for j, x := range refs {
			if !validID(x) {
				v.fail(context, "%s reference at position %d must be a canonical ID string.", field, j+1)
				continue
			}
			s := str(x)
			if seen[s] {
				v.fail(context, "duplicate %s reference '%s' at position %d.", field, s, j+1)
			}
			seen[s] = true
			if !valid[s] {
				v.fail(context, "unknown %s reference '%s'.", field, s)
			}
		}
	}
}

func (v *validator) optionalReference(r record, field string, valid map[string]bool, context string) {
	value, exists := r[field]
	if !exists || value == "" {
		return
	}
	if !validID(value) {
		v.fail(context, "%s must be empty or a canonical ID string.", field)
	} else if !valid[str(value)] {
		v.fail(context, "unknown %s reference '%s'.", field, str(value))
	}
}

var invalidPDF = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f\x7f]`)

func (v *validator) document(r record, context string) {
	if !has(r, "pdf") {
		return
	}
	name, ok := r["pdf"].(string)
	if !ok {
		v.fail(context, "pdf must be a filename string.")
		return
	}
	if name == "" {
		return
	}
	if strings.TrimSpace(name) != name || len(name) > 240 || invalidPDF.MatchString(name) || !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		v.fail(context, "pdf must be a PDF filename in data/document.")
		return
	}
	directory, e := filepath.EvalSymlinks(filepath.Join(v.root, "data", "document"))
	if e != nil {
		v.fail(context, "missing PDF 'data/document/%s'.", name)
		return
	}
	target := filepath.Join(directory, name)
	info, e := os.Lstat(target)
	if e != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		v.fail(context, "missing PDF 'data/document/%s'.", name)
		return
	}
	resolved, e := filepath.EvalSymlinks(target)
	if e != nil || filepath.Clean(filepath.Dir(resolved)) != filepath.Clean(directory) {
		v.fail(context, "missing PDF 'data/document/%s'.", name)
		return
	}
	f, e := os.Open(target)
	if e != nil {
		v.fail(context, "cannot read PDF '%s'.", name)
		return
	}
	defer f.Close()
	header := make([]byte, 5)
	n, e := f.Read(header)
	if e != nil || n != 5 || string(header) != "%PDF-" {
		v.fail(context, "'%s' is not a PDF file.", name)
	}
}
func (v *validator) education(r record, context string) {
	if has(r, "id") {
		v.localizedPair(r, "thesis_en", "thesis_ko", context)
	}
	if has(r, "gpa") {
		gpa := obj(r["gpa"])
		if gpa == nil {
			v.fail(context, "gpa must be an object containing value and max.")
		} else {
			value, vok := number(gpa["value"])
			maximum, mok := number(gpa["max"])
			if !vok || !mok {
				v.fail(context, "gpa.value and gpa.max must be finite numbers.")
			} else if maximum.Sign() <= 0 || value.Sign() < 0 || value.Cmp(maximum) > 0 {
				v.fail(context, "GPA requires 0 <= value <= max and max > 0.")
			}
		}
	}
	if has(r, "thesis_url") {
		value, ok := r["thesis_url"].(string)
		if !ok || (value != "" && (!strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") || regexp.MustCompile(`[\x00-\x1f\x7f]`).MatchString(value) || len(value) > 4096 || !httpURL(value))) {
			v.fail(context, "thesis_url must be an http(s) URL or an empty string.")
		}
	}
}
func (v *validator) scholarships(value any) {
	for i, r := range v.rows(value, "profile.json scholarships") {
		context := fmt.Sprintf("profile.json: scholarships[%d]", i+1)
		v.visibility(r, context)
		if has(r, "details") {
			v.fail(context, "details is obsolete; use amount instead.")
		}
		amount := obj(r["amount"])
		if amount == nil {
			v.fail(context, "amount must be an object.")
			continue
		}
		n, ok := number(amount["value"])
		if !ok || n.Sign() <= 0 {
			v.fail(context, "amount.value must be a positive finite number.")
		}
		currency, ok := amount["currency"].(string)
		if !ok || !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(currency) {
			v.fail(context, "amount.currency must be a three-letter uppercase code.")
		}
	}
}
func (v *validator) activities(value any) {
	root := obj(value)
	if root == nil {
		v.fail("academic_activities.json", "top-level value must be an object.")
		return
	}
	encoded, _ := json.Marshal(root)
	if _, _, err := dataversion.Object(encoded, "academic_activities.json"); err != nil {
		v.fail("academic_activities.json", "%v", err)
	}
	for _, category := range activityOrder {
		if !has(root, category) {
			v.fail("academic_activities.json", "missing field: %s.", category)
		}
		for i, r := range v.rows(root[category], "academic_activities.json "+category) {
			context := fmt.Sprintf("academic_activities.json %s item %d", category, i+1)
			v.visibility(r, context)
			for _, field := range activityFields[category] {
				if !has(r, field) {
					v.fail(context, "missing field: %s.", field)
				}
				if field != "completed_dates" && !isString(r[field]) {
					v.fail(context, "%s must be a string.", field)
				}
			}
			pairs := [][2]string{}
			switch category {
			case "reviews":
				pairs = append(pairs, [2]string{"journal_en", "journal_ko"})
				dates, ok := r["completed_dates"].([]any)
				if !ok || len(dates) == 0 {
					v.fail(context, "completed_dates must be a non-empty array.")
				}
				seen := map[string]bool{}
				for _, x := range dates {
					if !isString(x) || !validDate(str(x), false) {
						v.fail(context, "completed_dates must contain valid YYYY-MM-DD dates.")
					}
					if isString(x) {
						s := str(x)
						if seen[s] {
							v.fail(context, "completed_dates must not contain duplicate date '%s'.", s)
						}
						seen[s] = true
					}
				}
			case "invited_talks":
				pairs = append(pairs, [2]string{"event_en", "event_ko"}, [2]string{"topic_en", "topic_ko"})
				for _, field := range []string{"city_en", "city_ko", "country_en", "country_ko"} {
					if value, exists := r[field]; exists {
						location, ok := value.(string)
						if !ok || utf8.RuneCountInString(location) > 2_000 || controls.MatchString(location) || strings.ContainsAny(location, "\u2028\u2029") {
							v.fail(context, "%s must be a single-line string of at most 2000 characters without control characters.", field)
						}
					}
				}
				if !isString(r["date"]) || !validDate(str(r["date"]), false) {
					v.fail(context, "date must be a valid YYYY-MM-DD date.")
				}
			default:
				base := "journal"
				if category == "conference_service" {
					base = "conference"
				}
				if category == "professional_service" {
					base = "organization"
				}
				pairs = append(pairs, [2]string{base + "_en", base + "_ko"}, [2]string{"role_en", "role_ko"})
				for _, field := range []string{"start_date", "end_date"} {
					s, ok := r[field].(string)
					if field == "end_date" && ok && s == "" {
						continue
					}
					if !ok || !validDate(s, false) {
						v.fail(context, "%s must be a valid YYYY-MM-DD date (end_date may be blank).", field)
					}
				}
				if validDate(str(r["start_date"]), false) && validDate(str(r["end_date"]), false) && str(r["start_date"]) > str(r["end_date"]) {
					v.fail(context, "start_date must not be later than end_date.")
				}
			}
			for _, pair := range pairs {
				v.localizedPair(r, pair[0], pair[1], context)
			}
		}
	}
}

func boardDate(s string) (string, bool) {
	if !regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}$`).MatchString(s) {
		return "", false
	}
	var year, month, day int
	if _, e := fmt.Sscanf(s, "%d-%d-%d", &year, &month, &day); e != nil {
		return "", false
	}
	canonical := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	return canonical, validDate(canonical, false)
}

func validateData(root string, data record) []string {
	v := &validator{root: root}
	settings := obj(data["settings"])
	profile := obj(data["profile"])
	if settings == nil {
		v.fail("settings.json", "top-level value must be an object.")
		return v.errors
	}
	if profile == nil {
		v.fail("profile.json", "top-level value must be an object.")
		return v.errors
	}
	for name, document := range map[string]record{"settings": settings, "profile": profile} {
		encoded, _ := json.Marshal(document)
		if _, _, err := dataversion.Object(encoded, name+".json"); err != nil {
			v.fail(name+".json", "%v", err)
		}
	}
	if !has(profile, "patents") {
		profile["patents"] = []any{}
	}
	v.normalizeTopics(settings)
	v.catalogs(settings)
	v.themeSettings(settings)
	if has(settings, "cv_template") && !contains([]string{"original", "academic", "institutional", "ledger"}, str(settings["cv_template"])) {
		v.fail("settings.json", "cv_template must be original, academic, institutional, or ledger.")
	}
	if has(settings, "cv_color_mode") && !contains([]string{"color", "monotone"}, str(settings["cv_color_mode"])) {
		v.fail("settings.json", "cv_color_mode must be color or monotone.")
	}
	v.webVisibilitySettings(settings)
	people := v.rows(data["people"], "people.json")
	projects := v.rows(data["projects"], "projects.json")
	software := v.rows(data["software"], "software.json")
	board := v.rows(data["board"], "board.json")
	publications := v.fields(data["publications"], publicationFields, []string{"id", "visible_in_CV", "journal_id", "conference_id", "volume", "issue", "pages", "elocator", "online_date", "issue_date", "award_id", "note", "note_en", "note_ko"}, "publications.json")
	awards := v.fields(data["awards"], awardFields, []string{"visible_in_CV", "pdf", "publication_id", "thesis_id", "id"}, "awards.json")
	education := v.rows(profile["education"], "profile.json education")
	normalizeMainSections(settings)
	v.sectionSettings(settings, "main_page_sections", "hidden_main_page_sections", mainSections, false)
	v.mainPageSectionOrder(settings)
	version, versionOK := integer(settings["schema_version"])
	v.sectionSettings(settings, "cv_sections", "hidden_cv_sections", cvSections, versionOK && version <= 4)
	v.ids(software, "software.json", true)
	peopleIDs := v.ids(people, "people.json", true)
	awardIDs := v.ids(awards, "awards.json", false)
	publicationIDs := v.ids(publications, "publications.json", false)
	thesisIDs := v.ids(education, "profile.json education", false)
	v.references(publications, "author_ids", peopleIDs, "publications.json")
	v.activities(data["academic_activities"])
	for i, r := range awards {
		context := fmt.Sprintf("awards.json item %d", i+1)
		v.optionalReference(r, "publication_id", publicationIDs, context)
		v.optionalReference(r, "thesis_id", thesisIDs, context)
		if str(r["publication_id"]) != "" && str(r["thesis_id"]) != "" {
			v.fail(context, "publication_id and thesis_id cannot both be set.")
		}
		v.document(r, context)
		v.visibility(r, context)
		v.stringFields(r, awardFields, context)
		if isString(r["date"]) && !validDate(str(r["date"]), false) {
			v.fail(context, "date must be a valid YYYY-MM-DD date.")
		}
		v.localizedPair(r, "title_en", "title_ko", context)
		v.localizedPair(r, "organization_en", "organization_ko", context)
	}
	for i, r := range software {
		context := fmt.Sprintf("software.json item %d", i+1)
		v.visibility(r, context)
		if !contains([]string{"release", "preview", "development", "discontinued"}, str(r["stage"])) {
			v.fail(context, "stage must be release, preview, development, or discontinued.")
		}
		v.notes(r, context)
		v.softwareLinks(r["links"], context)
	}
	for i, r := range board {
		context := fmt.Sprintf("board.json item %d", i+1)
		if has(r, "date") {
			v.fail(context, "use start_date and end_date instead of date.")
		}
		start, end := text(r["start_date"]), text(r["end_date"])
		parsedStart, startOK := boardDate(start)
		parsedEnd, endOK := boardDate(end)
		if !startOK {
			v.fail(context, "start_date must use YYYY-MM-DD.")
		}
		if end != "" && !endOK {
			v.fail(context, "end_date must be blank or use YYYY-MM-DD.")
		}
		if startOK && endOK && parsedStart > parsedEnd {
			v.fail(context, "start_date must not be later than end_date.")
		}
		v.stringFields(r, []string{"content_en", "content_ko"}, context)
	}
	selfCount := 0
	for _, r := range people {
		if b, ok := r["is_self"].(bool); ok && b {
			selfCount++
		}
		context := "people.json '" + text(r["id"]) + "'"
		if localized(r, "name", "en") == "" {
			v.fail(context, "a localized name is required.")
		}
		v.personNotes(r, context)
	}
	if selfCount != 1 {
		v.fail("people.json", "exactly one person must have is_self set to true.")
	}
	topics := v.rows(settings["topics"], "settings.json topics")
	topicIDs := v.ids(topics, "settings.json topics", true)
	for _, r := range topics {
		context := "settings.json topic '" + text(r["id"]) + "'"
		if has(r, "color") && (!isString(r["color"]) || !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(str(r["color"]))) {
			v.fail(context, "color must use #RRGGBB when present.")
		}
		for _, lang := range []string{"en", "ko"} {
			if !isString(r["label_"+lang]) || text(r["label_"+lang]) == "" {
				v.fail(context, "label_%s is required.", lang)
			}
		}
	}
	for _, lang := range []string{"en", "ko"} {
		seen := map[string]bool{}
		duplicate := false
		for _, r := range topics {
			label := cases.Fold().String(text(r["label_"+lang]))
			if label != "" && seen[label] {
				duplicate = true
			}
			seen[label] = true
		}
		if duplicate {
			v.fail("settings.json topics", "duplicate label_%s value(s).", lang)
		}
	}
	fallback := obj(settings["topic_fallback"])
	if !has(settings, "topic_fallback") {
		fallback = record{}
	}
	if fallback == nil {
		v.fail("settings.json", "topic_fallback must be an object.")
	} else {
		for _, lang := range []string{"en", "ko"} {
			if !isString(fallback["label_"+lang]) || text(fallback["label_"+lang]) == "" {
				v.fail("settings.json", "topic_fallback.label_%s is required.", lang)
			}
		}
	}
	for i, r := range projects {
		context := fmt.Sprintf("projects.json item %d", i+1)
		v.visibility(r, context)
		if has(r, "id") {
			v.fail(context, "id is not used.")
		}
		if has(r, "period") {
			v.fail(context, "use start_date and end_date instead of period.")
		}
		v.notes(r, context)
		media := r["media"]
		if has(r, "media") {
			for j, m := range v.rows(media, context+" media") {
				mc := fmt.Sprintf("%s media %d", context, j+1)
				if has(m, "caption_kr") || has(m, "caption-en") {
					v.fail(mc, "use caption_en and caption_ko.")
				}
				if (text(m["caption_en"]) != "") != (text(m["caption_ko"]) != "") {
					v.fail(mc, "caption_en and caption_ko must both be filled or both be blank.")
				}
			}
		}
		for _, field := range []string{"start_date", "end_date"} {
			if !validDate(text(r[field]), false) {
				v.fail(context, "%s must use valid YYYY-MM-DD.", field)
			}
		}
		if validDate(text(r["start_date"]), false) && validDate(text(r["end_date"]), false) && text(r["start_date"]) > text(r["end_date"]) {
			v.fail(context, "start_date must not be later than end_date.")
		}
		if !validID(r["theme"]) {
			v.fail(context, "theme must be a canonical ID string.")
		} else if !topicIDs[str(r["theme"])] {
			v.fail(context, "unknown theme reference '%s'.", str(r["theme"]))
		}
	}
	catalogs := map[string]map[string]bool{}
	for _, kind := range []string{"journals", "conferences"} {
		catalogs[kind] = map[string]bool{}
		for _, x := range array(settings[kind]) {
			r := obj(x)
			if isString(r["id"]) {
				catalogs[kind][str(r["id"])] = true
			}
		}
	}
	for i, r := range publications {
		context := fmt.Sprintf("publications.json item %d", i+1)
		v.visibility(r, context)
		for _, field := range []string{"venue", "venue_en", "venue_kr"} {
			if has(r, field) {
				v.fail(context, "use journal_id / conference_id and bibliography fields instead of a manual venue.")
				break
			}
		}
		for _, field := range []string{"volume", "issue", "pages", "elocator", "online_date", "issue_date"} {
			value := ""
			if has(r, field) {
				if !isString(r[field]) {
					v.fail(context, "%s must be a string of at most 500 characters without control characters.", field)
					continue
				}
				value = str(r[field])
			}
			if utf8.RuneCountInString(value) > 500 || controls.MatchString(value) {
				v.fail(context, "%s must be a string of at most 500 characters without control characters.", field)
				continue
			}
			if value != "" && (field == "online_date" || field == "issue_date") && !validDate(value, true) {
				v.fail(context, "%s must be a valid YYYY, YYYY-MM or YYYY-MM-DD date.", field)
			}
		}
		for _, spec := range [][3]string{{"journal_id", "journals", "-journal"}, {"conference_id", "conferences", "-conference"}} {
			field, kind, suffix := spec[0], spec[1], spec[2]
			reference := r[field]
			if !has(r, field) {
				reference = ""
			}
			if !isString(reference) || (str(reference) != "" && !validCatalogID(kind, reference)) {
				v.fail(context, "%s must be empty or a valid %s ID string.", field, kind)
			} else if str(reference) != "" {
				if !strings.HasSuffix(str(r["publication_type"]), suffix) {
					v.fail(context, "%s does not match publication_type.", field)
				}
				if !catalogs[kind][str(reference)] {
					v.fail(context, "unknown %s reference '%s'.", field, str(reference))
				}
			}
		}
		v.optionalReference(r, "topic", topicIDs, context)
		v.optionalReference(r, "award_id", awardIDs, context)
		for _, field := range []string{"note", "note_en", "note_ko"} {
			if has(r, field) && !isString(r[field]) {
				v.fail(context, "%s must be a string.", field)
			}
		}
		for _, field := range publicationFields {
			if !contains([]string{"keywords_en", "keywords_ko", "author_ids", "under_review", "in_press", "topic"}, field) && !isString(r[field]) {
				v.fail(context, "%s must be a string.", field)
			}
		}
		if localized(r, "title", "en") == "" {
			v.fail(context, "at least one localized title is required.")
		}
		for _, field := range []string{"keywords_en", "keywords_ko"} {
			if !stringList(r[field]) {
				v.fail(context, "%s must be an array of non-empty strings.", field)
			}
		}
		if !contains([]string{"international-journal", "domestic-journal", "international-conference", "domestic-conference"}, str(r["publication_type"])) {
			v.fail(context, "unsupported publication_type '%s'.", str(r["publication_type"]))
		}
		for _, field := range []string{"under_review", "in_press"} {
			if _, ok := r[field].(bool); !ok {
				v.fail(context, "%s must be a boolean.", field)
			}
		}
		if truthy(r["under_review"]) && truthy(r["in_press"]) {
			v.fail(context, "under_review and in_press cannot both be true.")
		}
		if isString(r["date"]) && text(r["date"]) != "" && !validDate(text(r["date"]), true) {
			v.fail(context, "date must use valid YYYY, YYYY-MM, or YYYY-MM-DD.")
		}
	}
	for _, key := range append([]string{"identity", "profile_card", "intro", "contact"}, profileSections...) {
		if !has(profile, key) {
			v.fail("profile.json", "missing top-level key '%s'.", key)
		}
	}
	card := obj(profile["profile_card"])
	if _, ok := card["credentials"].([]any); !ok {
		v.fail("profile.json", "profile_card.credentials must be a list.")
	}
	for _, section := range profileSections {
		if section == "scholarships" {
			continue
		}
		rows := education
		if section != "education" {
			rows = v.rows(profile[section], "profile.json "+section)
		}
		for i, r := range rows {
			context := fmt.Sprintf("profile.json %s item %d", section, i+1)
			v.visibility(r, context)
			if section == "teaching" {
				if err := teaching.Validate(r); err != nil {
					v.fail(context, "%v", err)
				}
			}
			if section == "experience" || section == "education" {
				if err := profiledates.Normalize(r); err != nil {
					v.fail(context, "%v", err)
				} else if err := profiledates.Validate(r); err != nil {
					v.fail(context, "%v", err)
				}
			}
			if section == "education" {
				v.education(r, context)
			}
			if section == "patents" {
				v.patent(r, context)
				for _, reference := range array(r["inventor_ids"]) {
					if validID(reference) && !peopleIDs[str(reference)] {
						v.fail(context, "unknown inventor_ids reference '%s'.", str(reference))
					}
				}
			}
		}
	}
	v.scholarships(profile["scholarships"])
	return v.errors
}
