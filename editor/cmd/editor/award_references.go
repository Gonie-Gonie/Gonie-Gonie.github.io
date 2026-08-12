package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/dataversion"
)

func referenceSlug(title string) string {
	parts := strings.FieldsFunc(strings.ToLower(title), func(char rune) bool {
		return !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9')
	})
	return strings.Join(parts, "-")
}

func availableReferenceID(base string, usedIDs map[string]bool) string {
	id := base
	for suffix := 2; usedIDs[id]; suffix++ {
		id = fmt.Sprintf("%s-%d", base, suffix)
	}
	return id
}

func newPublicationID(item publicationDocumentItem, settings SettingsDocument, usedIDs map[string]bool) string {
	conference := strings.HasSuffix(item.PublicationType, "-conference")
	kind, catalogID, catalog := "journal", item.JournalID, settings.Journals
	if conference {
		kind, catalogID, catalog = "conference", item.ConferenceID, settings.Conferences
	}
	venue, venueName := "", ""
	for _, entry := range catalog {
		if entry.ID == catalogID {
			venue = referenceSlug(entry.Abbreviation)
			venueName = entry.NameEN
			break
		}
	}
	generatedConferenceID := conference && strings.HasPrefix(strings.ToLower(catalogID), "conference-")
	if venue == "" {
		if conference && catalogID != "" && !generatedConferenceID {
			first, _, _ := strings.Cut(catalogID, " ")
			venue = referenceSlug(first)
		} else {
			venue = venueInitials(venueName)
		}
	}
	if venue == "" && !generatedConferenceID {
		venue = venueInitials(catalogID)
	}
	if venue == "" {
		venue = kind
	}
	parts := []string{venue}
	date := effectivePublicationDate(item, settings)
	if date == "" {
		date = strings.TrimSpace(item.Date)
	}
	if validatePublicationDate(date) == nil {
		parts = append(parts, strings.ReplaceAll(date[:min(len(date), 7)], "-", ""))
	}
	title := referenceSlug(item.TitleEN)
	if title == "" {
		title = referenceSlug(item.TitleKO)
	}
	if title != "" {
		words := strings.Split(title, "-")
		parts = append(parts, words[:min(len(words), 3)]...)
	}
	return availableReferenceID(strings.Join(parts, "-"), usedIDs)
}

func venueInitials(name string) string {
	var initials strings.Builder
	for _, word := range strings.Split(referenceSlug(name), "-") {
		switch word {
		case "", "a", "an", "and", "at", "for", "in", "of", "on", "the", "to":
		default:
			initials.WriteByte(word[0])
		}
	}
	return initials.String()
}

func educationThesisBase(item map[string]any) string {
	for _, field := range []string{"thesis_en", "thesis_ko"} {
		title, _ := item[field].(string)
		if base := referenceSlug(title); base != "" {
			return "thesis-" + base
		}
	}
	for _, field := range []string{"thesis_en", "thesis_ko"} {
		if title, _ := item[field].(string); strings.TrimSpace(title) != "" {
			return "thesis"
		}
	}
	return ""
}

func normaliseThesisIDs(data map[string]any) (map[string]bool, error) {
	education, _ := data["education"].([]any)
	usedIDs := make(map[string]bool, len(education))
	generated := make(map[string]bool)
	for index, value := range education {
		item := value.(map[string]any)
		if rawID, exists := item["id"]; exists {
			id, ok := rawID.(string)
			if !ok || !taxonomyIDPattern.MatchString(id) || usedIDs[id] || educationThesisBase(item) == "" {
				return nil, fmt.Errorf("profile.json의 education %d번째 학위논문 id의 형식이 잘못되었거나 중복되었습니다", index+1)
			}
			usedIDs[id] = true
		}
	}
	for _, value := range education {
		item := value.(map[string]any)
		if _, exists := item["id"]; exists {
			continue
		}
		if base := educationThesisBase(item); base != "" {
			id := availableReferenceID(base, usedIDs)
			item["id"] = id
			usedIDs[id] = true
			generated[id] = true
		}
	}
	return generated, nil
}

func legacyAwardPublications(publications publicationSnapshot) map[string][]string {
	links := make(map[string][]string)
	for _, publication := range publications.Rows {
		if publication.Item.AwardID != "" {
			awardID := publication.Item.AwardID
			links[awardID] = append(links[awardID], publication.Item.ID)
		}
	}
	return links
}

func validateAwardReferences(awards awardSnapshot, publications publicationSnapshot, profile profileSnapshot) error {
	publicationIDs := make(map[string]bool, len(publications.Rows))
	for _, publication := range publications.Rows {
		publicationIDs[publication.Item.ID] = true
	}
	education, _ := profile.Data["education"].([]any)
	thesisIDs := make(map[string]bool, len(education))
	for _, value := range education {
		item := value.(map[string]any)
		if id, ok := item["id"].(string); ok {
			thesisIDs[id] = true
		}
	}
	for index, award := range awards.Rows {
		contextLabel := fmt.Sprintf("awards.json %d번째 수상", index+1)
		for _, relation := range []struct {
			field string
			id    *string
			known map[string]bool
		}{{"publication_id", award.Item.PublicationID, publicationIDs}, {"thesis_id", award.Item.ThesisID, thesisIDs}} {
			if err := validateOptionalPublicationReference(awardReferenceValue(relation.id), relation.known, relation.field, contextLabel); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrateAwardLinks(awards awardSnapshot, previousPublications, nextPublications publicationSnapshot) ([]byte, map[string]string, error) {
	legacyLinks := legacyAwardPublications(previousPublications)
	nextIDs := make(map[string]bool, len(nextPublications.Rows))
	for _, publication := range nextPublications.Rows {
		nextIDs[publication.Item.ID] = true
	}
	retained := make(map[string]string)
	rows := make([]json.RawMessage, 0, len(awards.Rows))
	changed := false
	for _, row := range awards.Rows {
		if row.Item.ID == "" {
			rows = append(rows, row.Raw)
			continue
		}
		item := row.Item
		if item.PublicationID == nil && item.ThesisID == nil {
			var remaining []string
			for _, id := range legacyLinks[item.ID] {
				if nextIDs[id] {
					remaining = append(remaining, id)
				}
			}
			switch len(remaining) {
			case 0:
			case 1:
				item.PublicationID = &remaining[0]
			default:
				// Preserve all old links until the user picks a single work.
				for _, id := range remaining {
					retained[id] = item.ID
				}
				rows = append(rows, row.Raw)
				continue
			}
		}
		item.ID = ""
		raw, err := marshalAwardItem(&row, item)
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, raw)
		changed = true
	}
	if !changed {
		return awards.Raw, retained, nil
	}
	raw, err := dataversion.MarshalArray(awards.Raw, rows, "awards.json")
	return raw, retained, err
}

func withPublicationID(raw json.RawMessage, id string, legacyAwardID *string) (json.RawMessage, error) {
	fields, err := decodeObject(raw)
	if err != nil {
		return nil, err
	}
	_, hasID := fields["id"]
	_, hasLegacyAward := fields["award_id"]
	if legacyAwardID == nil {
		if hasID {
			return raw, nil
		}
	} else if *legacyAwardID == "" {
		if hasID && !hasLegacyAward {
			return raw, nil
		}
		delete(fields, "award_id")
	} else {
		if hasID && fields["award_id"] != nil {
			var currentAwardID string
			if json.Unmarshal(fields["award_id"], &currentAwardID) == nil && currentAwardID == *legacyAwardID {
				return raw, nil
			}
		}
		fields["award_id"], err = json.Marshal(*legacyAwardID)
		if err != nil {
			return nil, err
		}
	}
	fields["id"], err = json.Marshal(id)
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func migratePublicationLinks(publications publicationSnapshot, legacyAwards map[string]string) ([]byte, error) {
	rows := make([]json.RawMessage, 0, len(publications.Rows))
	changed := false
	for _, row := range publications.Rows {
		awardID := legacyAwards[row.Item.ID]
		raw, err := withPublicationID(row.Raw, row.Item.ID, &awardID)
		if err != nil {
			return nil, err
		}
		changed = changed || !bytes.Equal(row.Raw, raw)
		rows = append(rows, raw)
	}
	if !changed {
		return publications.Raw, nil
	}
	return dataversion.MarshalArray(publications.Raw, rows, "publications.json")
}

func awardsReferenceGeneratedThesis(awards awardSnapshot, profile profileSnapshot) bool {
	for _, award := range awards.Rows {
		if profile.GeneratedThesisIDs[awardReferenceValue(award.Item.ThesisID)] {
			return true
		}
	}
	return false
}
