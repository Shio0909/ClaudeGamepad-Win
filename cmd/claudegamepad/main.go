// Claude Gamepad for Windows
//
// Control Claude Code with a game controller on Windows.
// Connects via XInput (Xbox controllers built-in, zero dependencies).
// Supports voice input triggered by a controller button (default L3/R3).
//
//	Usage:
//	  claudegamepad          start with system tray
//	  claudegamepad -v       print version and diagnostic info
//	  claudegamepad -h       show help
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/app"
)

var version = "dev"

func main() {
	verbose := flag.Bool("v", false, "print version and diagnostic info")
	flag.Parse()

	if *verbose {
		a := app.New()
		fmt.Println(a.Diagnostic())
		fmt.Printf("  version: %s\n", version)
		os.Exit(0)
	}

	a := app.New()
	if err := a.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
