// Package engine implements the central coordinator and state machine for
// ClaudeGamepad-Win.  It mirrors GamepadManager.swift from the original
// macOS ClaudeGamepad project.
package engine

import (
	"fmt"
	"sync"
	"time"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/config"
	"github.com/Shio0909/ClaudeGamepad-Win/internal/input"
	"github.com/Shio0909/ClaudeGamepad-Win/internal/ui"
)

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const (
	triggerThreshold = 0.3   // value > this means trigger is "held"
	stickDeadzone    = 0.4   // stick values below this are ignored
	scrollThrottle   = 0.12   // seconds between scroll events
	comboTimeout     = 3.0    // seconds before combo buffer resets
	staleThreshold   = 0.01   // below this, stick is "resting" (ignore)

	voiceTimeoutShort = 15    // seconds for system speech
	voiceTimeoutLong  = 30    // seconds max recording
)

// ---------------------------------------------------------------------------
// Mode flags
// ---------------------------------------------------------------------------

// Mode tracks the current input mode of the controller.
type Mode uint8

const (
	ModeNormal    Mode = iota // default — execute mapped actions
	ModeCommand               // LT+RT held — combo input
	ModeVoice                 // L3/R3 pressed — voice recording
	ModePreset                // Start pressed — preset menu
)

func (m Mode) String() string {
	switch m {
	case ModeNormal:
		return "normal"
	case ModeCommand:
		return "command"
	case ModeVoice:
		return "voice"
	case ModePreset:
		return "preset"
	default:
		return "unknown"
	}
}

// ---------------------------------------------------------------------------
// Manager
// ---------------------------------------------------------------------------

// Manager is the central coordinator.  It reads gamepad events, runs the
// state machine, routes actions to the keyboard simulator, and orchestrates
// the voice-input pipeline.
type Manager struct {
	mu sync.Mutex

	// Configuration (atomic reads via pointer swap)
	cfg  *config.ButtonMapping
	scfg *config.SpeechSettings

	// Subsystems
	keys    *input.Keyboard
	overlay *ui.Overlay

	// Controller state
	ltHeld       bool
	rtHeld       bool
	lastLeftX    float64
	lastLeftY    float64
	lastScrollAt time.Time

	// Mode
	mode         Mode
	stickyMode   bool // true during hold-to-exit modes (command, voice)
	comboBuffer  []config.ComboInput
	comboDeadline time.Time
	presetIndex  int

	// Voice
	lastTranscription string

	// Preset menu scroll ticking
	lastPresetScroll time.Time

	// Callbacks
	OnControllerConnected    func(name string)
	OnControllerDisconnected func()

	// Debug hook
	Logf func(format string, args ...interface{})
}

// NewManager creates a Manager with default config loaded from disk.
func NewManager() *Manager {
	cfg, _ := config.LoadConfig()
	scfg := config.LoadSpeechSettings()
	m := &Manager{
		cfg:     cfg,
		scfg:    scfg,
		keys:    input.NewKeyboard(),
		overlay: ui.NewOverlay(),
		mode:    ModeNormal,
	}
	return m
}

// SetOverlay replaces the overlay instance (mostly for testing).
func (m *Manager) SetOverlay(o *ui.Overlay) { m.overlay = o }

// Config returns a copy of the current config.
func (m *Manager) Config() *config.ButtonMapping {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := *m.cfg
	return &c
}

// ReloadConfig re-reads config from disk and applies it.
func (m *Manager) ReloadConfig() error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
	if m.Logf != nil {
		m.Logf("config reloaded: %s", cfg.DebugLabel())
	}
	return nil
}

// ReloadSpeechSettings re-reads speech settings from disk.
func (m *Manager) ReloadSpeechSettings() error {
	scfg := config.LoadSpeechSettings()
	m.mu.Lock()
	m.scfg = scfg
	m.mu.Unlock()
	return nil
}

// HandleEvent routes a raw gamepad event through the state machine.
func (m *Manager) HandleEvent(ev input.Event) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch e := ev.(type) {
	case input.ControllerEvent:
		if e.Connected {
			if m.OnControllerConnected != nil {
				m.OnControllerConnected(e.Name)
			}
		} else {
			if m.OnControllerDisconnected != nil {
				m.OnControllerDisconnected()
			}
		}

	case input.ButtonEvent:
		if e.Pressed {
			m.onButtonPress(e.Button)
		}

	case input.AxisEvent:
		m.onAxisMotion(e.Axis, e.Value)
	}
}

// Tick is called periodically (e.g. 60 Hz from the game loop) so the
// manager can run deadline-based cleanup (combo timeout, overlay fade).
func (m *Manager) Tick(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Combo buffer timeout
	if m.mode == ModeCommand && !m.comboDeadline.IsZero() && now.After(m.comboDeadline) {
		m.exitCommandMode()
	}
}

// ---------------------------------------------------------------------------
// Button dispatch
// ---------------------------------------------------------------------------

func (m *Manager) onButtonPress(btn input.Button) {
	m.logf("btn %d", btn)

	switch btn {
	case input.BtnA:
		m.onFaceButton("a")
	case input.BtnB:
		m.onFaceButton("b")
	case input.BtnX:
		m.onFaceButton("x")
	case input.BtnY:
		m.onFaceButton("y")
	case input.BtnLB:
		m.onShoulder("lb")
	case input.BtnRB:
		m.onShoulder("rb")
	case input.BtnStart:
		m.onStart()
	case input.BtnBack:
		m.onSelect()
	case input.BtnLS, input.BtnRS:
		m.onStickClick()
	case input.BtnUp:
		m.onDpad(config.InputUp)
	case input.BtnDown:
		m.onDpad(config.InputDown)
	case input.BtnLeft:
		m.onDpad(config.InputLeft)
	case input.BtnRight:
		m.onDpad(config.InputRight)
	}
}

// Face button routing — priority-decreasing state checks.
func (m *Manager) onFaceButton(face string) {
	act := m.cfg.ButtonActions
	var ltPrompt, rtPrompt string
	switch face {
	case "a":
		ltPrompt, rtPrompt = m.cfg.LTPrompts.A, m.cfg.RTPrompts.A
	case "b":
		ltPrompt, rtPrompt = m.cfg.LTPrompts.B, m.cfg.RTPrompts.B
	case "x":
		ltPrompt, rtPrompt = m.cfg.LTPrompts.X, m.cfg.RTPrompts.X
	case "y":
		ltPrompt, rtPrompt = m.cfg.LTPrompts.Y, m.cfg.RTPrompts.Y
	}

	action := buttonActionForFace(act, face)
	comboInput := faceToComboInput(face)

	// 1. Command mode → combo buffer
	if m.mode == ModeCommand {
		m.comboAppend(comboInput)
		return
	}

	// 2. Voice mode → confirm / cancel
	if m.mode == ModeVoice {
		if action == config.ActionEnter {
			m.confirmVoice()
		} else if action == config.ActionCtrlC {
			m.cancelVoice()
		}
		return
	}

	// 3. Preset menu → select / cancel
	if m.mode == ModePreset {
		if action == config.ActionEnter {
			prompts := m.cfg.AllPrompts()
			if m.presetIndex >= 0 && m.presetIndex < len(prompts) {
				prompt := prompts[m.presetIndex]
				m.mode = ModeNormal
				m.stickyMode = false
				m.overlay.Hide()
				_ = m.keys.TypeString(prompt)
				m.overlay.ShowMessage(fmt.Sprintf("Sent: %s", prompt), 2*time.Second)
			}
		} else if action == config.ActionCtrlC {
			m.mode = ModeNormal
			m.stickyMode = false
			m.overlay.Hide()
			m.overlay.ShowMessage("Menu cancelled", 1*time.Second)
		}
		return
	}

	// 4. LT / RT modifier → quick prompt
	if m.ltHeld && ltPrompt != "" {
		m.overlay.ShowMessage(fmt.Sprintf("%s", ltPrompt), 2*time.Second)
		_ = m.keys.TypeString(ltPrompt)
		return
	}
	if m.rtHeld && rtPrompt != "" {
		m.overlay.ShowMessage(fmt.Sprintf("%s", rtPrompt), 2*time.Second)
		_ = m.keys.TypeString(rtPrompt)
		return
	}

	// 5. Normal mode → execute mapped action
	m.executeAction(action, nil)
}

// Shoulder buttons
func (m *Manager) onShoulder(side string) {
	switch side {
	case "lb":
		m.executeAction(m.cfg.ButtonActions.LB, m.cfg.GuideKeyCombos["lb"])
	case "rb":
		m.executeAction(m.cfg.ButtonActions.RB, m.cfg.GuideKeyCombos["rb"])
	}
}

// Start button → toggle preset menu
func (m *Manager) onStart() {
	act := m.cfg.ButtonActions.Start
	if act == config.ActionGuideCombo {
		combos := m.cfg.GuideKeyCombos["start"]
		if len(combos) > 0 {
			m.keys.PressComboSequence(combos)
		}
		return
	}
	if m.mode == ModePreset {
		m.mode = ModeNormal
		m.stickyMode = false
		m.overlay.Hide()
		return
	}
	m.mode = ModePreset
	m.stickyMode = true
	m.presetIndex = 0
	prompts := m.cfg.AllPrompts()
	m.overlay.ShowPresetMenu(prompts, m.presetIndex)
}

// Select button
func (m *Manager) onSelect() {
	act := m.cfg.ButtonActions.Select
	// Safety: LT+RT+Select = quit
	if m.ltHeld && m.rtHeld {
		m.overlay.ShowMessage("Quitting…", 1*time.Second)
		// The app orchestrator handles actual exit
		return
	}
	m.executeAction(act, m.cfg.GuideKeyCombos["select"])
}

// Stick click → voice input toggle
func (m *Manager) onStickClick() {
	if m.mode == ModeVoice {
		m.cancelVoice()
		return
	}
	m.startVoice()
}

// D-pad in normal mode → arrows; in preset menu → navigate; in command mode → combo
func (m *Manager) onDpad(ci config.ComboInput) {
	// Command mode — feed to combo buffer
	if m.mode == ModeCommand {
		if m.cfg.ComboStyle == config.ComboHelldivers ||
			(ci == config.InputUp || ci == config.InputDown || ci == config.InputLeft || ci == config.InputRight) {
			m.comboAppend(ci)
		}
		return
	}

	// Preset menu — navigate
	if m.mode == ModePreset {
		prompts := m.cfg.AllPrompts()
		n := len(prompts)
		if n == 0 {
			return
		}
		// Throttle rapid scrolling
		now := time.Now()
		if now.Sub(m.lastPresetScroll) < 150*time.Millisecond {
			return
		}
		m.lastPresetScroll = now

		switch ci {
		case config.InputUp:
			m.presetIndex = (m.presetIndex - 1 + n) % n
		case config.InputDown:
			m.presetIndex = (m.presetIndex + 1) % n
		default:
			return
		}
		m.overlay.ShowPresetMenu(prompts, m.presetIndex)
		return
	}

	// Normal / modifier — arrow is already mapped as a button action
	switch ci {
	case config.InputUp:
		m.executeAction(m.cfg.ButtonActions.DpadUp, nil)
	case config.InputDown:
		m.executeAction(m.cfg.ButtonActions.DpadDown, nil)
	case config.InputLeft:
		m.executeAction(m.cfg.ButtonActions.DpadLeft, nil)
	case config.InputRight:
		m.executeAction(m.cfg.ButtonActions.DpadRight, nil)
	}
}

// ---------------------------------------------------------------------------
// Axis motion (triggers + sticks)
// ---------------------------------------------------------------------------

func (m *Manager) onAxisMotion(axis input.Axis, value float64) {
	switch axis {
	case input.AxisLT:
		m.onTriggerChanged(true, value)
	case input.AxisRT:
		m.onTriggerChanged(false, value)
	case input.AxisLX, input.AxisLY:
		m.onLeftStick()
	}
}

func (m *Manager) onTriggerChanged(isLT bool, value float64) {
	held := value > triggerThreshold
	wasLT := m.ltHeld
	wasRT := m.rtHeld

	if isLT {
		m.ltHeld = held
	} else {
		m.rtHeld = held
	}

	bothNow := m.ltHeld && m.rtHeld
	bothBefore := wasLT && wasRT

	// LT+RT together → enter command mode
	if bothNow && !bothBefore {
		m.enterCommandMode()
		return
	}

	// Leaving command mode (one trigger released)
	if !bothNow && bothBefore && m.mode == ModeCommand {
		m.exitCommandMode()
		// Show remaining trigger's prompt sheet
		if m.ltHeld {
			m.overlay.ShowPromptSheet(m.cfg.Labels().LT(), m.cfg)
		} else if m.rtHeld {
			m.overlay.ShowPromptSheet(m.cfg.Labels().RT(), m.cfg)
		}
		return
	}

	// Single trigger → show cheat sheet
	if m.mode != ModeCommand {
		if held && !bothNow {
			if isLT && !wasLT {
				m.overlay.ShowPromptSheet(m.cfg.Labels().LT(), m.cfg)
			} else if !isLT && !wasRT {
				m.overlay.ShowPromptSheet(m.cfg.Labels().RT(), m.cfg)
			}
		}
		// Both triggers released → hide
		if !m.ltHeld && !m.rtHeld && (wasLT || wasRT) {
			m.overlay.FadeOut()
		}
	}
}

func (m *Manager) onLeftStick() {
	// Scrolling is handled by the original macOS app via CGEvent scroll events.
	// We could implement wheel events here if needed, but it's lower priority.
	// For now, the left stick is mapped to arrow keys via the cross-shaped threshold
	// detection (which the XInput reader doesn't fully support yet).
}

// ---------------------------------------------------------------------------
// Command mode
// ---------------------------------------------------------------------------

func (m *Manager) enterCommandMode() {
	m.mode = ModeCommand
	m.stickyMode = true
	m.comboBuffer = nil
	m.comboDeadline = time.Now().Add(comboTimeout * time.Second)
	m.overlay.ShowCommandMode(nil, m.cfg)
}

func (m *Manager) exitCommandMode() {
	m.mode = ModeNormal
	m.stickyMode = false
	m.comboBuffer = nil
	m.comboDeadline = time.Time{}
	m.overlay.FadeOut()
}

func (m *Manager) comboAppend(ci config.ComboInput) {
	active := combosForStyle(m.cfg.Combos, m.cfg.ComboStyle)
	m.comboBuffer = append(m.comboBuffer, ci)

	// Exact match?
	for _, c := range active {
		if comboInputsEqual(c.Inputs, m.comboBuffer) {
			m.exitCommandMode()
			m.overlay.ShowMessage(fmt.Sprintf("%s: %s", c.Name, c.Prompt), 2*time.Second)
			_ = m.keys.TypeString(c.Prompt)
			return
		}
	}

	// Partial match?
	hasPartial := false
	for _, c := range active {
		if len(c.Inputs) > len(m.comboBuffer) && comboInputsEqual(c.Inputs[:len(m.comboBuffer)], m.comboBuffer) {
			hasPartial = true
			break
		}
	}

	if hasPartial {
		m.comboDeadline = time.Now().Add(comboTimeout * time.Second)
		m.overlay.ShowCommandMode(m.comboBuffer, m.cfg)
	} else {
		m.overlay.ShowMessage("Unknown combo", 500*time.Millisecond)
		time.Sleep(500 * time.Millisecond)
		if m.mode == ModeCommand {
			m.comboBuffer = nil
			m.overlay.ShowCommandMode(nil, m.cfg)
		}
	}
}

// ---------------------------------------------------------------------------
// Voice
// ---------------------------------------------------------------------------

func (m *Manager) startVoice() {
	m.mode = ModeVoice
	m.stickyMode = true
	m.lastTranscription = ""
	m.overlay.ShowListening()
	m.logf("voice: listening started (engine=%s)", m.scfg.EngineType)
}

func (m *Manager) confirmVoice() {
	m.mode = ModeNormal
	m.stickyMode = false
	m.overlay.Hide()

	if m.lastTranscription != "" {
		m.overlay.ShowMessage(fmt.Sprintf("Sent: %s", m.lastTranscription), 2*time.Second)
		_ = m.keys.PasteString(m.lastTranscription)
	}
}

func (m *Manager) cancelVoice() {
	m.mode = ModeNormal
	m.stickyMode = false
	m.lastTranscription = ""
	m.overlay.Hide()
	m.overlay.ShowMessage("Voice cancelled", 1*time.Second)
}

// OnSpeechResult is called by the speech engine when recognition completes.
func (m *Manager) OnSpeechResult(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.lastTranscription = text
	m.overlay.ShowTranscription(text, m.cfg.Labels())
}

// OnAudioLevel is called by the speech engine for waveform updates.
func (m *Manager) OnAudioLevel(level float64) {
	m.overlay.UpdateAudioLevel(level)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// executeAction dispatches a ButtonAction.  Voice/combo/preset/menu actions
// are handled elsewhere; here we handle keyboard-level actions.
func (m *Manager) executeAction(action config.ButtonAction, guideCombos []config.KeyCombo) {
	switch action {
	case config.ActionGuideCombo:
		if len(guideCombos) > 0 {
			m.keys.PressComboSequence(guideCombos)
		}
	case config.ActionQuit:
		m.overlay.ShowMessage("Quitting…", 1*time.Second)
	default:
		m.keys.ExecuteAction(action)
	}
}

func buttonActionForFace(act config.ButtonActions, face string) config.ButtonAction {
	switch face {
	case "a":
		return act.A
	case "b":
		return act.B
	case "x":
		return act.X
	case "y":
		return act.Y
	}
	return config.ActionNone
}

func faceToComboInput(face string) config.ComboInput {
	switch face {
	case "a":
		return config.InputA
	case "b":
		return config.InputB
	case "x":
		return config.InputX
	case "y":
		return config.InputY
	}
	return config.InputA
}

func combosForStyle(all []config.ComboEntry, style config.ComboStyle) []config.ComboEntry {
	var out []config.ComboEntry
	for _, c := range all {
		if c.Style == style {
			out = append(out, c)
		}
	}
	return out
}

func comboInputsEqual(a, b []config.ComboInput) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *Manager) logf(format string, args ...interface{}) {
	if m.Logf != nil {
		m.Logf(format, args...)
	}
}
