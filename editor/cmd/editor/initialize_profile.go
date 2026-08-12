package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/sitebuild"
)

type InitializeProfileRequest struct {
	OperationID string `json:"operation_id"`
	Confirmed   bool   `json:"confirmed"`
}

type InitializeProfileResponse struct {
	Message           string                   `json:"message"`
	AttachmentCleanup *AttachmentCleanupResult `json:"attachment_cleanup,omitempty"`
}

// InitializeProfile clears portfolio content in this checkout after confirmation.
func (a *App) InitializeProfile(request InitializeProfileRequest) (InitializeProfileResponse, error) {
	if !request.Confirmed {
		return InitializeProfileResponse{}, errors.New("프로필 데이터 초기화를 먼저 확인해 주세요")
	}
	if a.updateClosing.Load() || !a.operationBusy.CompareAndSwap(false, true) {
		return InitializeProfileResponse{}, errors.New("다른 작업이 진행 중입니다")
	}
	defer a.operationBusy.Store(false)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dirty || len(a.boardMedia) > 0 || len(a.documents) > 0 {
		return InitializeProfileResponse{}, errors.New("저장하지 않은 변경 사항을 저장하거나 되돌린 뒤 초기화해 주세요")
	}
	if a.updateLockError != nil {
		return InitializeProfileResponse{}, fmt.Errorf("편집기 잠금을 확인하지 못했습니다: %w", a.updateLockError)
	}
	root, err := a.rootLocked()
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	defer repo.Close()
	if err := requireAttachmentDirectory(repo, "data"); err != nil {
		return InitializeProfileResponse{}, err
	}
	a.reportProgress(request.OperationID, "초기화할 데이터 확인 중…", 10)
	settingsWrite, err := prepareInitializationWrite(repo, "data/settings.json", nil, false)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	content, err := initialProfileDocuments(settingsWrite.Previous)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	writes := make([]editorFileWrite, 0, len(content)+7)
	settingsWrite.Next = content["settings.json"]
	writes = append(writes, settingsWrite)
	for _, name := range []string{"profile.json", "people.json", "publications.json", "projects.json", "software.json", "awards.json", "academic_activities.json", "board.json"} {
		write, err := prepareInitializationWrite(repo, "data/"+name, content[name], false)
		if err != nil {
			return InitializeProfileResponse{}, err
		}
		writes = append(writes, write)
	}
	emptyCitations := []byte("{\n  \"records\": {}\n}\n")
	legacyCitations, err := prepareInitializationWrite(repo, "data/publication-citations.json", emptyCitations, true)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	if !legacyCitations.Missing {
		writes = append(writes, legacyCitations)
		content["publication-citations.json"] = emptyCitations
	}
	a.reportProgress(request.OperationID, "초기 데이터와 내보내기 파일 준비 중…", 35)
	exports, err := initialProfileExports(repo, content)
	if err != nil {
		return InitializeProfileResponse{}, err
	}
	exports["publication-citations.json"] = emptyCitations
	if err := repo.Mkdir("exports", 0o755); err == nil {
		defer repo.Remove("exports") // Remove an empty directory if initialization fails.
	} else if !os.IsExist(err) {
		return InitializeProfileResponse{}, err
	}
	if err := requireAttachmentDirectory(repo, "exports"); err != nil {
		return InitializeProfileResponse{}, err
	}
	for _, name := range []string{"publications.bib", "publications.ris", "publications.csl.json", "build-report.json", "theme.js", "publication-citations.json"} {
		write, err := prepareInitializationWrite(repo, "exports/"+name, exports[name], true)
		if err != nil {
			return InitializeProfileResponse{}, err
		}
		writes = append(writes, write)
	}
	if err := requireAttachmentDirectory(repo, "data"); err != nil {
		return InitializeProfileResponse{}, err
	}
	if err := requireEditorFileWrite(legacyCitations); err != nil {
		return InitializeProfileResponse{}, err
	}
	for _, write := range writes {
		if err := requireEditorFileWrite(write); err != nil {
			return InitializeProfileResponse{}, err
		}
	}
	a.reportProgress(request.OperationID, "프로필 데이터 초기화 중…", 65)
	if _, err := commitEditorFiles(writes); err != nil {
		return InitializeProfileResponse{}, err
	}
	a.reportProgress(request.OperationID, "미사용 첨부파일 정리 중…", 85)
	cleanup, err := cleanupUnusedAttachments(root, content)
	if err != nil {
		cleanup.Warning = fmt.Sprintf("미사용 첨부파일 정리를 완료하지 못했습니다: %v", err)
	}
	a.reportProgress(request.OperationID, "프로필 데이터 초기화 완료", 100)
	return InitializeProfileResponse{Message: "프로필 데이터 초기화 완료", AttachmentCleanup: &cleanup}, nil
}

func initialProfileDocuments(rawSettings []byte) (map[string][]byte, error) {
	settings, err := decodeSettings(rawSettings)
	if err != nil {
		return nil, err
	}
	if err := normaliseLoadedSettings(&settings); err != nil {
		return nil, err
	}
	settings.Topics = []TaxonomyItem{}
	settings.TopicFallback = BilingualLabel{LabelEN: "Other", LabelKO: "기타"}
	settings.Journals = []PublicationVenue{}
	settings.Conferences = []PublicationVenue{}
	autoHideEmptyMainSections(&settings, nil)
	affectedCVSections := make(map[string]bool, len(supportedCVSections))
	for _, section := range supportedCVSections {
		affectedCVSections[section] = true
	}
	autoHideEmptyCVSections(&settings, nil, affectedCVSections)
	settingsJSON, err := marshalSettings(settings)
	if err != nil {
		return nil, err
	}
	profile := map[string]any{
		"identity": map[string]string{
			"name_en": "", "name_ko": "", "affiliation_en": "", "affiliation_ko": "", "location_en": "", "location_ko": "",
		},
		"profile_card": map[string]any{
			"title_en": "", "title_ko": "", "credentials": []any{},
			"media": map[string]string{"src": "", "type": ""},
		},
		"intro":   map[string]string{"short_en": "", "short_ko": ""},
		"contact": map[string]string{"email": "", "github": "", "linkedin": "", "orcid": "", "scholar": ""},
	}
	for _, name := range profileCVSections {
		profile[name] = []any{}
	}
	profileJSON, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return nil, err
	}
	activities := make(map[string][]any, len(academicActivityCategories))
	for _, name := range academicActivityCategories {
		activities[name] = []any{}
	}
	activitiesJSON, err := json.MarshalIndent(activities, "", "  ")
	if err != nil {
		return nil, err
	}
	content := map[string][]byte{
		"settings.json": settingsJSON, "profile.json": append(profileJSON, '\n'),
		"academic_activities.json": append(activitiesJSON, '\n'),
		"people.json": []byte(`[
  {
    "id": "self",
    "is_self": true,
    "name_en": "Your Name",
    "name_ko": "내 이름",
    "notes_en": [],
    "notes_ko": []
  }
]
`),
	}
	for _, name := range []string{"publications.json", "projects.json", "software.json", "awards.json", "board.json"} {
		content[name] = []byte("[]\n")
	}
	return content, nil
}

func prepareInitializationWrite(repo *os.Root, name string, next []byte, optional bool) (editorFileWrite, error) {
	write := editorFileWrite{
		Name: name, Path: filepath.Join(repo.Name(), filepath.FromSlash(name)), Next: next, Enabled: true,
	}
	info, err := repo.Lstat(name)
	if os.IsNotExist(err) && optional {
		write.Missing = true
		return write, nil
	}
	if err != nil {
		return editorFileWrite{}, fmt.Errorf("%s 확인 실패: %w", name, err)
	}
	if !info.Mode().IsRegular() || attachmentLink(info) {
		return editorFileWrite{}, fmt.Errorf("%s이 일반 파일이 아닙니다", name)
	}
	write.Previous, err = repo.ReadFile(name)
	if err != nil {
		return editorFileWrite{}, fmt.Errorf("%s 읽기 실패: %w", name, err)
	}
	write.Revision = revisionOf(write.Previous)
	return write, nil
}

func initialProfileExports(repo *os.Root, content map[string][]byte) (map[string][]byte, error) {
	stage, err := os.MkdirTemp("", "profile-editor-initialization-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	stageData := filepath.Join(stage, "data")
	if err := os.Mkdir(stageData, 0o755); err != nil {
		return nil, err
	}
	version, err := prepareInitializationWrite(repo, "data/version.json", nil, true)
	if err != nil {
		return nil, err
	}
	if !version.Missing {
		if err := os.WriteFile(filepath.Join(stageData, "version.json"), version.Previous, 0o600); err != nil {
			return nil, err
		}
	}
	for name, contents := range content {
		if err := os.WriteFile(filepath.Join(stageData, name), contents, 0o600); err != nil {
			return nil, err
		}
	}
	if _, err := sitebuild.Build(stage, false); err != nil {
		return nil, fmt.Errorf("초기 데이터 검증 실패: %w", err)
	}
	files := make(map[string][]byte, 5)
	for _, name := range []string{"publications.bib", "publications.ris", "publications.csl.json", "build-report.json", "theme.js"} {
		files[name], err = os.ReadFile(filepath.Join(stage, "exports", name))
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
