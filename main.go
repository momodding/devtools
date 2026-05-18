package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"devtools-wails/internal/ssh"
	"devtools-wails/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if runCLIHelper() {
		return
	}
	backend := NewApp()
	app := application.New(application.Options{
		Name:     "DevTools",
		Services: []application.Service{application.NewService(backend)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:      application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
	})

	mainWin := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "DevTools", URL: "/", Width: 920, Height: 640, Hidden: true})
	popup := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "DevTools Popup", URL: "/", Width: 420, Height: 520,
		Frameless: true, AlwaysOnTop: true, Hidden: true, HideOnFocusLost: true, HideOnEscape: true,
		Mac: application.MacWindow{WindowLevel: application.MacWindowLevelPopUpMenu, CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces | application.MacWindowCollectionBehaviorFullScreenAuxiliary},
	})

	tray := app.SystemTray.New()
	tray.SetLabel("DevTools")
	tray.AttachWindow(popup)

	rebuildTrayMenu := func() {
		s := backend.Snapshot()
		menu := application.NewMenu()
		for _, snap := range s.TotpSnapshots {
			accountID := snap.Account.ID
			code := snap.Code
			label := snap.Account.Issuer
			if label == "" {
				label = snap.Account.Label
			}
			menu.Add(label + "  " + code).OnClick(func(*application.Context) {
				if code == "" || code == "------" {
					return
				}
				app.Clipboard.SetText(code)
			})
			menu.Add("Force next period: " + label).OnClick(func(*application.Context) {
				next := backend.ForceNextPeriod(accountID)
				if next != "" {
					app.Clipboard.SetText(next)
				}
			})
		}
		if len(s.TotpSnapshots) > 0 {
			menu.AddSeparator()
		}
		menu.Add("Open DevTools").OnClick(func(*application.Context) { mainWin.Show() })
		menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })
		tray.SetMenu(menu)
	}

	rebuildTrayMenu()
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			rebuildTrayMenu()
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func runCLIHelper() bool {
	if len(os.Args) < 3 || os.Args[1] != "ssh-connect" {
		return false
	}
	configID := strings.TrimSpace(os.Args[2])
	if configID == "" {
		log.Fatal("missing ssh config id")
	}
	missing := ssh.DetectMissingDependencies(func(name string) (string, error) { return exec.LookPath(name) })
	if len(missing) > 0 {
		log.Fatalf("missing SSH runtime dependencies: %s", strings.Join(missing, ", "))
	}
	configs := storage.LoadSshConfigs()
	for _, cfg := range configs {
		if cfg.ID != configID {
			continue
		}
		if cfg.Port == 0 {
			cfg.Port = 22
		}
		if err := ssh.ValidateConfig(cfg); err != nil {
			log.Fatal(err)
		}
		if err := ssh.RunExpectSession(cfg); err != nil {
			log.Fatal(err)
		}
		return true
	}
	log.Fatal(fmt.Sprintf("ssh config not found: %s", configID))
	return true
}
