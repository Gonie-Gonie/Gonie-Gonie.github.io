package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SelectUploadFiles opens the native picker and leaves file validation and
// staging to the same methods used for Explorer drops.
func (a *App) SelectUploadFiles(kind string) ([]string, error) {
	options, multiple, err := uploadDialogOptions(kind)
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	// Wails requires the frontend in its lifecycle context before showing a dialog.
	if ctx == nil || ctx.Err() != nil || ctx.Value("frontend") == nil {
		return nil, errors.New("편집기 창에서만 파일을 선택할 수 있습니다")
	}

	paths := []string{}
	if multiple {
		selected, err := runtime.OpenMultipleFilesDialog(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("파일 선택 창을 열 수 없습니다: %w", err)
		}
		return append(paths, selected...), nil
	}
	selected, err := runtime.OpenFileDialog(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("파일 선택 창을 열 수 없습니다: %w", err)
	}
	if selected != "" {
		paths = append(paths, selected)
	}
	return paths, nil
}

func uploadDialogOptions(kind string) (runtime.OpenDialogOptions, bool, error) {
	switch kind {
	case "profile":
		return runtime.OpenDialogOptions{Title: "프로필 이미지 선택", Filters: uploadImageFilters()}, false, nil
	case "studio-replace":
		return runtime.OpenDialogOptions{Title: "교체할 이미지 선택", Filters: uploadImageFilters()}, false, nil
	case "board", "projects", "software", "studio":
		return runtime.OpenDialogOptions{Title: "추가할 이미지 선택", Filters: uploadImageFilters()}, true, nil
	case "document":
		return runtime.OpenDialogOptions{
			Title:   "PDF 파일 선택",
			Filters: []runtime.FileFilter{{DisplayName: "PDF 파일", Pattern: "*.pdf"}},
		}, false, nil
	default:
		return runtime.OpenDialogOptions{}, false, fmt.Errorf("지원하지 않는 파일 선택 종류입니다: %q", kind)
	}
}

func uploadImageFilters() []runtime.FileFilter {
	patterns := make([]string, 0, len(supportedBoardImageTypes)+1)
	for mimeType, extension := range supportedBoardImageTypes {
		patterns = append(patterns, "*"+extension)
		if mimeType == "image/jpeg" {
			patterns = append(patterns, "*.jpeg")
		}
	}
	sort.Strings(patterns)
	return []runtime.FileFilter{{DisplayName: "이미지 파일", Pattern: strings.Join(patterns, ";")}}
}
