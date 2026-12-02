package ws

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/middleware"

	log "github.com/sirupsen/logrus"
)

// State is something the board knows that a page would otherwise poll for
// (feature "state-push"). A page asks for the states it shows with a
// SubscribeEvent, gets each one at once, and again whenever it changes. Event
// carries the same JSON as the data of the REST route.
//
// Nothing is read while no page asks, so a state costs at most one read per
// Interval however many pages show it, where each page polled for itself.
type State struct {
	// Event is the message type on the socket.
	Event string
	// Bit stands for the state in the SubscribeEvent's mask.
	Bit byte
	// Route is the REST route that answers the same, as "GET /api/...". Who
	// may call it is who gets the state.
	Route string
	// Interval is how often the state is read. Zero means it is read only
	// when StateChanged says so.
	Interval time.Duration
	Read     func() (any, error)
	// Key is what must change for the state to be sent again, for a state
	// that also carries ages. Nil means the whole state.
	Key func(any) any
}

// watchedState is a State and the pages that asked for it.
type watchedState struct {
	State
	subs map[*stateSubscriber]struct{}
	// kick asks for a read now, and stop ends the watch. stop is nil while
	// nobody asks for the state.
	kick chan struct{}
	stop chan struct{}
	// publishing keeps two reads from being sent in the wrong order.
	publishing sync.Mutex
}

type statePublisher struct {
	mutex  sync.Mutex
	states map[byte]*watchedState
}

var states = newStatePublisher()

func newStatePublisher() *statePublisher {
	return &statePublisher{states: make(map[byte]*watchedState)}
}

// RegisterState offers a state to the pages. The router calls it at startup.
func RegisterState(state State) { states.register(state) }

// StateChanged reads a state now, if any page asks for it. It does not wait
// for the read.
func StateChanged(event string) { states.changed(event) }

func (p *statePublisher) register(state State) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.states[state.Bit] = &watchedState{
		State: state,
		subs:  make(map[*stateSubscriber]struct{}),
		kick:  make(chan struct{}, 1),
	}
}

func (p *statePublisher) changed(event string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, state := range p.states {
		if state.Event == event {
			state.requestRead()
		}
	}
}

// requestRead never blocks: one waiting request is enough.
func (s *watchedState) requestRead() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// subscribe makes the states in mask that sub may have the ones it gets, and
// ends the rest. A page that asks again for one it already gets is sent it
// again.
func (p *statePublisher) subscribe(sub *stateSubscriber, mask byte) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	for bit, state := range p.states {
		if mask&bit != 0 && sub.mayHave(state.Route) {
			state.subs[sub] = struct{}{}
			sub.forget(state.Event)
			if state.stop == nil {
				state.stop = make(chan struct{})
				go p.watch(state, state.stop)
			}
			state.requestRead()
			continue
		}
		delete(state.subs, sub)
		if len(state.subs) == 0 && state.stop != nil {
			close(state.stop)
			state.stop = nil
		}
	}
}

func (p *statePublisher) watch(state *watchedState, stop <-chan struct{}) {
	var tick <-chan time.Time
	if state.Interval > 0 {
		ticker := time.NewTicker(state.Interval)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-stop:
			return
		case <-tick:
		case <-state.kick:
		}
		p.publish(state)
	}
}

// publish reads a state and sends it to the pages that have not had it. A
// read that fails sends nothing, as a failed poll changed nothing.
func (p *statePublisher) publish(state *watchedState) {
	state.publishing.Lock()
	defer state.publishing.Unlock()

	data, err := state.Read()
	if err != nil {
		log.Debugf("read %s to push it: %s", state.Event, err)
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		log.Errorf("failed to marshal %s: %s", state.Event, err)
		return
	}
	key := payload
	if state.Key != nil {
		if key, err = json.Marshal(state.Key(data)); err != nil {
			log.Errorf("failed to marshal the key of %s: %s", state.Event, err)
			return
		}
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()
	for sub := range state.subs {
		sub.offer(state.Event, string(key), string(payload))
	}
}

// stateSubscriber is one page's end of the pushed states. It sends from a
// goroutine of its own and keeps only the newest of each state, so a page
// that stops reading delays no other.
type stateSubscriber struct {
	publisher *statePublisher
	principal middleware.Principal
	write     func(event, data string) error

	mutex   sync.Mutex
	sent    map[string]string
	pending map[string]string
	closed  bool
	notify  chan struct{}
	done    chan struct{}
	worker  sync.WaitGroup
}

func newStateSubscriber(
	publisher *statePublisher,
	principal middleware.Principal,
	write func(event, data string) error,
) *stateSubscriber {
	sub := &stateSubscriber{
		publisher: publisher,
		principal: principal,
		write:     write,
		sent:      make(map[string]string),
		pending:   make(map[string]string),
		notify:    make(chan struct{}, 1),
		done:      make(chan struct{}),
	}
	sub.worker.Add(1)
	go func() {
		defer sub.worker.Done()
		sub.run()
	}()
	return sub
}

// mayHave reports whether the page's account may call the route of a state. A
// change to the account ends its sessions and this socket with them, so the
// principal the socket opened with still holds. An API key gets no state: no
// page signs in with one, and the confirmations are for sessions only.
func (s *stateSubscriber) mayHave(route string) bool {
	if s.principal.Via != "session" && s.principal.Via != "open" {
		return false
	}
	method, path, _ := strings.Cut(route, " ")
	return middleware.MayReach(s.principal, method, path)
}

func (s *stateSubscriber) Subscribe(mask byte) {
	s.mutex.Lock()
	closed := s.closed
	s.mutex.Unlock()
	if !closed {
		s.publisher.subscribe(s, mask)
	}
}

// Close ends every state the page gets. The read loop has ended by then, so
// no Subscribe runs beside it.
func (s *stateSubscriber) Close() {
	s.mutex.Lock()
	if s.closed {
		s.mutex.Unlock()
		return
	}
	s.closed = true
	close(s.done)
	s.mutex.Unlock()

	s.publisher.subscribe(s, 0)
	s.worker.Wait()
}

func (s *stateSubscriber) forget(event string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.sent, event)
}

// offer queues a state unless the page has had it.
func (s *stateSubscriber) offer(event, key, payload string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed || s.sent[event] == key {
		return
	}
	s.sent[event] = key
	s.pending[event] = payload
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *stateSubscriber) run() {
	for {
		select {
		case <-s.done:
			return
		case <-s.notify:
		}
		for event, payload := range s.take() {
			if err := s.write(event, payload); err != nil {
				log.Debugf("failed to push %s: %s", event, err)
			}
		}
	}
}

func (s *stateSubscriber) take() map[string]string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	pending := s.pending
	s.pending = make(map[string]string)
	return pending
}
