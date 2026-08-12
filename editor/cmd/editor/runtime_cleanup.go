package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"time"
)

var (
	// Browser review scripts use either a stable *-qa directory or mkdtemp's
	// six-character suffix. A matching name alone never authorizes removal.
	browserRun     = regexp.MustCompile(`^[a-z][a-z0-9-]*-(qa|[a-zA-Z0-9]{6})$`)
	emptyRun       = regexp.MustCompile(`-(qa|review)-[a-zA-Z0-9]{6}$`)
	browserProfile = regexp.MustCompile(`^(profile|chrome-profile|chrome(-profile)?-[0-9]{19})$`)
	screenshotRun  = regexp.MustCompile(`^(cv-contact|document|gpa)-review-[0-9]{13}$`)
	screenshotFile = regexp.MustCompile(`^(cv-(gpa-)?(en|ko)(-(print|screen|header|print-header))?\.(png|pdf)|editor-(gpa|award-pdf)\.png|site-award-[0-9]+\.png|observations\.json)$`)
	reviewImage    = regexp.MustCompile(`^[a-zA-Z0-9._-]+\.(png|jpg)$`)
	reviewPrint    = regexp.MustCompile(`^([a-z0-9-]+-(ko|en)\.pdf|cv-(graphite|thesis-link)\.pdf|cv-header-final-(en|ko)-pdf\.html|cv-original-ko\.xml)$`)
	reviewReport   = regexp.MustCompile(`^([a-z0-9-]*-)?(results?|geometry|layout|verification|general|coverage-initial|results-before-fixed-photo)\.json$`)
	previousBuild  = regexp.MustCompile(`^Profile-Editor\.previous-([a-f0-9]{32}|[0-9]{8}-[0-9]{6})\.exe$`)
)

// Only visit known scratch outputs. In particular, updates, CV drafts, build
// tools, migration backups and developer scripts are not disposable caches.
func cleanRuntimeArtifacts(repo string, now time.Time) error {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, part := range []string{"editor", "runtime"} {
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return nil
		}
		root, err = root.OpenRoot(part)
		if err != nil {
			return err
		}
		defer root.Close()
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	var failures []error
	cutoff := now.Add(-time.Hour)
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case name == "cv-studio" || name == "updates":
			continue
		case entry.Type().IsRegular() && previousBuild.MatchString(name):
			// These are manual build replacements, not the updater's rollback files.
			info, err := entry.Info()
			if err != nil || !info.ModTime().Before(now.Add(-24*time.Hour)) {
				continue
			}
			if err := root.Remove(name); err != nil {
				failures = append(failures, err)
			}
		case entry.IsDir() && (browserRun.MatchString(name) || screenshotRun.MatchString(name)):
			info, err := entry.Info()
			if err != nil || !info.ModTime().Before(cutoff) {
				continue
			}
			if err := cleanReview(root, name, cutoff); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func cleanReview(root *os.Root, name string, cutoff time.Time) error {
	files := root.FS()
	entries, err := fs.ReadDir(files, name)
	if err != nil {
		return err
	}
	screenshots := screenshotRun.MatchString(name)
	if len(entries) == 0 {
		if screenshots || emptyRun.MatchString(name) {
			return root.Remove(name)
		}
		return nil
	}
	hasProfile := false
	for _, entry := range entries {
		if screenshots {
			if !entry.Type().IsRegular() || !screenshotFile.MatchString(entry.Name()) {
				return nil
			}
			continue
		}
		if entry.Type().IsRegular() && (reviewImage.MatchString(entry.Name()) || reviewPrint.MatchString(entry.Name()) || reviewReport.MatchString(entry.Name())) {
			continue
		}
		if !entry.IsDir() || !browserProfile.MatchString(entry.Name()) {
			return nil
		}
		profile := path.Join(name, entry.Name())
		for _, marker := range []string{"DevToolsActivePort", "Local State", "Default"} {
			info, err := fs.Stat(files, path.Join(profile, marker))
			if err != nil || (marker == "Default" && !info.IsDir()) || (marker != "Default" && !info.Mode().IsRegular()) {
				return nil
			}
		}
		hasProfile = true
	}
	if !screenshots && !hasProfile {
		return nil
	}
	// A browser may still be writing inside a long-lived test directory. Skip
	// the entire run on any recent activity, unreadable entry or link.
	err = fs.WalkDir(files, name, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if (!info.IsDir() && !info.Mode().IsRegular()) || !info.ModTime().Before(cutoff) {
			return errKeepReview
		}
		return nil
	})
	if errors.Is(err, errKeepReview) {
		return nil
	}
	if err != nil {
		return err
	}
	return root.RemoveAll(name)
}

var errKeepReview = errors.New("keep recent or linked review files")
