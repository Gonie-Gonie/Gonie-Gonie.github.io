package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Gonie-Gonie/Gonie-Gonie.github.io/editor/internal/updatelock"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// Set by editor/build.bat; recovery compares the running image to its target.
var compiledVersion = "development"

func main() {
	// Retiring old browser profiles can take a while on the first run. Let the
	// window close and release the editor session lock before doing disk I/O.
	if root := runEditor(); root != "" {
		if err := cleanRuntimeArtifacts(root, time.Now()); err != nil {
			fmt.Fprintf(os.Stderr, "Profile-Editor runtime cleanup: %v\n", err)
		}
	}
}

func runEditor() string {
	app := NewApp()
	var cleanupRoot string
	if root, err := app.updateMetadataRootLocked(); err == nil {
		lock, lockErr := updatelock.Acquire(root)
		if errors.Is(lockErr, updatelock.ErrBusy) {
			return ""
		}
		if lockErr != nil {
			app.updateLockError = lockErr
			app.updateRecoveryStatus, app.updateRecoveryMessage = "failed", "업데이트 잠금: "+lockErr.Error()
		} else {
			// Keep the OS handle through recovery and the complete editor session.
			// A crash releases it, while a second window cannot roll back live work.
			defer lock.Close()
			cleanupRoot = root
		}
		if executable, err := os.Executable(); err == nil && lockErr == nil {
			recovery := recoverProgramUpdate(root, executable, compiledVersion, defaultRecoveryServices())
			if recovery.Exit {
				return ""
			}
			app.updateRecoveryStatus, app.updateRecoveryMessage = recovery.Status, recovery.Message
		}
		if lockErr == nil {
			if err := prepareInitialTheme(root); err != nil {
				fmt.Fprintf(os.Stderr, "Profile-Editor initial theme export: %v\n", err)
			}
		}
	}
	err := wails.Run(&options.App{
		Title:     "Profile-Editor",
		Width:     1440,
		Height:    900,
		MinWidth:  1280,
		MinHeight: 720,
		Logger:    aiPrivateLogger{logger.NewDefaultLogger()},
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: app.mediaPreviewHandler(),
		},
		OnStartup:     app.startup,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
		return ""
	}
	// The Wails bindings generator also runs main, but never starts an editor session.
	if app.ctx == nil || app.updateClosing.Load() || app.updateRecoveryStatus == "failed" || app.operationBusy.Load() {
		return ""
	}
	return cleanupRoot
}
