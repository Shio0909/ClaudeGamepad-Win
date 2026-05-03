package config

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed default.json
var defaultConfigJSON []byte

// ---------------------------------------------------------------------------
// Enums
// ---------------------------------------------------------------------------

// ButtonAction is an assignable button action.
type ButtonAction string

const (
	ActionEnter      ButtonAction = "Enter"
	ActionCtrlC      ButtonAction = "Ctrl+C"
	ActionAccept     ButtonAction = "Accept (y+Enter)"
	ActionReject     ButtonAction = "Reject (n+Enter)"
	ActionTab        ButtonAction = "Tab"
	ActionEscape     ButtonAction = "Escape"
	ActionVoiceInput ButtonAction = "Voice Input"
	ActionPresetMenu ButtonAction = "Preset Menu"
	ActionClear      ButtonAction = "/clear"
	ActionArrowUp    ButtonAction = "Arrow Up (↑)"
	ActionArrowDown  ButtonAction = "Arrow Down (↓)"
	ActionArrowLeft  ButtonAction = "Arrow Left (←)"
	ActionArrowRight ButtonAction = "Arrow Right (→)"
	ActionGuideCombo ButtonAction = "Combo"
	ActionQuit       ButtonAction = "Quit"
	ActionNone       ButtonAction = "None"
)

// ControllerStyle selects between Xbox and PS5 button labels.
type ControllerStyle string

const (
	StyleXbox ControllerStyle = "Xbox"
	StylePS5  ControllerStyle = "PS5"
)

// ComboInput is a single directional/button input in a combo sequence.
type ComboInput string

const (
	InputUp    ComboInput = "↑"
	InputDown  ComboInput = "↓"
	InputLeft  ComboInput = "←"
	InputRight ComboInput = "→"
	InputA     ComboInput = "A"
	InputB     ComboInput = "B"
	InputX     ComboInput = "X"
	InputY     ComboInput = "Y"
)

// ComboStyle determines whether combos use D-pad-only or D-pad+face-button.
type ComboStyle string

const (
	ComboHelldivers ComboStyle = "Helldivers 2"
	ComboFighting   ComboStyle = "Fighting Game"
)

// SpeechEngineType selects the speech recognition backend.
type SpeechEngineType string

const (
	SpeechSystem  SpeechEngineType = "System"
	SpeechWhisper SpeechEngineType = "Whisper (local whisper.cpp)"
)

// ---------------------------------------------------------------------------
// Data types
// ---------------------------------------------------------------------------

// KeyCombo is a keyboard shortcut with modifiers.
// macOS 'command' and 'control' both map to Ctrl on Windows.
type KeyCombo struct {
	Key     string `json:"key"`
	Command bool   `json:"command"` // maps to Ctrl on Windows
	Control bool   `json:"control"` // also Ctrl on Windows
	Option  bool   `json:"option"`  // maps to Alt on Windows
	Shift   bool   `json:"shift"`
}

// IsEmpty returns true if no key is set.
func (k KeyCombo) IsEmpty() bool { return k.Key == "" }

// DisplayString returns a human-readable combo string, e.g. "Ctrl+G".
func (k KeyCombo) DisplayString() string {
	if k.IsEmpty() {
		return ""
	}
	var parts []string
	if k.Command || k.Control {
		parts = append(parts, "Ctrl")
	}
	if k.Option {
		parts = append(parts, "Alt")
	}
	if k.Shift {
		parts = append(parts, "Shift")
	}
	parts = append(parts, strings.ToUpper(k.Key))
	return strings.Join(parts, "+")
}

// QuickPrompts holds the four face-button prompts for a trigger.
type QuickPrompts struct {
	A string `json:"a"`
	B string `json:"b"`
	X string `json:"x"`
	Y string `json:"y"`
}

// ButtonActions maps each controller button to a ButtonAction.
type ButtonActions struct {
	A           ButtonAction `json:"a"`
	B           ButtonAction `json:"b"`
	X           ButtonAction `json:"x"`
	Y           ButtonAction `json:"y"`
	LB          ButtonAction `json:"lb"`
	RB          ButtonAction `json:"rb"`
	Start       ButtonAction `json:"start"`
	Select      ButtonAction `json:"select"`
	StickClick  ButtonAction `json:"stickClick"`
	DpadUp      ButtonAction `json:"dpadUp"`
	DpadDown    ButtonAction `json:"dpadDown"`
	DpadLeft    ButtonAction `json:"dpadLeft"`
	DpadRight   ButtonAction `json:"dpadRight"`
}

// PresetCategory groups prompts by theme.
type PresetCategory struct {
	Name    string   `json:"name"`
	Prompts []string `json:"prompts"`
}

// ComboEntry is one command-combo definition.
type ComboEntry struct {
	Name   string      `json:"name"`
	Inputs []ComboInput `json:"inputs"`
	Prompt string      `json:"prompt"`
	Style  ComboStyle  `json:"style"`
}

// ControllerLabels provides button labels dependent on the controller style.
type ControllerLabels struct {
	Style ControllerStyle
}

// Face button label getters.
func (l ControllerLabels) A() string {
	if l.Style == StyleXbox {
		return "A"
	}
	return "✕"
}
func (l ControllerLabels) B() string {
	if l.Style == StyleXbox {
		return "B"
	}
	return "○"
}
func (l ControllerLabels) X() string {
	if l.Style == StyleXbox {
		return "X"
	}
	return "□"
}
func (l ControllerLabels) Y() string {
	if l.Style == StyleXbox {
		return "Y"
	}
	return "△"
}
func (l ControllerLabels) LT() string {
	if l.Style == StyleXbox {
		return "LT"
	}
	return "L2"
}
func (l ControllerLabels) RT() string {
	if l.Style == StyleXbox {
		return "RT"
	}
	return "R2"
}
func (l ControllerLabels) LB() string {
	if l.Style == StyleXbox {
		return "LB"
	}
	return "L1"
}
func (l ControllerLabels) RB() string {
	if l.Style == StyleXbox {
		return "RB"
	}
	return "R1"
}
func (l ControllerLabels) Start() string {
	if l.Style == StyleXbox {
		return "Start"
	}
	return "Options"
}
func (l ControllerLabels) Select() string {
	if l.Style == StyleXbox {
		return "Select"
	}
	return "Create"
}
func (l ControllerLabels) StickClick() string { return "L3/R3" }

// FaceColor returns an RGB key for face button colours (approximate).
func (l ControllerLabels) FaceColor(key string) string {
	if l.Style == StyleXbox {
		switch key {
		case "a":
			return "#4CAF50" // green
		case "b":
			return "#F44336" // red
		case "x":
			return "#2196F3" // blue
		case "y":
			return "#FF9800" // orange
		}
	}
	// PS5 colours
	switch key {
	case "a":
		return "#2196F3" // cross = blue
	case "b":
		return "#F44336" // circle = red
	case "x":
		return "#E91E63" // square = pink
	case "y":
		return "#4CAF50" // triangle = green
	}
	return "#FFFFFF"
}

// Face returns the face button label for a key.
func (l ControllerLabels) Face(key string) string {
	switch key {
	case "a":
		return l.A()
	case "b":
		return l.B()
	case "x":
		return l.X()
	case "y":
		return l.Y()
	}
	return key
}

// ---------------------------------------------------------------------------
// Top-level config
// ---------------------------------------------------------------------------

// ButtonMapping is the full button-mapping configuration.
type ButtonMapping struct {
	Categories       []PresetCategory           `json:"categories"`
	PresetPrompts    []string                   `json:"presetPrompts"`
	LTPrompts        QuickPrompts               `json:"ltPrompts"`
	RTPrompts        QuickPrompts               `json:"rtPrompts"`
	ButtonActions    ButtonActions              `json:"buttonActions"`
	GuideKeyCombos   map[string][]KeyCombo      `json:"guideKeyCombosMap"`
	ControllerStyle  ControllerStyle            `json:"controllerStyle"`
	ComboStyle       ComboStyle                 `json:"comboStyle"`
	Combos           []ComboEntry               `json:"combos"`
}

// Labels returns the ControllerLabels for the current style.
func (m *ButtonMapping) Labels() ControllerLabels {
	return ControllerLabels{Style: m.ControllerStyle}
}

// AllPrompts returns a flattened list of all preset prompts.
func (m *ButtonMapping) AllPrompts() []string {
	var result []string
	for _, cat := range m.Categories {
		result = append(result, cat.Prompts...)
	}
	return result
}

// ParseMapping parses a JSON config into a ButtonMapping.
func ParseMapping(data []byte) (*ButtonMapping, error) {
	m := &ButtonMapping{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	return m, nil
}

// DefaultMapping returns the factory-default button mapping.
func DefaultMapping() *ButtonMapping {
	m := &ButtonMapping{}
	if err := json.Unmarshal(defaultConfigJSON, m); err != nil {
		panic("failed to parse embedded default config: " + err.Error())
	}
	return m
}

// ---------------------------------------------------------------------------
// Speech settings
// ---------------------------------------------------------------------------

// SpeechSettings is the voice-configuration model.
type SpeechSettings struct {
	EngineType  SpeechEngineType `json:"engineType"`
	WhisperModel string          `json:"whisperModel"`
	LLMEnabled   bool            `json:"llmEnabled"`
	LLMAPIURL    string          `json:"llmAPIURL"`
	LLMAPIKey    string          `json:"llmAPIKey"`
	LLMModel     string          `json:"llmModel"`
}

// DefaultSpeechSettings returns the factory-default speech settings.
func DefaultSpeechSettings() *SpeechSettings {
	return &SpeechSettings{
		EngineType:   SpeechSystem,
		WhisperModel: "ggml-large-v3.bin",
		LLMEnabled:   false,
		LLMAPIURL:    "http://localhost:11434/v1",
		LLMAPIKey:    "",
		LLMModel:     "qwen2.5:7b",
	}
}

// Validate checks for obviously misconfigured fields.
func (s *SpeechSettings) Validate() []string {
	var issues []string
	if s.LLMEnabled {
		if s.LLMAPIURL == "" {
			issues = append(issues, "LLM API URL is empty")
		}
		if s.LLMModel == "" {
			issues = append(issues, "LLM model is empty")
		}
	}
	return issues
}

// String formats the engine type for display.
func (e SpeechEngineType) String() string { return string(e) }

// String formats a combo input for display, optionally using controller labels.
func (c ComboInput) DisplayLabel(l ControllerLabels) string {
	switch c {
	case InputUp:
		return "↑"
	case InputDown:
		return "↓"
	case InputLeft:
		return "←"
	case InputRight:
		return "→"
	case InputA:
		return l.Face("a")
	case InputB:
		return l.Face("b")
	case InputX:
		return l.Face("x")
	case InputY:
		return l.Face("y")
	}
	return string(c)
}

// DirectionsOnly returns true if the combo entry contains only directional inputs.
func (e *ComboEntry) DirectionsOnly() bool {
	for _, ci := range e.Inputs {
		switch ci {
		case InputUp, InputDown, InputLeft, InputRight:
			continue
		default:
			return false
		}
	}
	return true
}

// Validate returns a list of issues with the combo entry, if any.
func (e *ComboEntry) Validate() []string {
	var issues []string
	if e.Name == "" {
		issues = append(issues, "combo name is empty")
	}
	if len(e.Inputs) == 0 {
		issues = append(issues, "combo has no inputs")
	}
	if e.Prompt == "" {
		issues = append(issues, "combo prompt is empty")
	}
	if e.Style == ComboHelldivers && !e.DirectionsOnly() {
		issues = append(issues, "Helldivers style only supports directional inputs")
	}
	return issues
}

// FindPrefixConflicts detects combos that are prefixes of other combos.
func FindPrefixConflicts(combos []ComboEntry) map[string][]string {
	conflicts := make(map[string][]string)
	for i, a := range combos {
		for j, b := range combos {
			if i == j || a.Style != b.Style {
				continue
			}
			if len(a.Inputs) < len(b.Inputs) && prefixMatch(a.Inputs, b.Inputs) {
				conflicts[a.Name] = append(conflicts[a.Name], b.Name)
			}
		}
	}
	return conflicts
}

func prefixMatch(shorter, longer []ComboInput) bool {
	if len(shorter) >= len(longer) {
		return false
	}
	for i := range shorter {
		if shorter[i] != longer[i] {
			return false
		}
	}
	return true
}

// DebugLabel returns a short debug string for the mapping.
func (m *ButtonMapping) DebugLabel() string {
	return fmt.Sprintf("%s style, %d combos, %d preset prompts",
		m.ControllerStyle, len(m.Combos), len(m.PresetPrompts))
}
