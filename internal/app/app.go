// Package app orchestrates the lifecycle of ClaudeGamepad-Win.
package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/engine"
	"github.com/Shio0909/ClaudeGamepad-Win/internal/input"
	"github.com/Shio0909/ClaudeGamepad-Win/internal/ui"
)

// App ties together the gamepad reader, state machine, overlay, and tray.
type App struct {
	reader  input.GamepadReader
	manager *engine.Manager
	logger  *log.Logger
}

// New creates an App with the default XInput reader for controller 0.
func New() *App {
	mgr := engine.NewManager()
	mgr.Logf = func(format string, args ...interface{}) {
		log.Printf("[manager] "+format, args...)
	}

	return &App{
		reader:  input.NewXInputReader(0),
		manager: mgr,
		logger:  log.New(os.Stdout, "[ClaudeGamepad] ", log.LstdFlags),
	}
}

// Run starts the gamepad event loop in a background goroutine, then
// blocks on the system tray (main goroutine).
func (a *App) Run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	a.logger.Println("starting Claude Gamepad for Windows")

	// Wire controller callbacks → tray status
	a.manager.OnControllerConnected = func(name string) {
		a.logger.Printf("controller connected: %s", name)
		ui.UpdateTrayStatus(true, name)
	}
	a.manager.OnControllerDisconnected = func() {
		a.logger.Println("controller disconnected")
		ui.UpdateTrayStatus(false, "")
	}

	// ── Gamepad event loop (background goroutine) ──
	go a.gamepadLoop(ctx)

	// ── System tray (main goroutine, blocks) ──
	ui.RunTray(ui.TrayCallbacks{
		OnSettings: func() {
			ui.ShowSettings(a.manager.Config(), func() {
				if err := a.manager.ReloadConfig(); err != nil {
					a.logger.Printf("reload config: %v", err)
				}
			})
		},
		OnQuit: func() {
			a.logger.Println("quitting from tray")
			cancel()
			ui.Quit()
		},
	})

	a.logger.Println("shutdown complete")
	return nil
}

func (a *App) gamepadLoop(ctx context.Context) {
	ticker := time.NewTicker(16 * time.Millisecond) // ~60 Hz
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ev, err := a.reader.Poll()
			if err != nil {
				// XInput DLL not available or read error — keep trying
				continue
			}
			if ev != nil {
				a.manager.HandleEvent(ev)
			}
			a.manager.Tick(time.Now())
		}
	}
}

// Diagnostic prints the current configuration summary.
func (a *App) Diagnostic() string {
	cfg := a.manager.Config()
	return fmt.Sprintf("ClaudeGamepad-Win\n  config: %s\n  combos: %d (%s style)",
		cfg.DebugLabel(), len(cfg.Combos), cfg.ComboStyle)
}
