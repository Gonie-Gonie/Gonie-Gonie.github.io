package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeCleanup(t *testing.T) {
	repo := t.TempDir()
	now := time.Now().Add(48 * time.Hour)
	dir := filepath.Join(repo, "editor", "runtime")
	if err := cleanRuntimeArtifacts(repo, now); err != nil {
		t.Fatal(err)
	}
	write := func(name string) string {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	recent := func(file string) {
		t.Helper()
		if err := os.Chtimes(file, now, now); err != nil {
			t.Fatal(err)
		}
	}
	profile := func(folder string) string {
		t.Helper()
		write(folder + "/DevToolsActivePort")
		write(folder + "/Local State")
		return write(folder + "/Default/Cache/file")
	}
	profile("studio-qa-aB1234/chrome-profile")
	write("studio-qa-aB1234/editor-1440.png")
	profile("footer-spacing-qa/chrome-profile-1793156372046595300")
	write("footer-spacing-qa/results.json")
	write("cv-contact-review-1791205269148/cv-ko.pdf")
	write("Profile-Editor.previous-2975c4ad228144d6a6e7ffffc338af9f.exe")
	removed := []string{"studio-qa-aB1234", "footer-spacing-qa", "cv-contact-review-1791205269148", "Profile-Editor.previous-2975c4ad228144d6a6e7ffffc338af9f.exe"}
	keep := []string{
		"updates/installed.json", "updates/recovery/backup.exe", "cv-studio/draft.json",
		"bin/wails.exe", "node/node.exe", "go/bin/go.exe", "gocache/cache", ".portable-go-ready",
		"version-migration-20261028/profile.json", "manual/my-photo.png", "notes.txt", "test.cjs",
		"notes-qa/chrome-profile/Local State", "cv-contact-review-1791204031554/notes.txt",
		"Profile-Editor.previous-custom.exe", "Profile-Editor.previous-20261215-000000.exe",
		"unrelated-qa/project.json",
	}
	for _, name := range keep {
		write(name)
	}
	recent(filepath.Join(dir, "Profile-Editor.previous-20261215-000000.exe"))
	recent(profile("active-qa/chrome-profile"))
	profile("unrelated-qa/chrome-profile")
	profile("cv-studio/chrome-profile")
	keep = append(keep, "active-qa/chrome-profile/Default/Cache/file", "unrelated-qa/chrome-profile/Default/Cache/file", "cv-studio/chrome-profile/Default/Cache/file")
	for range 2 {
		if err := cleanRuntimeArtifacts(repo, now); err != nil {
			t.Fatal(err)
		}
		for _, name := range removed {
			if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("expected %q to be removed: %v", name, err)
			}
		}
		for _, name := range keep {
			if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != "fixture" {
				t.Errorf("expected %q to be preserved: %v", name, err)
			}
		}
	}
}

func TestRuntimeCleanupSkipsLinkedDirectory(t *testing.T) {
	repo := t.TempDir()
	outside := t.TempDir()
	file := filepath.Join(outside, "Profile-Editor.previous-20261018-230826.exe")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, "editor"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "editor", "runtime")); err != nil {
		t.Skip(err)
	}
	if err := cleanRuntimeArtifacts(repo, time.Now().Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
