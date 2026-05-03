//go:build windows

package input

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/Shio0909/ClaudeGamepad-Win/internal/config"
)

// ---------------------------------------------------------------------------
// Win32 SendInput API bindings
// ---------------------------------------------------------------------------

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procSendInput   = user32.NewProc("SendInput")
	procVkKeyScan   = user32.NewProc("VkKeyScanW")
	procKeybdEvent  = user32.NewProc("keybd_event")
	procGetKeyState = user32.NewProc("GetKeyState")
)

const (
	inputKeyboard   = 1
	keyeventfKeyUp  = 0x0002
	keyeventfScanCode = 0x0008

	vkControl  = 0x11
	vkMenu    = 0x12 // Alt
	vkShift    = 0x10
	vkReturn   = 0x0D
	vkTab      = 0x09
	vkEscape   = 0x1B
	vkUp       = 0x26
	vkDown     = 0x28
	vkLeft     = 0x25
	vkRight    = 0x27
	vkC        = 0x43
	vkV        = 0x56
	vkY        = 0x59
	vkN        = 0x4E
	vkG        = 0x47
	vkT        = 0x54
	vkW        = 0x57
)

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type mouseInput struct {
	dx         int32
	dy         int32
	mouseData  uint32
	dwFlags    uint32
	time       uint32
	dwExtraInfo uintptr
}

type hardwareInput struct {
	uMsg    uint32
	wParamL  uint16
	wParamH  uint16
}

type winInput struct {
	dwType uint32
	ki     keybdInput
	// Padding to 40 bytes total (matches C INPUT union)
}

// sendKey sends a key-down then key-up for a single virtual key.
func sendKey(vk uint16) {
	var inputs [2]winInput
	inputs[0].dwType = inputKeyboard
	inputs[0].ki.wVk = vk
	inputs[1].dwType = inputKeyboard
	inputs[1].ki.wVk = vk
	inputs[1].ki.dwFlags = keyeventfKeyUp
	procSendInput.Call(2, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(winInput{}))
}

// sendModKey sends a modifier+key combination (e.g. Ctrl+C).
func sendModKey(modVk uint16, keyVk uint16) {
	// Press modifier
	var inputs [4]winInput
	inputs[0].dwType = inputKeyboard
	inputs[0].ki.wVk = modVk
	// Press key
	inputs[1].dwType = inputKeyboard
	inputs[1].ki.wVk = keyVk
	// Release key
	inputs[2].dwType = inputKeyboard
	inputs[2].ki.wVk = keyVk
	inputs[2].ki.dwFlags = keyeventfKeyUp
	// Release modifier
	inputs[3].dwType = inputKeyboard
	inputs[3].ki.wVk = modVk
	inputs[3].ki.dwFlags = keyeventfKeyUp
	procSendInput.Call(4, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(winInput{}))
}

// sendTriple sends three modifiers + key (e.g. Ctrl+Shift+Alt+T).
func sendTriple(mod1, mod2, mod3, keyVk uint16) {
	// Down: mod1, mod2, mod3, key
	// Up: key, mod3, mod2, mod1
	var inputs [8]winInput
	for i, vk := range []uint16{mod1, mod2, mod3, keyVk} {
		inputs[i].dwType = inputKeyboard
		inputs[i].ki.wVk = vk
	}
	for i, vk := range []uint16{keyVk, mod3, mod2, mod1} {
		inputs[4+i].dwType = inputKeyboard
		inputs[4+i].ki.wVk = vk
		inputs[4+i].ki.dwFlags = keyeventfKeyUp
	}
	procSendInput.Call(8, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(winInput{}))
}

// charToVK maps single characters to virtual key codes.
func charToVK(c rune) uint16 {
	switch c {
	case 'a', 'A':
		return 0x41
	case 'b', 'B':
		return 0x42
	case 'c', 'C':
		return vkC
	case 'd', 'D':
		return 0x44
	case 'e', 'E':
		return 0x45
	case 'f', 'F':
		return 0x46
	case 'g', 'G':
		return vkG
	case 'h', 'H':
		return 0x48
	case 'i', 'I':
		return 0x49
	case 'j', 'J':
		return 0x4A
	case 'k', 'K':
		return 0x4B
	case 'l', 'L':
		return 0x4C
	case 'm', 'M':
		return 0x4D
	case 'n', 'N':
		return vkN
	case 'o', 'O':
		return 0x4F
	case 'p', 'P':
		return 0x50
	case 'q', 'Q':
		return 0x51
	case 'r', 'R':
		return 0x52
	case 's', 'S':
		return 0x53
	case 't', 'T':
		return vkT
	case 'u', 'U':
		return 0x55
	case 'v', 'V':
		return vkV
	case 'w', 'W':
		return vkW
	case 'x', 'X':
		return 0x58
	case 'y', 'Y':
		return vkY
	case 'z', 'Z':
		return 0x5A
	case '0':
		return 0x30
	case '1':
		return 0x31
	case '2':
		return 0x32
	case '3':
		return 0x33
	case '4':
		return 0x34
	case '5':
		return 0x35
	case '6':
		return 0x36
	case '7':
		return 0x37
	case '8':
		return 0x38
	case '9':
		return 0x39
	case ' ':
		return 0x20
	case '-':
		return 0xBD
	case '=':
		return 0xBB
	case '/':
		return 0xBF
	case '\\':
		return 0xDC
	case '.':
		return 0xBE
	case ',':
		return 0xBC
	}
	return 0
}

// ---------------------------------------------------------------------------
// Keyboard Simulator
// ---------------------------------------------------------------------------

// Keyboard wraps low-level Win32 keyboard operations.
type Keyboard struct {
	directionalHWND   uintptr
	directionalExpiry time.Time
}

// NewKeyboard creates a new keyboard simulator.
func NewKeyboard() *Keyboard { return &Keyboard{} }

// PressKey sends a single virtual key press+release.
func (k *Keyboard) PressKey(vk uint16) {
	sendKey(vk)
}

// PressEnter sends Return.
func (k *Keyboard) PressEnter() { sendKey(vkReturn) }

// PressCtrlC sends Ctrl+C.
func (k *Keyboard) PressCtrlC() { sendModKey(vkControl, vkC) }

// PressTab sends Tab.
func (k *Keyboard) PressTab() { sendKey(vkTab) }

// PressEscape sends Escape.
func (k *Keyboard) PressEscape() { sendKey(vkEscape) }

// PressArrow sends an arrow key.
func (k *Keyboard) PressArrow(direction string) {
	switch direction {
	case "up":
		sendKey(vkUp)
	case "down":
		sendKey(vkDown)
	case "left":
		sendKey(vkLeft)
	case "right":
		sendKey(vkRight)
	}
}

// TypeAccept sends 'y' + Enter.
func (k *Keyboard) TypeAccept() {
	sendKey(vkY)
	time.Sleep(30 * time.Millisecond)
	sendKey(vkReturn)
}

// TypeReject sends 'n' + Enter.
func (k *Keyboard) TypeReject() {
	sendKey(vkN)
	time.Sleep(30 * time.Millisecond)
	sendKey(vkReturn)
}

// TypeClear sends "/clear" followed by Enter.
func (k *Keyboard) TypeClear() {
	k.PasteString("/clear")
	time.Sleep(50 * time.Millisecond)
	sendKey(vkReturn)
}

// PressCombo sends a KeyCombo.
func (k *Keyboard) PressCombo(combo config.KeyCombo) error {
	if combo.IsEmpty() {
		return nil
	}

	vk := charToVK([]rune(combo.Key)[0])
	if vk == 0 {
		return fmt.Errorf("unknown key: %s", combo.Key)
	}

	// Collect modifiers
	var mods []uint16
	if combo.Command || combo.Control {
		mods = append(mods, vkControl)
	}
	if combo.Option {
		mods = append(mods, vkMenu)
	}
	if combo.Shift {
		mods = append(mods, vkShift)
	}

	n := len(mods)
	switch n {
	case 0:
		sendKey(vk)
	case 1:
		sendModKey(mods[0], vk)
	case 2:
		sendTriple(mods[0], mods[1], 0, vk)
	case 3:
		sendTriple(mods[0], mods[1], mods[2], vk)
	}

	time.Sleep(50 * time.Millisecond)
	return nil
}

// PressComboSequence sends a list of KeyCombos with a brief delay after each.
func (k *Keyboard) PressComboSequence(combos []config.KeyCombo) error {
	for i, c := range combos {
		if err := k.PressCombo(c); err != nil {
			return fmt.Errorf("combo %d: %w", i, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

// PasteString copies text to clipboard and sends Ctrl+V.
func (k *Keyboard) PasteString(text string) error {
	if text == "" {
		return nil
	}
	if err := setClipboard(text); err != nil {
		return fmt.Errorf("clipboard: %w", err)
	}
	time.Sleep(30 * time.Millisecond)
	sendModKey(vkControl, vkV)
	time.Sleep(50 * time.Millisecond)
	return nil
}

// TypeString pastes text and presses Enter.
func (k *Keyboard) TypeString(text string) error {
	if err := k.PasteString(text); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	sendKey(vkReturn)
	return nil
}

// ExecuteAction dispatches a ButtonAction.
func (k *Keyboard) ExecuteAction(action config.ButtonAction) {
	switch action {
	case config.ActionEnter:
		k.PressEnter()
	case config.ActionCtrlC:
		k.PressCtrlC()
	case config.ActionAccept:
		k.TypeAccept()
	case config.ActionReject:
		k.TypeReject()
	case config.ActionTab:
		k.PressTab()
	case config.ActionEscape:
		k.PressEscape()
	case config.ActionArrowUp:
		k.PressArrow("up")
	case config.ActionArrowDown:
		k.PressArrow("down")
	case config.ActionArrowLeft:
		k.PressArrow("left")
	case config.ActionArrowRight:
		k.PressArrow("right")
	case config.ActionClear:
		k.TypeClear()
	case config.ActionQuit:
		// Handled at a higher level
	case config.ActionVoiceInput, config.ActionPresetMenu, config.ActionGuideCombo, config.ActionNone:
		// Handled by the manager
	}
}
