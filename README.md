# Claude Gamepad for Windows

Control [Claude Code](https://claude.ai/claude-code) with an Xbox controller on Windows. Lean back, vibe code from your couch.

## Quick Start

```powershell
# Download the latest release or build from source:
go build -o claudegamepad.exe ./cmd/claudegamepad/
.\claudegamepad.exe
```

Connect your Xbox controller, focus your Claude Code terminal, and start coding.

## Default Button Mapping

| Button (Xbox) | Action |
|---------------|--------|
| A | Enter (confirm) |
| B | Ctrl+C (interrupt) |
| X | Accept (y + Enter) |
| Y | Reject (n + Enter) |
| D-pad | Arrow keys |
| LB | `Ctrl+G` (open overlay) |
| RB | Escape |
| L3 / R3 Press | Voice input (speech-to-text) |
| Start | Toggle preset menu |
| Select | `Ctrl+T` (new tab) |
| LT + Face | Quick prompt (configurable) |
| RT + Face | Quick prompt (configurable) |
| LT+RT | Command mode (combo input) |
| LT+RT+Select | Quit |

## Features

- **System tray app** — runs in background, tray icon
- **XInput native** — zero dependencies for Xbox controllers
- **Full button mapping** — every button configurable via JSON
- **Voice input** — press L3/R3 to speak, text pasted to terminal
- **Quick prompts** — LT/RT + face button sends preset prompts
- **Command combos** — Hold LT+RT for Helldivers 2 / fighting game style combos
- **Preset menu** — Start button opens D-pad-navigable prompt list
- **Floating HUD** — transparent overlay shows feedback and waveform
- **Single .exe** — `go build` produces one binary, no runtime needed

## Configuration

Edit `%APPDATA%/ClaudeGamepad/config.json` (open from tray → Settings). All mappings, prompts, combos, and controller style (Xbox/PS5) are customizable.

## Build from Source

```powershell
git clone https://github.com/Shio0909/ClaudeGamepad-Win.git
cd ClaudeGamepad-Win
go build -ldflags="-s -w" -o claudegamepad.exe ./cmd/claudegamepad/
```

Requirements: Go 1.24+, Windows 10/11.

## Voice Input

Press **L3 or R3** (stick click) to start voice input. The HUD shows a waveform while listening. Speak your prompt — text is automatically pasted to the terminal.

For higher quality offline recognition, install [whisper.cpp](https://github.com/ggerganov/whisper.cpp) and configure in speech settings.

## License

MIT — based on the original [ClaudeGamepad](https://github.com/xargin/ClaudeGamepad) for macOS.
