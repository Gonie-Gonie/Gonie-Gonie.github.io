package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCVStudioPrintOnce(t *testing.T) {
	html := "<!doctype html>" + strings.Repeat("사진", 200000)
	client := http.Client{Timeout: 2 * time.Second}
	err := serveCVPrint(html, func(url string) {
		if !strings.HasPrefix(url, "http://127.0.0.1:") {
			t.Fatal("unexpected print host")
		}
		for i, path := range []string{url + ".invalid", url, url} {
			res, err := client.Get(path)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if i != 1 {
				if res.StatusCode != http.StatusNotFound || strings.Contains(string(body), "사진") {
					t.Fatal("unexpected access to print document")
				}
				continue
			}
			if res.StatusCode != http.StatusOK || string(body) != html || res.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("unexpected print document or cache policy")
			}
		}
	}, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCVStudioDraftLifecycle(t *testing.T) {
	root := newTempRepoFixture(t, fixtureSettingsJSON())
	app := NewApp()
	app.repoRoot = root
	path := filepath.Join(root, studioCache)
	settings := filepath.Join(root, "data", "settings.json")
	original, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`{"current":"사진"}`, `{"current":"수정"}`} {
		if err := app.SaveCVStudioDraft(value); err != nil {
			t.Fatal(err)
		}
		if raw, err := os.ReadFile(path); err != nil || string(raw) != value {
			t.Fatalf("cache mismatch %s, %v", raw, err)
		}
	}
	if err := app.SaveCVStudioDraft("invalid"); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	for range 2 {
		if err := app.SaveCVStudioDraft(""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("draft still exists")
	}
	if raw, err := os.ReadFile(settings); err != nil || string(raw) != string(original) {
		t.Fatal("settings changed")
	}
}

func TestCVStudioShell(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	shell, err := studioDocument(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		`id="reset"`, `id="update"`, `id="editing"`, `id="cv-paper"`, "window.renderStudioCV",
		`id="roleTable"`, `id="roleRow"`, `id="roleStyles"`, `<template id="selectionTools">`,
		`id="palette"`, `id="themeColors"`, `id="colorRow"`, `id="resetColors"`,
		`id="itemBar"`, `id="portrait"`, `id="lock"`, `data-lang="ko"`, `data-lang="en"`,
		`id="textBar"`, `id="photoBar"`, `id="cropPanel"`, `<figcaption contenteditable="true"`,
	} {
		if !strings.Contains(shell, fragment) {
			t.Errorf("missing %s", fragment)
		}
	}
	for _, obsolete := range []string{"captionText", "scope", "snap", "grid", "save", "textRole"} {
		if strings.Contains(shell, `id="`+obsolete+`"`) {
			t.Errorf("unexpected studio control %q", obsolete)
		}
	}
	if strings.Contains(shell, "<script src=") || strings.Contains(shell, "window.go.") {
		t.Error("shell must not load external scripts or use the app bridge")
	}
}
