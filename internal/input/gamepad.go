// Package input provides gamepad reading and keyboard simulation for Windows.
package input

// ---------------------------------------------------------------------------
// Common types
// ---------------------------------------------------------------------------

// Button identifies a controller button.
type Button int

const (
	BtnA Button = iota
	BtnB
	BtnX
	BtnY
	BtnLB
	BtnRB
	BtnBack   // Select / Create
	BtnStart  // Start / Options
	BtnLS     // Left stick click
	BtnRS     // Right stick click
	BtnUp     // D-pad up
	BtnDown   // D-pad down
	BtnLeft   // D-pad left
	BtnRight  // D-pad right
)

// Axis identifies an analog axis.
type Axis int

const (
	AxisLX Axis = iota // Left stick X
	AxisLY             // Left stick Y
	AxisRX             // Right stick X
	AxisRY             // Right stick Y
	AxisLT             // Left trigger
	AxisRT             // Right trigger
)

// Event is a generic input event.
type Event interface{ isEvent() }

// ButtonEvent is emitted when a button is pressed or released.
type ButtonEvent struct {
	Button  Button
	Pressed bool
}

func (ButtonEvent) isEvent() {}

// AxisEvent is emitted when an axis value changes.
type AxisEvent struct {
	Axis  Axis
	Value float64 // normalized: 0.0-1.0 for triggers, -1.0-1.0 for sticks
}

func (AxisEvent) isEvent() {}

// ControllerEvent signals connection/disconnection.
type ControllerEvent struct {
	Connected bool
	Name      string
}

func (ControllerEvent) isEvent() {}

// GamepadReader reads controller input.
type GamepadReader interface {
	// Poll blocks until the next event or ctx is cancelled.
	Poll() (Event, error)
	// Close releases resources.
	Close() error
}
