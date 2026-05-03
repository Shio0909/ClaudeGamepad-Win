//go:build windows

package ui

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/getlantern/systray"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/config"
)

// TrayCallbacks connects tray menu items to application actions.
type TrayCallbacks struct {
	OnSettings func()
	OnQuit     func()
}

// RunTray blocks on the current goroutine running the systray message loop.
func RunTray(cbs TrayCallbacks) {
	systray.Run(
		func() { onTrayReady(cbs) },
		func() { /* clean exit */ },
	)
}

func onTrayReady(cbs TrayCallbacks) {
	iconData, _ := os.ReadFile(findIcon())
	if len(iconData) > 0 {
		systray.SetIcon(iconData)
	}
	systray.SetTitle("Claude Gamepad")
	systray.SetTooltip("Claude Gamepad — no controller")

	_ = systray.AddMenuItem("No controller connected", "")
	systray.AddSeparator()

	s := systray.AddMenuItem("Settings...", "Edit config")
	q := systray.AddMenuItem("Quit", "Exit")

	go func() {
		for {
			select {
			case <-s.ClickedCh:
				if cbs.OnSettings != nil {
					cbs.OnSettings()
				}
			case <-q.ClickedCh:
				if cbs.OnQuit != nil {
					cbs.OnQuit()
				}
			}
		}
	}()
}

// UpdateTrayStatus updates the tray tooltip with controller info.
func UpdateTrayStatus(connected bool, name string) {
	if connected && name != "" {
		systray.SetTooltip(fmt.Sprintf("Claude Gamepad — %s connected", name))
	} else {
		systray.SetTooltip("Claude Gamepad — no controller")
	}
}

func findIcon() string {
	candidates := []string{"assets\\icon.ico", "resources\\icon.ico", "icon.ico"}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "assets/icon.ico"
}

// ShowSettings opens the config file in notepad (MVP).  A fyne-based GUI
// is planned for a future iteration.
func ShowSettings(cfg *config.ButtonMapping, onSave func()) {
	configPath := config.ConfigPath()
	go func() {
		cmd := exec.Command("notepad", configPath)
		cmd.Run()
		if onSave != nil {
			onSave()
		}
	}()
	// Silence unused parameter warnings — will be used once fyne GUI is wired.
	_ = cfg
}

// Quit exits the application cleanly.
func Quit() {
	systray.Quit()
}

