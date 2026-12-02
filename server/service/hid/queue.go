package hid

import (
	"time"

	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/inputcontrol"
)

type QueuedReport struct {
	Data []byte
	// Touch, when set, is a touch frame for the absolute pointer's endpoint,
	// and Data is ignored. A frame is one or two reports, so it does not fit
	// the one report per event that Data carries.
	Touch              []TouchContact
	Execute            func(func() error) error
	Complete           func(bool)
	ResetKeyboard      func()
	ResetRelativeMouse func()
	ResetAbsoluteMouse func()
}

func (r QueuedReport) run(write func() error) error {
	if r.Execute != nil {
		return r.Execute(write)
	}
	return write()
}

func (r QueuedReport) complete(success bool) {
	if r.Complete != nil {
		r.Complete(success)
	}
}

func runCleanup(execute func(func() error) error, write func() error) error {
	if execute != nil {
		return execute(write)
	}
	return write()
}

// manualPreemptTimeout is how long one report may wait for an AI operation to
// give the HID back.
const manualPreemptTimeout = 2 * time.Second

// ManualQueue hands one client's input to the HID writers under its manual
// session, so a browser's and a VNC client's input is arbitrated against MCP
// and the agent alike. One goroutine at a time may queue.
//
// The callbacks every report carries depend only on the session, so they are
// built once rather than per event.
type ManualQueue struct {
	session            *inputcontrol.ManualSession
	execute            func(func() error) error
	resetKeyboard      func()
	resetRelativeMouse func()
	resetAbsoluteMouse func()
}

func NewManualQueue(session *inputcontrol.ManualSession) *ManualQueue {
	return &ManualQueue{
		session:            session,
		execute:            session.Execute,
		resetKeyboard:      func() { session.Reset(inputcontrol.ManualKeyboard) },
		resetRelativeMouse: func() { session.Reset(inputcontrol.ManualRelativeMouse) },
		resetAbsoluteMouse: func() { session.Reset(inputcontrol.ManualAbsoluteMouse) },
	}
}

// Queue reserves the HID for manual input and hands the report to the writer
// of queue. It reports whether the writer has it; an error means the HID could
// not be reserved. allow is the reservation's mode check; a package function
// keeps the per-event path free of closures.
func (q *ManualQueue) Queue(
	queue chan QueuedReport,
	kind inputcontrol.ManualReportKind,
	report QueuedReport,
	held bool,
	startCooldown bool,
	allow func(controlmode.Mode) bool,
) (bool, error) {
	// The timeout only bounds a wait for an MCP operation to yield; with none
	// running, the reservation succeeds without building a timer.
	reservation, err := q.session.ReserveWithCooldownWithin(manualPreemptTimeout, kind, held, startCooldown, allow)
	if err != nil {
		return false, err
	}

	report.Execute = q.execute
	report.Complete = reservation.Complete
	report.ResetKeyboard = q.resetKeyboard
	report.ResetRelativeMouse = q.resetRelativeMouse
	report.ResetAbsoluteMouse = q.resetAbsoluteMouse
	if !sendQueue(queue, report) {
		report.Complete(false)
		return false, nil
	}
	return true, nil
}

// sendQueue hands an event to a HID writer without ever blocking. A host that
// has stopped accepting HID reports backs the queue up, and blocking here would
// stall the client's read loop, so heartbeats would stop being read and the
// session would look dead. Reports whether the queue is still usable.
func sendQueue(queue chan QueuedReport, report QueuedReport) (ok bool) {
	if queue == nil {
		return false
	}

	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()

	// Only the read loop produces here, so evicting once is always enough to
	// make room. The bound is a guard, not an expectation.
	for range cap(queue) + 1 {
		select {
		case queue <- report:
			return true
		default:
		}

		// Drop the stalest report. HID reports carry absolute state rather
		// than deltas, so the newest one describes the truth on its own and
		// the backlog is worth losing. The evicted report still has to be
		// completed, or the control reservation it holds is never released.
		select {
		case stale := <-queue:
			if stale.Complete != nil {
				stale.Complete(false)
			}
		default:
		}
	}

	return true
}
