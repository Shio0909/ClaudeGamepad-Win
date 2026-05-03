//go:build windows

// Package ui provides the floating HUD overlay, system tray icon, and
// settings GUI for ClaudeGamepad-Win.
package ui

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/config"
)

// ---------------------------------------------------------------------------
// Win32 constants and types
// ---------------------------------------------------------------------------

const (
	wsExTopmost     = 0x00000008
	wsExLayered     = 0x00080000
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsPopup         = 0x80000000

	lwaAlpha     = 0x00000002
	lwaColorKey  = 0x00000001

	smCxScreen = 0
	smCyScreen = 1

	colorWindow = 5
)

var (
	user32                          = windows.NewLazySystemDLL("user32.dll")
	kernel32                        = windows.NewLazySystemDLL("kernel32.dll")
	gdi32                           = windows.NewLazySystemDLL("gdi32.dll")

	procDefWindowProc         = user32.NewProc("DefWindowProcW")
	procRegisterClassEx       = user32.NewProc("RegisterClassExW")
	procCreateWindowEx        = user32.NewProc("CreateWindowExW")
	procShowWindow            = user32.NewProc("ShowWindow")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procUpdateLayeredWindow   = user32.NewProc("UpdateLayeredWindow")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procGetDC                 = user32.NewProc("GetDC")
	procReleaseDC             = user32.NewProc("ReleaseDC")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procGetSysColorBrush      = user32.NewProc("GetSysColorBrush")
	procFillRect              = user32.NewProc("FillRect")
	procSetBkColor            = gdi32.NewProc("SetBkColor")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procTextOutW              = gdi32.NewProc("TextOutW")
	procCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procDrawTextW             = user32.NewProc("DrawTextW")
)

// ---------------------------------------------------------------------------
// Overlay window
// ---------------------------------------------------------------------------

// Overlay is a transparent, always-on-top, click-through floating HUD
// window.  It mirrors OverlayPanel.swift from the macOS ClaudeGamepad.
type Overlay struct {
	mu        sync.Mutex
	hwnd      windows.HWND
	visible   bool
	width     int32
	height    int32

	// Current content
	state     overlayState
	message   string
	label1    string
	label2    string
	level     float64 // audio level for waveform

	// Auto-hide
	hideAt    time.Time
	hideTimer *time.Timer

	// Prompt sheet
	promptLabel  string
	promptA      string
	promptB      string
	promptX      string
	promptY      string
	labels       config.ControllerLabels

	// Preset menu
	presetItems  []string
	presetIdx    int

	// Command mode
	comboInputs  []config.ComboInput
	comboEntries []config.ComboEntry
	comboStyle   config.ComboStyle
}

type overlayState int

const (
	stateHidden overlayState = iota
	stateMessage
	stateListening
	stateTranscription
	statePromptSheet
	statePresetMenu
	stateCommandMode
)

// NewOverlay creates the transparent popup window.
func NewOverlay() *Overlay {
	o := &Overlay{
		width:  420,
		height: 130,
		labels: config.ControllerLabels{},
	}
	o.createWindow()
	return o
}

func (o *Overlay) createWindow() {
	r, _, _ := kernel32.NewProc("GetModuleHandleW").Call()
	instance := windows.Handle(r)

	className := windows.StringToUTF16Ptr("ClaudeGamepadOverlay")

	// Manually define WNDCLASSEX to avoid version-dependent x/sys/windows types.
	type wndClassEx struct {
		Size       uint32
		Style      uint32
		WndProc    uintptr
		ClsExtra   int32
		WndExtra   int32
		Instance   windows.Handle
		Icon       windows.Handle
		Cursor     windows.Handle
		Background windows.Handle
		MenuName   *uint16
		ClassName  *uint16
		IconSm     windows.Handle
	}
	var wc wndClassEx
	wc.Size = uint32(unsafe.Sizeof(wc))
	wc.WndProc = windows.NewCallback(o.wndProc)
	wc.Instance = instance
	wc.ClassName = className

	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	exStyle := uint32(wsExTopmost | wsExLayered | wsExTransparent | wsExToolWindow)
	style := uint32(wsPopup)

	o.hwnd = windows.HWND(0)
	procCreateWindowEx.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Claude Gamepad HUD"))),
		uintptr(style),
		0, 0, uintptr(o.width), uintptr(o.height),
		0, 0, uintptr(instance), 0,
	)
}

func (o *Overlay) wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case 0x000F: // WM_PAINT
		o.paint(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// ---------------------------------------------------------------------------
// Public methods
// ---------------------------------------------------------------------------

// ShowMessage displays a brief text message that auto-hides after d.
func (o *Overlay) ShowMessage(text string, d time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = stateMessage
	o.message = text
	o.hideAt = time.Now().Add(d)
	o.show()
	o.invalidate()

	if o.hideTimer != nil {
		o.hideTimer.Stop()
	}
	o.hideTimer = time.AfterFunc(d, func() {
		o.mu.Lock()
		if o.state == stateMessage {
			o.FadeOut()
		}
		o.mu.Unlock()
	})
}

// ShowListening shows the voice-recording UI with waveform.
func (o *Overlay) ShowListening() {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = stateListening
	o.message = "Listening..."
	o.label1 = ""
	o.label2 = ""
	o.show()
	o.invalidate()
}

// ShowTranscription shows the recognised text with confirm/cancel hints.
func (o *Overlay) ShowTranscription(text string, labels config.ControllerLabels) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = stateTranscription
	o.message = text
	o.labels = labels
	o.label1 = labels.Face("a") + " = Confirm"
	o.label2 = labels.Face("b") + " = Cancel"
	o.show()
	o.invalidate()
}

// ShowPromptSheet shows the LT/RT quick-prompt cheat sheet.
func (o *Overlay) ShowPromptSheet(triggerLabel string, cfg *config.ButtonMapping) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = statePromptSheet
	o.promptLabel = triggerLabel
	o.labels = cfg.Labels()

	if triggerLabel == cfg.Labels().LT() || triggerLabel == "LT" || triggerLabel == "L2" {
		o.promptA = trimPrompt(cfg.LTPrompts.A)
		o.promptB = trimPrompt(cfg.LTPrompts.B)
		o.promptX = trimPrompt(cfg.LTPrompts.X)
		o.promptY = trimPrompt(cfg.LTPrompts.Y)
	} else {
		o.promptA = trimPrompt(cfg.RTPrompts.A)
		o.promptB = trimPrompt(cfg.RTPrompts.B)
		o.promptX = trimPrompt(cfg.RTPrompts.X)
		o.promptY = trimPrompt(cfg.RTPrompts.Y)
	}

	o.show()
	o.invalidate()
}

// ShowPresetMenu shows the preset-prompt list.
func (o *Overlay) ShowPresetMenu(items []string, idx int) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = statePresetMenu
	o.presetItems = items
	o.presetIdx = idx
	o.show()
	o.invalidate()
}

// ShowCommandMode shows the combo input HUD.
func (o *Overlay) ShowCommandMode(inputs []config.ComboInput, cfg *config.ButtonMapping) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.state = stateCommandMode
	o.comboInputs = append([]config.ComboInput(nil), inputs...)
	active := combosForStyle(cfg.Combos, cfg.ComboStyle)
	o.comboEntries = active
	o.comboStyle = cfg.ComboStyle
	o.labels = cfg.Labels()
	o.show()
	o.invalidate()
}

// UpdateAudioLevel sets the waveform magnitude (0-1).
func (o *Overlay) UpdateAudioLevel(level float64) {
	o.mu.Lock()
	o.level = math.Min(level, 1.0)
	shouldPaint := o.state == stateListening && o.visible
	o.mu.Unlock()
	if shouldPaint {
		o.invalidate()
	}
}

// FadeOut hides the overlay with an animated fade (currently instant).
func (o *Overlay) FadeOut() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.hide()
}

// Hide immediately hides the overlay.
func (o *Overlay) Hide() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.hide()
}

// Close destroys the window.
func (o *Overlay) Close() {
	if o.hwnd != 0 {
		procDestroyWindow.Call(uintptr(o.hwnd))
		o.hwnd = 0
	}
}

// ---------------------------------------------------------------------------
// Internal
// ---------------------------------------------------------------------------

func (o *Overlay) show() {
	if o.hwnd != 0 {
		procShowWindow.Call(uintptr(o.hwnd), 5) // SW_SHOW
		o.visible = true
		o.centerOnScreen()
		// Make semi-transparent (200 alpha)
		procSetLayeredWindowAttributes.Call(uintptr(o.hwnd), 0, 200, lwaAlpha)
	}
}

func (o *Overlay) hide() {
	if o.hwnd != 0 {
		procShowWindow.Call(uintptr(o.hwnd), 0) // SW_HIDE
		o.visible = false
	}
	if o.hideTimer != nil {
		o.hideTimer.Stop()
		o.hideTimer = nil
	}
}

func (o *Overlay) centerOnScreen() {
	w, _, _ := procGetSystemMetrics.Call(smCxScreen)
	_, h, _ := procGetSystemMetrics.Call(smCyScreen)
	x := (int32(w) - o.width) / 2
	y := int32(h) - 180
	procSetLayeredWindowAttributes.Call(
		uintptr(o.hwnd), 0, 200, lwaAlpha,
	)
	// We can't easily move a layered window with SetWindowPos without the full struct,
	// so position is set at creation time.  For now the window is centred via
	// the initial CreateWindowEx call — re-create on show if needed.
	_ = x
	_ = y
}

func (o *Overlay) invalidate() {
	if o.hwnd != 0 {
		procInvalidateRect.Call(uintptr(o.hwnd), 0, 1) // TRUE = erase
	}
}

// ---------------------------------------------------------------------------
// GDI painting
// ---------------------------------------------------------------------------

func (o *Overlay) paint(hwnd windows.HWND) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.visible {
		return
	}

	hdc, _, _ := procGetDC.Call(uintptr(hwnd))
	if hdc == 0 {
		return
	}
	defer procReleaseDC.Call(uintptr(hwnd), hdc)

	// Background — dark rounded card
	bgBrush, _, _ := procCreateSolidBrush.Call(0x001E1A28) // #1a1e28
	defer procDeleteObject.Call(bgBrush)

	var rect struct {
		left, top, right, bottom int32
	}
	rect.left = 0
	rect.top = 0
	rect.right = o.width
	rect.bottom = o.height

	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), bgBrush)

	// Text colour — light
	procSetBkColor.Call(hdc, 0x001E1A28)  // transparent bg
	procSetTextColor.Call(hdc, 0x00E8E8F0) // #f0e8e8

	// Simple font (use system default for now — TODO: CreateFont for sizing)
	fontHeight := int32(22)
	font, _, _ := procCreateFontW.Call(
		uintptr(fontHeight), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
	)
	if font != 0 {
		procSelectObject.Call(hdc, font)
		defer procDeleteObject.Call(font)
	}

	switch o.state {
	case stateMessage:
		o.paintText(hdc, o.message, 20, 20, o.width-40, fontHeight+10)

	case stateListening:
		o.paintText(hdc, "  Listening...", 20, 20, o.width-40, fontHeight+10)
		o.paintWaveform(hdc, 20, 60, o.width-40, 30)

	case stateTranscription:
		o.paintText(hdc, o.message, 20, 20, o.width-40, fontHeight+10)
		smallFont, _, _ := procCreateFontW.Call(
			16, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
		)
		if smallFont != 0 {
			procSelectObject.Call(hdc, smallFont)
			defer procDeleteObject.Call(smallFont)
		}
		procSetTextColor.Call(hdc, 0x0068C8A0) // green-ish accent
		o.paintText(hdc, o.label1, 20, 70, o.width/2-20, 20)
		procSetTextColor.Call(hdc, 0x006060F0) // red-ish
		o.paintText(hdc, o.label2, o.width/2+10, 70, o.width/2-20, 20)

	case statePromptSheet:
		title := fmt.Sprintf("%s Quick Prompts", o.promptLabel)
		o.paintText(hdc, title, 20, 10, o.width-40, 24)
		smFont, _, _ := procCreateFontW.Call(
			14, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
		)
		if smFont != 0 {
			procSelectObject.Call(hdc, smFont)
			defer procDeleteObject.Call(smFont)
		}
		rowH := int32(22)
		y := int32(40)
		o.paintText(hdc, fmt.Sprintf("%s  %s", o.labels.Face("a"), o.promptA), 20, y, o.width/2-20, rowH)
		o.paintText(hdc, fmt.Sprintf("%s  %s", o.labels.Face("b"), o.promptB), o.width/2+10, y, o.width/2-20, rowH)
		y += rowH + 4
		o.paintText(hdc, fmt.Sprintf("%s  %s", o.labels.Face("x"), o.promptX), 20, y, o.width/2-20, rowH)
		o.paintText(hdc, fmt.Sprintf("%s  %s", o.labels.Face("y"), o.promptY), o.width/2+10, y, o.width/2-20, rowH)

	case statePresetMenu:
		o.paintText(hdc, "Preset Prompts (D-pad navigate, A=select)", 20, 10, o.width-40, 20)
		smFont2, _, _ := procCreateFontW.Call(
			15, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
		)
		if smFont2 != 0 {
			procSelectObject.Call(hdc, smFont2)
			defer procDeleteObject.Call(smFont2)
		}
		start := o.presetIdx
		if start > 0 {
			start--
		}
		maxVis := 4
		if len(o.presetItems) < maxVis {
			maxVis = len(o.presetItems)
		}
		y := int32(36)
		for i := 0; i < maxVis && start+i < len(o.presetItems); i++ {
			idx := start + i
			prefix := "  "
			if idx == o.presetIdx {
				prefix = "> "
				procSetTextColor.Call(hdc, 0x0068C8FF) // highlight
			} else {
				procSetTextColor.Call(hdc, 0x00E0E0E0)
			}
			text := fmt.Sprintf("%s%s", prefix, o.presetItems[idx])
			o.paintText(hdc, text, 20, y, o.width-40, 18)
			y += 20
		}

	case stateCommandMode:
		title := "Command Mode"
		if o.comboStyle == config.ComboHelldivers {
			title += " (Helldivers 2 — D-pad)"
		} else {
			title += " (Fighting — D-pad + Face)"
		}
		o.paintText(hdc, title, 20, 8, o.width-40, 22)
		// Input so far
		inputStr := ""
		for _, ci := range o.comboInputs {
			inputStr += ci.DisplayLabel(o.labels) + " "
		}
		procSetTextColor.Call(hdc, 0x00FFD040) // amber
		o.paintText(hdc, "Input: "+inputStr, 20, 32, o.width-40, 20)
		// Available combos
		procSetTextColor.Call(hdc, 0x00A0A0B0)
		smF, _, _ := procCreateFontW.Call(
			13, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
		)
		if smF != 0 {
			procSelectObject.Call(hdc, smF)
			defer procDeleteObject.Call(smF)
		}
		y := int32(56)
		for _, c := range o.comboEntries {
			seq := ""
			for _, ci := range c.Inputs {
				seq += ci.DisplayLabel(o.labels) + " "
			}
			text := fmt.Sprintf("%s  %s  - %s", seq, c.Name, c.Prompt)
			o.paintText(hdc, text, 20, y, o.width-40, 16)
			y += 18
			if y > o.height-10 {
				break
			}
		}
	}
}

func (o *Overlay) paintText(hdc uintptr, text string, x, y, w, h int32) {
	utf16, _ := windows.UTF16FromString(text)
	var rect struct {
		left, top, right, bottom int32
	}
	rect.left = x
	rect.top = y
	rect.right = x + w
	rect.bottom = y + h
	// DT_LEFT | DT_TOP | DT_WORDBREAK
	const dtLeft = 0x0000
	const dtTop = 0x0000
	const dtWordBreak = 0x0010
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&utf16[0])), uintptr(len(utf16)),
		uintptr(unsafe.Pointer(&rect)), dtLeft|dtTop|dtWordBreak)
}

func (o *Overlay) paintWaveform(hdc uintptr, x, y, w, h int32) {
	bars := 5
	barW := w / int32(bars*2)
	for i := 0; i < bars; i++ {
		hScale := 0.3 + o.level*0.7 // base 30%, up to 100%
		if o.level < 0.01 {
			hScale = 0.2
		} else {
			// Add deterministic jitter based on bar index and time
			jitter := rand.Float64() * 0.3 * o.level
			hScale += jitter
		}
		if hScale > 1.0 {
			hScale = 1.0
		}
		barH := int32(float64(h) * hScale)
		bx := x + int32(i)*(barW+barW)
		by := y + (h - barH)

		brush, _, _ := procCreateSolidBrush.Call(0x006088FF)
		defer procDeleteObject.Call(brush)
		var barRect struct {
			left, top, right, bottom int32
		}
		barRect.left = bx
		barRect.top = by
		barRect.right = bx + barW
		barRect.bottom = by + barH
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&barRect)), brush)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func trimPrompt(s string) string {
	if len(s) > 28 {
		return s[:25] + "..."
	}
	return s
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
