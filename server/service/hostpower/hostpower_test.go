package hostpower

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct {
	connected bool
	on        bool
	ledErr    error
	presses   []string
	sleeps    []time.Duration
	gate      Gate
}

func (f *fake) power() *Power {
	return New(Deps{
		PressButton: func(kind string, d time.Duration) error {
			f.presses = append(f.presses, fmt.Sprintf("%s %s", kind, d))
			return nil
		},
		PowerLEDConnected: func() bool { return f.connected },
		PowerLED:          func() (bool, error) { return f.on, f.ledErr },
		Sleep:             func(d time.Duration) { f.sleeps = append(f.sleeps, d) },
		Gate:              &f.gate,
	})
}

func TestStateFollowsTheLED(t *testing.T) {
	f := &fake{connected: true, on: true}
	p := f.power()
	if got := p.State(); got != On {
		t.Fatalf("lit LED: %v", got)
	}
	f.on = false
	if got := p.State(); got != Off {
		t.Fatalf("dark LED: %v", got)
	}
	f.ledErr = errors.New("gpio")
	if got := p.State(); got != Unknown {
		t.Fatalf("unreadable LED: %v", got)
	}
	f.ledErr, f.connected = nil, false
	if got := p.State(); got != Unknown {
		t.Fatalf("unwired LED: %v", got)
	}
}

func TestShutdownPressesOnlyAHostThatIsOn(t *testing.T) {
	f := &fake{connected: true, on: true}
	pressed, err := f.power().Shutdown()
	if err != nil || !pressed || len(f.presses) != 1 || f.presses[0] != "power 800ms" {
		t.Fatalf("on: %v %v %v", pressed, err, f.presses)
	}

	f = &fake{connected: true, on: false}
	pressed, err = f.power().Shutdown()
	if err != nil || pressed || len(f.presses) != 0 {
		t.Fatalf("off: %v %v %v", pressed, err, f.presses)
	}
}

func TestPowerOnPressesOnlyAHostThatIsOff(t *testing.T) {
	f := &fake{connected: true, on: true}
	pressed, err := f.power().PowerOn()
	if err != nil || pressed || len(f.presses) != 0 {
		t.Fatalf("on: %v %v %v", pressed, err, f.presses)
	}

	f.on = false
	pressed, err = f.power().PowerOn()
	if err != nil || !pressed || len(f.presses) != 1 {
		t.Fatalf("off: %v %v %v", pressed, err, f.presses)
	}
}

func TestForceOffIsALongPress(t *testing.T) {
	f := &fake{connected: true, on: true}
	if _, err := f.power().ForceOff(); err != nil || f.presses[0] != "power 5s" {
		t.Fatalf("%v %v", err, f.presses)
	}
}

func TestNothingPressesBlind(t *testing.T) {
	f := &fake{connected: false}
	p := f.power()
	for name, fn := range map[string]func() (bool, error){
		"shutdown": p.Shutdown, "forceoff": p.ForceOff, "poweron": p.PowerOn,
	} {
		pressed, err := fn()
		if pressed || !errors.Is(err, ErrUnknownState) {
			t.Fatalf("%s: %v %v", name, pressed, err)
		}
	}
	if len(f.presses) != 0 {
		t.Fatalf("pressed: %v", f.presses)
	}
}

func TestResetIsAShortPressOfTheResetButton(t *testing.T) {
	f := &fake{}
	if err := f.power().Reset(); err != nil || len(f.presses) != 1 || f.presses[0] != "reset 800ms" {
		t.Fatalf("%v %v", err, f.presses)
	}
}

func TestCycleHoldsPausesAndPresses(t *testing.T) {
	f := &fake{}
	if err := f.power().Cycle(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	if len(f.presses) != 2 || f.presses[0] != "power 5s" || f.presses[1] != "power 800ms" {
		t.Fatalf("%v", f.presses)
	}
	if len(f.sleeps) != 1 || f.sleeps[0] != 5*time.Second {
		t.Fatalf("%v", f.sleeps)
	}
}

// Two services that force the host off at once must press once between them:
// the second would otherwise see the host still on and switch it back on.
func TestTwoServicesForcingOffPressOnce(t *testing.T) {
	var (
		gate    Gate
		on      atomic.Bool
		presses atomic.Int32
	)
	on.Store(true)
	service := func() *Power {
		return New(Deps{
			PressButton: func(string, time.Duration) error {
				time.Sleep(20 * time.Millisecond)
				on.Store(!on.Load())
				presses.Add(1)
				return nil
			},
			PowerLEDConnected: func() bool { return true },
			PowerLED:          func() (bool, error) { return on.Load(), nil },
			Gate:              &gate,
			Settle:            time.Millisecond,
		})
	}

	var wg sync.WaitGroup
	for _, p := range []*Power{service(), service()} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.ForceOff(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if presses.Load() != 1 || on.Load() {
		t.Fatalf("%d presses, host on %t", presses.Load(), on.Load())
	}
}

// A raw press waits for a whole power cycle, pause included, so it cannot
// switch the host on in the middle of one.
func TestARawPressWaitsForACycle(t *testing.T) {
	var gate Gate
	var order []string
	raw := make(chan struct{})
	p := New(Deps{
		PressButton: func(string, time.Duration) error {
			order = append(order, "cycle")
			return nil
		},
		Gate: &gate,
		Sleep: func(time.Duration) {
			go func() {
				defer close(raw)
				_ = gate.Press(func() error {
					order = append(order, "raw")
					return nil
				})
			}()
			time.Sleep(50 * time.Millisecond)
		},
	})
	if err := p.Cycle(time.Second); err != nil {
		t.Fatal(err)
	}
	<-raw
	if got := strings.Join(order, " "); got != "cycle cycle raw" {
		t.Fatalf("order: %s", got)
	}
}

func TestAnOperationWaitsForTheLEDAfterAnyPress(t *testing.T) {
	f := &fake{connected: true, on: true}
	p := f.power()
	if err := f.gate.Press(func() error { return nil }); err != nil {
		t.Fatal(err)
	}

	if _, err := p.TryStart(OpForceOff); !errors.Is(err, ErrBusy) {
		t.Fatalf("TryStart: %v", err)
	}
	if _, err := p.ForceOff(); err != nil {
		t.Fatal(err)
	}
	if len(f.sleeps) != 1 || f.sleeps[0] <= Settle/2 || f.sleeps[0] > Settle {
		t.Fatalf("slept %v", f.sleeps)
	}
}

func TestTryStartHoldsTheGateUntilItRan(t *testing.T) {
	f := &fake{connected: true, on: true}
	p := f.power()
	run, err := p.TryStart(OpForceOff)
	if err != nil || run == nil {
		t.Fatal(err)
	}
	if _, err := p.TryStart(OpReset); !errors.Is(err, ErrBusy) {
		t.Fatalf("while planned: %v", err)
	}
	if err := run(); err != nil || len(f.presses) != 1 {
		t.Fatalf("%v %v", err, f.presses)
	}

	// Nothing to press leaves the gate free.
	f = &fake{connected: true}
	p = f.power()
	for range 2 {
		if run, err := p.TryStart(OpForceOff); run != nil || err != nil {
			t.Fatalf("off: %v", err)
		}
	}
}
