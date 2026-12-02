package vnc

import (
	"errors"
	"sync"

	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/service/agent"
	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/hid"
	"NanoKVM-Server/service/inputcontrol"
	"NanoKVM-Server/service/vm/jiggler"
)

// hidQueueLength matches the web UI websocket's queues.
const hidQueueLength = 200

// hidInput sends a session's reports through the same HID writers and the same
// manual-input reservation as the web UI websocket (service/ws), so VNC input
// is arbitrated against MCP and PicoClaw exactly as a browser's is.
type hidInput struct {
	manual   *inputcontrol.ManualSession
	reports  *hid.ManualQueue
	keyboard chan hid.QueuedReport
	mouse    chan hid.QueuedReport
	workers  sync.WaitGroup
	once     sync.Once
}

// NewHIDInput opens the HID devices and starts the writers for one session.
func NewHIDInput() Input {
	h := hid.GetHid()
	h.Open()

	manual := inputcontrol.NewManualSession(controlmode.GetManager(), inputcontrol.GetCoordinator())
	input := &hidInput{
		manual:   manual,
		reports:  hid.NewManualQueue(manual),
		keyboard: make(chan hid.QueuedReport, hidQueueLength),
		mouse:    make(chan hid.QueuedReport, hidQueueLength),
	}

	input.workers.Add(2)
	go func() {
		defer input.workers.Done()
		h.KeyboardReports(input.keyboard)
	}()
	go func() {
		defer input.workers.Done()
		h.MouseReports(input.mouse)
	}()

	return input
}

func (i *hidInput) Keyboard(report []byte) {
	held := false
	for _, b := range report {
		if b != 0 {
			held = true
			break
		}
	}
	i.queue(i.keyboard, inputcontrol.ManualKeyboard, report, held, true)
}

func (i *hidInput) Pointer(report []byte) {
	// Movement alone is not input that suspends the jiggler, as in the
	// websocket. A button or a wheel step is.
	startCooldown := report[0] != 0 || report[5] != 0
	i.queue(i.mouse, inputcontrol.ManualAbsoluteMouse, report, report[0] != 0, startCooldown)
}

// queue hands the report to its writer under the manual reservation.
func (i *hidInput) queue(queue chan hid.QueuedReport, kind inputcontrol.ManualReportKind, report []byte, held bool, startCooldown bool) {
	ok, err := i.reports.Queue(queue, kind, hid.QueuedReport{Data: report}, held, startCooldown, agent.AllowsManualInput)
	if err != nil {
		if errors.Is(err, inputcontrol.ErrManualInputBlocked) {
			log.Debug("vnc: HID input dropped while PicoClaw session holds control")
		} else {
			log.Errorf("vnc: HID input failed to acquire control: %s", err)
		}
		return
	}
	if ok {
		jiggler.GetJiggler().Update()
	}
}

// Close stops the writers, which release every key and button still held, and
// ends the manual reservation.
func (i *hidInput) Close() {
	i.once.Do(func() {
		close(i.keyboard)
		close(i.mouse)
	})
	i.workers.Wait()
	i.manual.Close()
}
