package ws

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
)

const (
	testGpioBit   = 1
	testPowerBit  = 2
	testDrivesBit = 4
)

// page is a subscriber whose messages the test reads.
type page struct {
	*stateSubscriber
	messages chan [2]string
}

func newPage(t *testing.T, publisher *statePublisher, principal middleware.Principal) *page {
	t.Helper()
	messages := make(chan [2]string, 64)
	p := &page{messages: messages}
	p.stateSubscriber = newStateSubscriber(publisher, principal, func(event, data string) error {
		messages <- [2]string{event, data}
		return nil
	})
	t.Cleanup(p.Close)
	return p
}

func (p *page) expect(t *testing.T, event, data string) {
	t.Helper()
	select {
	case got := <-p.messages:
		if got != [2]string{event, data} {
			t.Fatalf("got %v, want %s %s", got, event, data)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no message, want %s %s", event, data)
	}
}

func (p *page) expectNothing(t *testing.T) {
	t.Helper()
	select {
	case got := <-p.messages:
		t.Fatalf("unexpected message %v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func account(role authn.Role, grants ...authn.Grant) middleware.Principal {
	return middleware.Principal{
		Username: "someone",
		Role:     role,
		Grants:   append([]authn.Grant{authn.GrantConsoleView}, grants...),
		Via:      "session",
	}
}

// value is a state the test changes.
type value struct {
	mutex sync.Mutex
	data  any
	err   error
	reads atomic.Int64
}

func (v *value) set(data any, err error) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.data, v.err = data, err
}

func (v *value) read() (any, error) {
	v.reads.Add(1)
	v.mutex.Lock()
	defer v.mutex.Unlock()
	return v.data, v.err
}

func TestAPageGetsTheStateAtOnceAndOnChange(t *testing.T) {
	publisher := newStatePublisher()
	gpio := &value{data: "off"}
	publisher.register(State{Event: "state.gpio", Bit: testGpioBit, Route: "GET /api/vm/gpio", Read: gpio.read})

	first := newPage(t, publisher, account(authn.RoleUser))
	first.Subscribe(testGpioBit)
	first.expect(t, "state.gpio", `"off"`)

	// A read that finds nothing new is not sent.
	publisher.changed("state.gpio")
	first.expectNothing(t)

	gpio.set("on", nil)
	publisher.changed("state.gpio")
	first.expect(t, "state.gpio", `"on"`)

	// A second page gets the current state, and the first is not sent it twice.
	second := newPage(t, publisher, account(authn.RoleAdmin))
	second.Subscribe(testGpioBit)
	second.expect(t, "state.gpio", `"on"`)
	first.expectNothing(t)

	// A failed read sends nothing.
	gpio.set(nil, errors.New("no line"))
	publisher.changed("state.gpio")
	first.expectNothing(t)
}

// The rule is the REST route's: a state goes to an account that may call it,
// and to no other, whatever the page asks for.
func TestAStateGoesOnlyToAnAccountThatMayCallItsRoute(t *testing.T) {
	publisher := newStatePublisher()
	for _, state := range []State{
		{Event: "state.gpio", Bit: testGpioBit, Route: "GET /api/vm/gpio"},
		{Event: "state.power", Bit: testPowerBit, Route: "GET /api/agent/power/confirmations"},
		{Event: "state.drives", Bit: testDrivesBit, Route: "GET /api/storage/drives"},
	} {
		state.Read = (&value{data: state.Event}).read
		publisher.register(state)
	}

	key := account(authn.RoleAdmin)
	key.Via = "apikey"
	cases := []struct {
		name      string
		principal middleware.Principal
		want      []string
	}{
		{"admin", account(authn.RoleAdmin), []string{"state.gpio", "state.power", "state.drives"}},
		{"user", account(authn.RoleUser), []string{"state.gpio"}},
		{"user with power", account(authn.RoleUser, authn.GrantPower), []string{"state.gpio", "state.power"}},
		{"user with library.read", account(authn.RoleUser, authn.GrantLibraryRead), []string{"state.gpio", "state.drives"}},
		{"viewer", account(authn.RoleViewer), nil},
		{"admin's api key", key, nil},
		{"no principal", middleware.Principal{}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newPage(t, publisher, c.principal)
			p.Subscribe(0xff)
			got := map[string]bool{}
			for range c.want {
				select {
				case message := <-p.messages:
					got[message[0]] = true
				case <-time.After(5 * time.Second):
				}
			}
			p.expectNothing(t)
			for _, event := range c.want {
				if !got[event] {
					t.Errorf("%s was not sent", event)
				}
			}
			if len(got) != len(c.want) {
				t.Errorf("sent %v, want %v", got, c.want)
			}
		})
	}
}

func TestAStateIsReadOnlyWhileAPageAsksForIt(t *testing.T) {
	publisher := newStatePublisher()
	gpio := &value{data: "off"}
	publisher.register(State{
		Event: "state.gpio", Bit: testGpioBit, Route: "GET /api/vm/gpio",
		Interval: time.Millisecond, Read: gpio.read,
	})

	time.Sleep(20 * time.Millisecond)
	publisher.changed("state.gpio")
	if n := gpio.reads.Load(); n != 0 {
		t.Fatalf("read %d times with no page", n)
	}

	// A page that may not have it does not start the watch either.
	refused := newPage(t, publisher, account(authn.RoleViewer))
	refused.Subscribe(testGpioBit)
	time.Sleep(20 * time.Millisecond)
	if n := gpio.reads.Load(); n != 0 {
		t.Fatalf("read %d times for a page that may not have it", n)
	}

	first := newPage(t, publisher, account(authn.RoleUser))
	second := newPage(t, publisher, account(authn.RoleUser))
	first.Subscribe(testGpioBit)
	second.Subscribe(testGpioBit)
	first.expect(t, "state.gpio", `"off"`)
	second.expect(t, "state.gpio", `"off"`)

	// A hidden page asks for nothing, and a closed one is gone.
	first.Subscribe(0)
	second.Close()
	// One read may be running as the watch ends.
	time.Sleep(10 * time.Millisecond)
	before := gpio.reads.Load()
	time.Sleep(50 * time.Millisecond)
	if n := gpio.reads.Load(); n > before {
		t.Fatalf("read %d more times after the last page left", n-before)
	}

	// Asking again starts it again, with the state as it is now.
	gpio.set("on", nil)
	first.Subscribe(testGpioBit)
	first.expect(t, "state.gpio", `"on"`)
	second.Subscribe(testGpioBit)
	second.expectNothing(t)
}

func TestAKeyLeavesTheAgesOut(t *testing.T) {
	type reading struct {
		State string `json:"state"`
		Age   int    `json:"age"`
	}
	publisher := newStatePublisher()
	hid := &value{data: reading{"ok", 1}}
	publisher.register(State{
		Event: "state.hid", Bit: testGpioBit, Route: "GET /api/hid/status", Read: hid.read,
		Key: func(data any) any { return data.(reading).State },
	})

	p := newPage(t, publisher, account(authn.RoleUser))
	p.Subscribe(testGpioBit)
	p.expect(t, "state.hid", `{"state":"ok","age":1}`)
	hid.set(reading{"ok", 2}, nil)
	publisher.changed("state.hid")
	p.expectNothing(t)
	hid.set(reading{"stalled", 3}, nil)
	publisher.changed("state.hid")
	p.expect(t, "state.hid", `{"state":"stalled","age":3}`)
}

// A page that stops reading must not hold up another.
func TestASlowPageDelaysNoOther(t *testing.T) {
	publisher := newStatePublisher()
	gpio := &value{data: 0}
	publisher.register(State{Event: "state.gpio", Bit: testGpioBit, Route: "GET /api/vm/gpio", Read: gpio.read})

	release := make(chan struct{})
	slow := newStateSubscriber(publisher, account(authn.RoleUser), func(string, string) error {
		<-release
		return nil
	})
	defer slow.Close()
	defer close(release)
	slow.Subscribe(testGpioBit)

	p := newPage(t, publisher, account(authn.RoleUser))
	p.Subscribe(testGpioBit)
	p.expect(t, "state.gpio", "0")
	gpio.set(1, nil)
	publisher.changed("state.gpio")
	p.expect(t, "state.gpio", "1")
}

func TestPagesComeAndGoWhileAStateChanges(t *testing.T) {
	publisher := newStatePublisher()
	var counter atomic.Int64
	publisher.register(State{
		Event: "state.gpio", Bit: testGpioBit, Route: "GET /api/vm/gpio", Interval: time.Millisecond,
		Read: func() (any, error) { return counter.Add(1), nil },
	})

	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 50 {
				sub := newStateSubscriber(publisher, account(authn.RoleUser), func(string, string) error { return nil })
				sub.Subscribe(testGpioBit)
				publisher.changed("state.gpio")
				sub.Subscribe(0)
				sub.Subscribe(testGpioBit)
				sub.Close()
			}
		}()
	}
	workers.Wait()

	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	if state := publisher.states[testGpioBit]; len(state.subs) != 0 || state.stop != nil {
		t.Fatalf("left %d subscribers, watching %t", len(state.subs), state.stop != nil)
	}
}
