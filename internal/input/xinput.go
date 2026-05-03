//go:build windows

package input

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// XInput Win32 bindings
// ---------------------------------------------------------------------------

const (
	xinputGamepadA            = 0x1000
	xinputGamepadB            = 0x2000
	xinputGamepadX            = 0x4000
	xinputGamepadY            = 0x8000
	xinputGamepadLeftShoulder  = 0x0100
	xinputGamepadRightShoulder = 0x0200
	xinputGamepadStart         = 0x0010
	xinputGamepadBack          = 0x0020
	xinputGamepadLeftThumb     = 0x0040
	xinputGamepadRightThumb    = 0x0080
	xinputGamepadDPadUp        = 0x0001
	xinputGamepadDPadDown      = 0x0002
	xinputGamepadDPadLeft      = 0x0004
	xinputGamepadDPadRight     = 0x0008
)

type xinputGamepad struct {
	WButtons      uint16
	BLeftTrigger  uint8
	BRightTrigger uint8
	SThumbLX      int16
	SThumbLY      int16
	SThumbRX      int16
	SThumbRY      int16
}

type xinputState struct {
	DwPacketNumber uint32
	Gamepad        xinputGamepad
}

var (
	xinputDLL          *syscall.DLL
	procXInputGetState *syscall.Proc
)

func init() {
	// Try xinput1_4.dll first (Windows 8+), fall back to xinput9_1_0.dll (legacy).
	dllNames := []string{"xinput1_4.dll", "xinput9_1_0.dll"}
	for _, name := range dllNames {
		dll, err := syscall.LoadDLL(name)
		if err == nil {
			xinputDLL = dll
			break
		}
	}
	if xinputDLL == nil {
		return
	}
	procXInputGetState = xinputDLL.MustFindProc("XInputGetState")
}

// xinputGetState wraps the Win32 XInputGetState call.
// Returns 0 (ERROR_SUCCESS) on success.
func xinputGetState(userIndex uint32, state *xinputState) uint32 {
	if procXInputGetState == nil {
		return 1 // not available
	}
	r, _, _ := procXInputGetState.Call(uintptr(userIndex), uintptr(unsafe.Pointer(state)))
	return uint32(r)
}

func xinputAvailable() bool { return xinputDLL != nil }

// ---------------------------------------------------------------------------
// XInputReader — polls XInput at a fixed rate
// ---------------------------------------------------------------------------

// XInputReader implements GamepadReader using XInput.
type XInputReader struct {
	userIndex  uint32
	connected  bool
	prev       xinputGamepad
	prevConn   bool
	pollRate   time.Duration
}

// NewXInputReader creates an XInput reader for controller 0-3.
func NewXInputReader(index int) *XInputReader {
	return &XInputReader{
		userIndex: uint32(index),
		pollRate:  16 * time.Millisecond, // ~60Hz
	}
}

// Poll reads the current XInput state, diffs against previous, and returns
// change events. Blocks for pollRate between reads.
func (r *XInputReader) Poll() (Event, error) {
	if !xinputAvailable() {
		return nil, fmt.Errorf("XInput DLL not available on this system")
	}

	var state xinputState
	errCode := xinputGetState(r.userIndex, &state)

	connected := errCode == 0 // ERROR_SUCCESS

	// Connection change
	if connected != r.prevConn {
		r.prevConn = connected
		if connected {
			r.prev = state.Gamepad
			return ControllerEvent{Connected: true, Name: fmt.Sprintf("XInput Controller %d", r.userIndex)}, nil
		}
		return ControllerEvent{Connected: false}, nil
	}

	if !connected {
		time.Sleep(r.pollRate)
		return nil, nil
	}

	// Check for button and axis changes
	events := r.diff(state.Gamepad)
	r.prev = state.Gamepad

	if len(events) == 0 {
		time.Sleep(r.pollRate)
		return nil, nil
	}

	// Return the first event; caller will drain in a loop
	// Actually, let's batch them through a channel-based approach.
	// For simplicity, return one at a time.
	if len(events) > 0 {
		time.Sleep(r.pollRate)
		return events[0], nil
	}

	time.Sleep(r.pollRate)
	return nil, nil
}

func (r *XInputReader) Close() error {
	return nil
}

func (r *XInputReader) diff(curr xinputGamepad) []Event {
	var events []Event

	if curr.WButtons != r.prev.WButtons {
		events = append(events, r.diffButtons(curr.WButtons)...)
	}
	if curr.BLeftTrigger != r.prev.BLeftTrigger {
		events = append(events, AxisEvent{Axis: AxisLT, Value: float64(curr.BLeftTrigger) / 255.0})
	}
	if curr.BRightTrigger != r.prev.BRightTrigger {
		events = append(events, AxisEvent{Axis: AxisRT, Value: float64(curr.BRightTrigger) / 255.0})
	}
	// Sticks
	if absDiff(curr.SThumbLX, r.prev.SThumbLX) > 2000 || absDiff(curr.SThumbLY, r.prev.SThumbLY) > 2000 {
		events = append(events,
			AxisEvent{Axis: AxisLX, Value: float64(curr.SThumbLX) / 32767.0},
			AxisEvent{Axis: AxisLY, Value: float64(curr.SThumbLY) / -32767.0}, // Y is inverted
		)
	}

	return events
}

func (r *XInputReader) diffButtons(curr uint16) []Event {
	var events []Event
	pairs := []struct {
		bit uint16
		btn Button
	}{
		{xinputGamepadA, BtnA},
		{xinputGamepadB, BtnB},
		{xinputGamepadX, BtnX},
		{xinputGamepadY, BtnY},
		{xinputGamepadLeftShoulder, BtnLB},
		{xinputGamepadRightShoulder, BtnRB},
		{xinputGamepadStart, BtnStart},
		{xinputGamepadBack, BtnBack},
		{xinputGamepadLeftThumb, BtnLS},
		{xinputGamepadRightThumb, BtnRS},
		{xinputGamepadDPadUp, BtnUp},
		{xinputGamepadDPadDown, BtnDown},
		{xinputGamepadDPadLeft, BtnLeft},
		{xinputGamepadDPadRight, BtnRight},
	}
	for _, p := range pairs {
		was := r.prev.WButtons&p.bit != 0
		is := curr&p.bit != 0
		if was != is {
			events = append(events, ButtonEvent{Button: p.btn, Pressed: is})
		}
	}
	return events
}

func absDiff(a, b int16) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}
