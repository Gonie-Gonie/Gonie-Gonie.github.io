package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var fixturePDF = []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")

func certificationWithPDF(filename string) map[string]any {
	return map[string]any{"name_en": "Qualification", "name_ko": "자격", "issuer_en": "Issuer", "issuer_ko": "기관", "date": "2020-11-20", "pdf": filename}
}

func profileWithDocument(t *testing.T, loaded EditorDataResponse, filename string) json.RawMessage {
	t.Helper()
	var profile map[string]any
	if err := json.Unmarshal(loaded.Profile, &profile); err != nil {
		t.Fatal(err)
	}
	profile["certifications"] = []any{certificationWithPDF(filename)}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDocumentsSaveMultipleAwardsTogether(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	app := &App{repoRoot: root}
	t.Cleanup(func() { app.shutdown(context.Background()) })
	loaded, err := app.LoadEditorData()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "자격 증명.pdf")
	writeFixtureFile(t, source, fixturePDF)
	first, err := app.StageDocument([]string{source})
	if err != nil || len(first.Items) != 1 {
		t.Fatalf("stage: %#v %v", first, err)
	}
	second, err := app.StageDocument([]string{source})
	if err != nil || len(second.Items) != 1 {
		t.Fatalf("stage second: %#v %v", second, err)
	}
	if first.Items[0].Filename != "자격 증명.pdf" || second.Items[0].Filename == first.Items[0].Filename {
		t.Fatal("duplicate names not separated")
	}
	if _, err := os.Stat(filepath.Join(root, "data", "document")); !os.IsNotExist(err) {
		t.Fatal("drop published files before save")
	}
	request := saveRequestRevisions(loaded)
	request.SaveAwards = true
	firstFilename := first.Items[0].Filename
	filename := second.Items[0].Filename
	request.Awards = []AwardSaveItem{
		{Award: &AwardInput{Date: "2020-11-20", TitleEN: "First award", TitleKO: "수상", OrganizationEN: "Society", OrganizationKO: "학회", PDF: &firstFilename}},
		{Award: &AwardInput{Date: "2020-11-20", TitleEN: "Second award", TitleKO: "수상", OrganizationEN: "Society", OrganizationKO: "학회", PDF: &filename}},
	}
	request.DocumentStageTokens = []string{first.Items[0].StageToken, second.Items[0].StageToken}
	saved, err := app.SaveEditorData(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []StagedDocumentItem{first.Items[0], second.Items[0]} {
		got, err := os.ReadFile(filepath.Join(root, "data", "document", item.Filename))
		if err != nil || !bytes.Equal(got, fixturePDF) {
			t.Fatalf("PDF bytes changed: %v", err)
		}
	}
	if len(app.documents) != 0 || app.documentStagingDir != "" {
		t.Fatal("staging not cleaned after save")
	}
	if len(saved.Awards) != 2 || saved.Awards[0].PDF != firstFilename || saved.Awards[1].PDF != filename {
		t.Fatal("award PDF did not round trip")
	}
	remove := saveRequestRevisions(saved)
	remove.SaveAwards = true
	input := awardInputFromSummary(saved.Awards[0])
	empty := ""
	input.PDF = &empty
	// Clear one attachment and delete the other award.
	remove.Awards = []AwardSaveItem{{EditorKey: saved.Awards[0].EditorKey, Award: input}}
	removed, err := app.SaveEditorData(remove)
	if err != nil {
		t.Fatal(err)
	}
	if removed.Awards[0].PDF != "" || bytes.Contains(removed.Profile, []byte(`"pdf"`)) {
		t.Fatal("PDF references not removed")
	}
	for _, name := range []string{first.Items[0].Filename, filename} {
		if _, err := os.Stat(filepath.Join(root, "data", "document", name)); !os.IsNotExist(err) {
			t.Fatalf("PDF remains after its last reference was removed: %s, %v", name, err)
		}
	}
}

func TestDocumentFailedSavePreservesDataAndStaging(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	beforeAwards := readFixtureFile(t, filepath.Join(root, "data", "awards.json"))
	app := &App{repoRoot: root}
	t.Cleanup(func() { app.shutdown(context.Background()) })
	loaded, err := app.LoadEditorData()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "proof.pdf")
	writeFixtureFile(t, source, fixturePDF)
	staged, err := app.StageDocument([]string{source})
	if err != nil || len(staged.Items) != 1 {
		t.Fatal(err)
	}
	item := staged.Items[0]
	request := saveRequestRevisions(loaded)
	request.SaveAwards = true
	request.Awards = []AwardSaveItem{{Award: &AwardInput{Date: "2020-11-20", TitleEN: "Example award", TitleKO: "수상", OrganizationEN: "Society", OrganizationKO: "학회", PDF: &item.Filename}}}
	request.DocumentStageTokens = []string{item.StageToken}
	stale := request
	stale.ProfileRevision = "stale"
	if _, err := app.SaveEditorData(stale); err == nil {
		t.Fatal("stale save accepted")
	}
	missing := request
	missing.DocumentStageTokens = nil
	if _, err := app.SaveEditorData(missing); err == nil {
		t.Fatal("missing document accepted")
	}
	unlinked := request
	unlinked.Awards = nil
	if _, err := app.SaveEditorData(unlinked); err == nil {
		t.Fatal("unlinked upload accepted")
	}
	destination := filepath.Join(root, "data", "document", item.Filename)
	writeProjectTestFile(t, destination, fixturePDF)
	if _, err := app.SaveEditorData(request); err == nil {
		t.Fatal("save overwrote an external file")
	}
	if !bytes.Equal(readFixtureFile(t, filepath.Join(root, "data", "awards.json")), beforeAwards) {
		t.Fatal("failed save changed awards")
	}
	if len(app.documents) != 1 {
		t.Fatal("failed save lost pending upload")
	}
	if !bytes.Equal(readFixtureFile(t, destination), fixturePDF) {
		t.Fatal("failed save changed existing PDF")
	}
	if err := os.Remove(destination); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveEditorData(request); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestLegacyCertificationPDFsAreIgnoredAndRemovedOnProfileSave(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	profilePath := filepath.Join(root, "data", "profile.json")
	profile := attachmentCleanupProfile(t, root)
	certifications := []any{
		certificationWithPDF("kept.pdf"),
		certificationWithPDF("missing.pdf"),
		certificationWithPDF("../invalid.pdf"),
		certificationWithPDF(""),
	}
	certifications[3].(map[string]any)["pdf"] = true
	profile["certifications"] = certifications
	writeJSONFixture(t, profilePath, profile)
	before := readFixtureFile(t, profilePath)
	kept := filepath.Join(root, "data", "document", "kept.pdf")
	writeProjectTestFile(t, kept, fixturePDF)
	app := &App{repoRoot: root}
	t.Cleanup(func() { app.shutdown(context.Background()) })
	loaded, err := app.LoadEditorData()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(loaded.Profile, []byte(`"pdf"`)) || !bytes.Equal(readFixtureFile(t, profilePath), before) {
		t.Fatal("load exposed a retired field or rewrote the original file")
	}
	source := filepath.Join(t.TempDir(), "new-certificate.pdf")
	writeFixtureFile(t, source, fixturePDF)
	staged, err := app.StageDocument([]string{source})
	if err != nil || len(staged.Items) != 1 {
		t.Fatalf("stage: %#v, %v", staged, err)
	}
	request := saveRequestRevisions(loaded)
	request.SaveProfile = true
	request.Profile = profileWithDocument(t, loaded, staged.Items[0].Filename)
	request.DocumentStageTokens = []string{staged.Items[0].StageToken}
	if _, err := app.SaveEditorData(request); err == nil {
		t.Fatal("certification-only stage token was accepted")
	}
	if !bytes.Equal(readFixtureFile(t, profilePath), before) {
		t.Fatal("rejected save changed profile")
	}
	if err := app.DiscardDocuments(request.DocumentStageTokens); err != nil {
		t.Fatal(err)
	}
	request.DocumentStageTokens = nil
	request.Profile = before // old client still sending the retired property.
	saved, err := app.SaveEditorData(request)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(saved.Profile, []byte(`"pdf"`)) || bytes.Contains(readFixtureFile(t, profilePath), []byte(`"pdf"`)) {
		t.Fatal("profile save retained deprecated certification PDF fields")
	}
	if !bytes.Equal(readFixtureFile(t, kept), fixturePDF) {
		t.Fatal("migration removed or changed the legacy PDF file")
	}
}

func TestDocumentValidationAndDiscard(t *testing.T) {
	for _, filename := range []string{"../proof.pdf", `folder\proof.pdf`, "https://example.com/proof.pdf", "proof.jpg", " CON.pdf", "NUL.pdf"} {
		if validateDocumentFilename(filename) == nil {
			t.Errorf("unsafe filename accepted: %s", filename)
		}
	}
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	app := &App{repoRoot: root}
	t.Cleanup(func() { app.shutdown(context.Background()) })
	input := filepath.Join(t.TempDir(), "invalid.pdf")
	for _, contents := range [][]byte{[]byte("not a pdf"), []byte("%PDF-1.4\ntruncated")} {
		writeFixtureFile(t, input, contents)
		response, err := app.StageDocument([]string{input})
		if err != nil || len(response.Items) != 0 || len(response.Rejected) != 1 {
			t.Fatal("invalid PDF accepted")
		}
	}
	writeFixtureFile(t, input, fixturePDF)
	response, err := app.StageDocument([]string{input})
	if err != nil || len(response.Items) != 1 {
		t.Fatal(err)
	}
	stagedPath := app.documents[response.Items[0].StageToken].Path
	if err := app.DiscardDocuments([]string{response.Items[0].StageToken}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatal("discard kept staged PDF")
	}
	if _, err := os.Stat(input); err != nil {
		t.Fatal("discard removed source PDF")
	}
}

func TestAwardOptionalPDFPreservesOldClientsAndRemovesExplicitly(t *testing.T) {
	raw := bytes.Replace(fixtureAwardsJSON(), []byte(`"id": "best-paper",`), []byte(`"id": "best-paper", "pdf": "proof.pdf",`), 1)
	current, err := readAwardsBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	input := awardInputFromSummary(awardItemSummaries(current)[0])
	input.TitleKO = "수정된 제목"
	items := []AwardSaveItem{{EditorKey: current.Rows[0].Key, Award: input}, {EditorKey: current.Rows[1].Key}}
	updated, err := (&App{}).buildAwardsSaveLocked(current, items)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), `"pdf": "proof.pdf"`) {
		t.Fatal("older client dropped optional PDF")
	}
	stored, err := readAwardsBytes(updated)
	if err != nil {
		t.Fatal(err)
	}
	empty := ""
	input.PDF = &empty
	items[0].EditorKey = stored.Rows[0].Key
	items[1].EditorKey = stored.Rows[1].Key
	removed, err := (&App{}).buildAwardsSaveLocked(stored, items)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(removed, []byte(`"pdf"`)) {
		t.Fatal("explicit removal kept PDF")
	}
}
