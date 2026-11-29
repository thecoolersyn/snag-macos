package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"snag/internal/platform"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIconPNG []byte

//go:embed build/tray.png
var trayIdlePNG []byte

//go:embed build/tray-live.png
var trayLivePNG []byte

func dataDir() string {
	dir := platformDataDir()
	os.MkdirAll(dir, 0o755)
	return dir
}

func main() {
	if slices.Contains(os.Args[1:], "--diagnose") {
		i := platform.Current().Info()
		p := platform.Current().Capture().Permissions()
		fmt.Printf("platform: %s\nos: %s\narch: %s\nchip: %s\nbundle: %s\nsigner: %s\nscreen recording: %s\n  app: %v\n  helper: %v\nmicrophone: %s\n",
			i.OS, i.Version, i.Arch, i.Chip, i.BundlePath, i.Signer,
			p.ScreenRecording, p.ScreenApp, p.ScreenHelper, p.Microphone)
		return
	}
	dir := dataDir()
	setupLog(dir)
	core, err := newCore(dir)
	if err != nil {
		log.Fatal(err)
	}

	// A relaunch for an update or after granting a permission must start a
	// genuinely independent process: the old one is about to quit, so the new
	// one must not hand itself off through the single-instance lock.
	var single *application.SingleInstanceOptions
	if !slices.Contains(os.Args[1:], "--fresh-instance") {
		single = &application.SingleInstanceOptions{
			UniqueID:               "gg.snag.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { core.openWindow() },
		}
	}

	app := application.New(application.Options{
		Name:        "Snag",
		Description: "Lightweight replay buffer and clip editor",
		Icon:        appIconPNG,
		Services: []application.Service{
			application.NewService(&SnagService{c: core}),
		},
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			DisableLogging: true,
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           filepath.Join(dir, "webview"),
			// ui is embedded, a disk cache is pointless
			AdditionalBrowserArgs: []string{"--disk-cache-size=8388608"},
		},
		SingleInstance: single,
		OnShutdown:     core.shutdown,
	})
	core.app = app
	core.setupTray()
	// All settings application (including the initial hotkey registration) is
	// routed through one ordered worker so startup registration cannot race a
	// SaveSettings-triggered re-registration.
	core.startApplyWorker()
	// Wails only binds OS shortcuts once the application event loop is running,
	// so enqueue registration just after Run starts; registering earlier reports
	// no conflicts.
	go func() {
		time.Sleep(250 * time.Millisecond)
		core.requestHotkeysRegistration()
	}()

	launchedHidden := slices.Contains(os.Args[1:], "--tray")
	if !launchedHidden && !core.store.Get().StartMinimized {
		core.openWindow()
	}

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
