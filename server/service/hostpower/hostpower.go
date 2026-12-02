// Package hostpower is the one place that reads the host's power LED and then
// presses its ATX buttons: for Redfish, IPMI, the NUT client and the host
// watchdog. The press lengths live here, and so does the LED check, which keeps
// a short press from switching on a host that is off.
//
// Every press on the board goes through one Gate. An operation here holds it
// from the LED read to the end of its last press, so two services cannot both
// see the host on and press twice. A press a person or an agent asks for
// carries no rule of its own: vm.PressButton makes it as it is, but waits for
// an operation under way.
package hostpower

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// The press lengths. A short press is the UI's default press: ACPI treats it
// as a request to shut down, or to start. A long press holds power long enough
// to force a hung host off, as Redfish's ForceOff does.
const (
	ShortPress = 800 * time.Millisecond
	LongPress  = 5 * time.Second
)

const (
	// Settle is how long after a press the LED is not read, so that it has
	// time to follow.
	Settle = 2 * time.Second
	// CyclePause is the gap between the two halves of a power cycle.
	CyclePause = 5 * time.Second
)

// The buttons PressButton accepts.
const (
	ButtonPower = "power"
	ButtonReset = "reset"
)

// State is what the power LED says about the host.
type State int

const (
	// Unknown means the LED is not wired, or could not be read.
	Unknown State = iota
	Off
	On
)

func (s State) String() string {
	switch s {
	case On:
		return "on"
	case Off:
		return "off"
	}
	return "unknown"
}

// ErrUnknownState is what the checked presses return when the LED cannot say
// whether the host is on. A short press on a host that is off would switch it
// on, so nothing presses blind.
var ErrUnknownState = errors.New("the host's power state is unknown: the power LED is not connected or cannot be read")

// ErrBusy is what TryStart returns while another press or operation runs, or
// the host has not had time to follow the last press.
var ErrBusy = errors.New("another press is in progress")

// Gate serializes the presses. The zero value is ready to use.
type Gate struct {
	mu sync.Mutex
	// pressed is when the last press ended. mu guards it.
	pressed time.Time
}

// Host is the gate of the board's own buttons.
var Host = &Gate{}

// Press makes a raw press, with no look at the LED, once no operation and no
// other press is under way.
func (g *Gate) Press(press func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pressLocked(press)
}

func (g *Gate) pressLocked(press func() error) error {
	defer func() { g.pressed = time.Now() }()
	return press()
}

// Op is a power operation.
type Op int

const (
	// OpOn switches on a host that is off.
	OpOn Op = iota
	// OpShutdown asks a host that is on to shut down.
	OpShutdown
	// OpForceOff cuts a host that is on.
	OpForceOff
	// OpCycle cuts a host that is on and switches it on again.
	OpCycle
	// OpReset presses reset, and OpPush presses power briefly, whatever the
	// host's state.
	OpReset
	OpPush
)

// Deps is what the helper reaches outside this package. The router wires the
// real ones; tests pass fakes.
type Deps struct {
	// PressButton holds "power" or "reset" for d. It is called with the gate
	// held, so it must not take it: vm.PressHeld, never vm.PressButton.
	PressButton func(kind string, d time.Duration) error
	// PowerLEDConnected reports whether the owner has said the LED header is
	// wired. When it is not, the LED is never read.
	PowerLEDConnected func() bool
	// PowerLED reports whether the host's power LED is lit.
	PowerLED func() (bool, error)
	// Sleep defaults to time.Sleep.
	Sleep func(time.Duration)
	// Gate defaults to Host, and Settle to the constant. Tests pass their own.
	Gate   *Gate
	Settle time.Duration
}

// Power presses the host's buttons and reads its power LED.
type Power struct {
	deps Deps
	gate *Gate
}

func New(deps Deps) *Power {
	if deps.Sleep == nil {
		deps.Sleep = time.Sleep
	}
	if deps.Gate == nil {
		deps.Gate = Host
	}
	if deps.Settle == 0 {
		deps.Settle = Settle
	}
	return &Power{deps: deps, gate: deps.Gate}
}

// LEDConnected reports whether the owner has said the LED header is wired.
func (p *Power) LEDConnected() bool { return p.deps.PowerLEDConnected() }

// LED reads the power LED. connected is false when the owner has not wired it,
// and then on and err are not meaningful: the LED is not read.
func (p *Power) LED() (connected, on bool, err error) {
	if !p.LEDConnected() {
		return false, false, nil
	}
	on, err = p.deps.PowerLED()
	return true, on, err
}

// State is the host's power state by the LED.
func (p *Power) State() State {
	state, _ := p.state()
	return state
}

func (p *Power) state() (State, error) {
	connected, on, err := p.LED()
	switch {
	case !connected:
		return Unknown, ErrUnknownState
	case err != nil:
		return Unknown, fmt.Errorf("%w: %w", ErrUnknownState, err)
	case on:
		return On, nil
	}
	return Off, nil
}

// Do carries out op and returns once its presses are done. It waits for any
// press or operation under way, and for the host to follow the last one,
// before it reads the LED. It reports whether it pressed: a host already in
// the state asked for is left alone.
func (p *Power) Do(op Op) (bool, error) {
	p.gate.mu.Lock()
	defer p.gate.mu.Unlock()

	p.deps.Sleep(p.settlingLocked())
	run, err := p.planLocked(op)
	if run == nil {
		return false, err
	}
	return true, run()
}

// settlingLocked is how much longer the LED should not be read.
func (p *Power) settlingLocked() time.Duration {
	return p.deps.Settle - time.Since(p.gate.pressed)
}

// TryStart plans op without waiting: it answers ErrBusy where Do would wait.
// A nil run with no error means there is nothing to press. Otherwise the gate
// is held until run returns, so the caller must call it.
func (p *Power) TryStart(op Op) (run func() error, err error) {
	if !p.gate.mu.TryLock() {
		return nil, ErrBusy
	}
	if p.settlingLocked() > 0 {
		p.gate.mu.Unlock()
		return nil, ErrBusy
	}
	planned, err := p.planLocked(op)
	if planned == nil {
		p.gate.mu.Unlock()
		return nil, err
	}
	return func() error {
		defer p.gate.mu.Unlock()
		return planned()
	}, nil
}

// planLocked maps op and the power LED to the presses it needs, nil when it
// needs none.
func (p *Power) planLocked(op Op) (func() error, error) {
	short := func() error { return p.pressLocked(ButtonPower, ShortPress) }
	switch op {
	case OpReset:
		return p.resetLocked, nil
	case OpPush:
		return short, nil
	}

	state, err := p.state()
	if err != nil {
		return nil, err
	}
	switch {
	case op == OpOn && state == Off, op == OpShutdown && state == On:
		return short, nil
	case op == OpForceOff && state == On:
		return func() error { return p.pressLocked(ButtonPower, LongPress) }, nil
	case op == OpCycle && state == On:
		return func() error { return p.cycleLocked(CyclePause) }, nil
	}
	return nil, nil
}

func (p *Power) pressLocked(kind string, d time.Duration) error {
	return p.gate.pressLocked(func() error { return p.deps.PressButton(kind, d) })
}

func (p *Power) resetLocked() error { return p.pressLocked(ButtonReset, ShortPress) }

func (p *Power) cycleLocked(pause time.Duration) error {
	if err := p.pressLocked(ButtonPower, LongPress); err != nil {
		return err
	}
	p.deps.Sleep(pause)
	return p.pressLocked(ButtonPower, ShortPress)
}

// Reset presses the reset button. A reset does nothing to a host that is off,
// so it needs no check.
func (p *Power) Reset() error {
	p.gate.mu.Lock()
	defer p.gate.mu.Unlock()
	return p.resetLocked()
}

// Cycle forces the host off with a long press, waits pause, and presses
// briefly to switch it on. It does not look at the LED: it is for the caller
// that has already judged the host, such as the watchdog on one that looks
// hung.
func (p *Power) Cycle(pause time.Duration) error {
	p.gate.mu.Lock()
	defer p.gate.mu.Unlock()
	return p.cycleLocked(pause)
}

// Shutdown asks a host that is on to shut down, with a short press. It reports
// whether it pressed: a host that is off is left alone.
func (p *Power) Shutdown() (bool, error) { return p.Do(OpShutdown) }

// ForceOff cuts a host that is on with a long press. It reports whether it
// pressed.
func (p *Power) ForceOff() (bool, error) { return p.Do(OpForceOff) }

// PowerOn switches on a host that is off, with a short press. It reports
// whether it pressed: a host that is on is left alone, so a host that came
// back by itself is not sent a shutdown request.
func (p *Power) PowerOn() (bool, error) { return p.Do(OpOn) }
