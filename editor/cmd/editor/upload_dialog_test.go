package main

import (
	"context"
	"testing"
)

func TestUploadDialogOptions(t *testing.T) {
	const images = "*.bmp;*.gif;*.jpeg;*.jpg;*.png;*.webp"
	for _, test := range []struct {
		kind     string
		multiple bool
		pattern  string
	}{
		{kind: "profile", pattern: images},
		{kind: "board", multiple: true, pattern: images},
		{kind: "projects", multiple: true, pattern: images},
		{kind: "software", multiple: true, pattern: images},
		{kind: "studio", multiple: true, pattern: images},
		{kind: "studio-replace", pattern: images},
		{kind: "document", pattern: "*.pdf"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			options, multiple, err := uploadDialogOptions(test.kind)
			if err != nil || multiple != test.multiple || len(options.Filters) != 1 || options.Filters[0].Pattern != test.pattern {
				t.Fatalf("picker for %q = %#v, multiple %t, error %v", test.kind, options, multiple, err)
			}
		})
	}
	if _, _, err := uploadDialogOptions("unknown"); err == nil {
		t.Fatal("unsupported picker kind accepted")
	}
}

func TestSelectUploadFilesRequiresWindowContext(t *testing.T) {
	for _, ctx := range []context.Context{nil, context.Background()} {
		app := &App{ctx: ctx}
		if _, err := app.SelectUploadFiles("profile"); err == nil {
			t.Fatal("file picker accepted a missing native window")
		}
	}
}
