package main

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed studio/*
var studioFiles embed.FS

// editor/runtime is excluded from Git and the fork update manifest.
const studioCache = "editor/runtime/cv-studio/draft.json"

type CVStudioSource struct {
	Document string                     `json:"document"`
	Bundle   map[string]json.RawMessage `json:"bundle"`
	Portrait string                     `json:"portrait"`
	Icons    map[string]string          `json:"icons"`
	Draft    string                     `json:"draft"`
}

// Keep profile data out of the HTML shell. Only the two rendered CVs are exported.
func studioDocument(repo *os.Root) (string, error) {
	var doc strings.Builder
	doc.WriteString(`<!doctype html><html lang="ko" data-lang="ko" data-scale="100"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; base-uri 'none'; form-action 'none'">
<title>CV Studio</title>`)
	for _, part := range []struct{ file, tag string }{
		{"app/assets/css/styles.css", `style class="native"`},
		{"app/assets/css/cv-templates.css", `style class="native"`},
		{"studio/studio.css", "style"},
		{"studio/tools.html", ""},
		{"app/assets/js/color-themes.js", "script"},
		{"frontend/dist/institution-themes.js", "script"},
		{"app/assets/js/cv-print.js", "script"},
		{"studio/view.js", "script"},
		{"app/assets/js/data-version.js", "script data-studio-init"},
		{"app/assets/js/publication-bibliography.js", "script data-studio-init"},
		{"app/assets/js/data.js", "script data-studio-init"},
		{"app/assets/js/inline-markdown.js", "script data-studio-init"},
		{"app/assets/js/cv.js", "script data-studio-init"},
		{"studio/edit.js", `script id="editing"`},
		{"studio/source.js", "script data-studio-init"},
	} {
		var content []byte
		var err error
		switch {
		case strings.HasPrefix(part.file, "studio/"):
			content, err = studioFiles.ReadFile(part.file)
		case strings.HasPrefix(part.file, "frontend/"):
			content, err = assets.ReadFile(part.file)
		default:
			content, err = repo.ReadFile(part.file)
		}
		if err != nil {
			return "", err
		}
		if part.tag == "" {
			doc.WriteString("</head>")
			doc.Write(content)
			continue
		}
		tag, _, _ := strings.Cut(part.tag, " ")
		doc.WriteString("<" + part.tag + ">")
		doc.Write(content)
		doc.WriteString("\n</" + tag + ">\n")
	}
	doc.WriteString("</body></html>")
	return doc.String(), nil
}

func studioImage(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

func (a *App) LoadCVStudio(initial bool) (CVStudioSource, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out CVStudioSource
	root, err := a.rootLocked()
	if err != nil {
		return out, err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return out, err
	}
	defer repo.Close()
	if initial {
		out.Document, err = studioDocument(repo)
		if err != nil {
			return out, err
		}
		raw, err := repo.ReadFile(studioCache)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
		out.Draft = string(raw)
	}
	out.Bundle = make(map[string]json.RawMessage)
	for _, name := range []string{"version", "settings", "profile", "people", "projects", "software", "publications", "awards", "board", "academic_activities"} {
		raw, err := repo.ReadFile("data/" + name + ".json")
		if name == "version" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		if !json.Valid(raw) {
			return out, errors.New(name + ".json 파일을 읽을 수 없습니다.")
		}
		out.Bundle[name] = raw
	}
	profile, err := readProfileBytes(out.Bundle["profile"])
	if err != nil {
		return out, err
	}
	card, _ := profile.Data["profile_card"].(map[string]any)
	media, _ := card["media"].(map[string]any)
	if src, _ := media["src"].(string); media["type"] == "image" && filepath.IsLocal(src) {
		images, err := repo.OpenRoot("data/media")
		if err == nil {
			defer images.Close()
			if raw, err := images.ReadFile(src); err == nil {
				if mime := http.DetectContentType(raw); strings.HasPrefix(mime, "image/") {
					out.Portrait = studioImage(mime, raw)
				}
			}
		}
	}
	out.Icons = make(map[string]string)
	for _, icon := range []string{"email", "github", "orcid-monochrome", "linkedin", "scholar", "address"} {
		raw, err := repo.ReadFile("app/assets/icons/links/" + icon + ".svg")
		if err != nil {
			return out, err
		}
		out.Icons[icon] = studioImage("image/svg+xml", raw)
	}
	return out, nil
}

// Empty input clears only the local draft. Never call SaveEditorData or stage media.
func (a *App) SaveCVStudioDraft(draft string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	root, err := a.rootLocked()
	if err != nil {
		return err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer repo.Close()
	if draft == "" {
		err = repo.Remove(studioCache)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !json.Valid([]byte(draft)) {
		return errors.New("잘못된 CV 편집본입니다.")
	}
	dir := filepath.Dir(studioCache)
	if err := repo.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp := studioCache + ".tmp"
	if err := repo.WriteFile(temp, []byte(draft), 0600); err != nil {
		return err
	}
	defer repo.Remove(temp)
	return repo.Rename(temp, studioCache)
}

func (a *App) ExportCVStudioHTML(html string) (bool, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "CV 내보내기", DefaultFilename: "CV.html",
		Filters: []runtime.FileFilter{{DisplayName: "HTML", Pattern: "*.html"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	if filepath.Ext(path) == "" {
		path += ".html"
	}
	if !strings.EqualFold(filepath.Ext(path), ".html") {
		return false, errors.New("HTML 확장자로 저장해 주세요.")
	}
	if err := writeFileAtomically(path, []byte(html)); err != nil {
		return false, err
	}
	return true, nil
}

// Print outside the embedded WebView. The browser gets one self-contained
// snapshot over loopback, without writing the CV or its photos to a temp file.
func (a *App) PrintCVStudio(html string) error {
	return serveCVPrint(html, func(url string) {
		runtime.BrowserOpenURL(a.ctx, url)
	}, 30*time.Second)
}

func serveCVPrint(html string, open func(string), timeout time.Duration) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	host := listener.Addr().String()
	defer listener.Close()
	path := "/" + rand.Text() + "/CV.html"
	var claimed atomic.Bool
	defer claimed.Store(true)
	done := make(chan error, 1)
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      timeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.Host != host || r.URL.Path != path || !claimed.CompareAndSwap(false, true) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-modals; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			_, err := io.WriteString(w, html)
			done <- err
		}),
	}
	server.SetKeepAlivesEnabled(false)
	// Close only the listener on return so the response can finish flushing.
	go server.Serve(listener)
	open("http://" + host + path)
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return errors.New("CV 인쇄 요청 시간이 초과되었습니다.")
	}
}
