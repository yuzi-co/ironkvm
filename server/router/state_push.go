package router

import (
	"time"

	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/hid"
	"NanoKVM-Server/service/picoclaw"
	"NanoKVM-Server/service/storage"
	"NanoKVM-Server/service/vm"
	"NanoKVM-Server/service/ws"
)

// hidObservationFresh is how old an endpoint's state may be and still count,
// as the web UI judges it (web/src/pages/desktop/hid-status/model.ts).
const hidObservationFresh = 60 * time.Second

// The states /api/ws pushes, in place of the polls of the same routes, at the
// rates the page polled them. The bits and events are the web UI's
// (web/src/lib/state-push.ts).
func pushStates(picoclawService *picoclaw.Service) {
	ws.RegisterState(ws.State{
		Event: "state.power-confirmations",
		Bit:   1 << 0,
		Route: "GET " + agentBasePath + agentPowerConfirmationsPath,
		Read:  func() (any, error) { return picoclawService.PendingPowerConfirmations(), nil },
	})
	picoclawService.OnPowerConfirmations(func() { ws.StateChanged("state.power-confirmations") })

	ws.RegisterState(ws.State{
		Event:    "state.gpio",
		Bit:      1 << 1,
		Route:    "GET /api/vm/gpio",
		Interval: 5 * time.Second,
		Read:     func() (any, error) { return vm.ReadGpio() },
	})
	ws.RegisterState(ws.State{
		Event:    "state.hid-status",
		Bit:      1 << 2,
		Route:    "GET /api/hid/status",
		Interval: 10 * time.Second,
		Read: func() (any, error) {
			return &proto.GetHidStatusRsp{Devices: hid.GetHid().Status()}, nil
		},
		Key: hidStatusKey,
	})
	ws.RegisterState(ws.State{
		Event:    "state.drives",
		Bit:      1 << 3,
		Route:    "GET /api/storage/drives",
		Interval: 15 * time.Second,
		Read:     func() (any, error) { return storage.ReadDrives() },
	})
}

// hidStatusKey leaves the ages out of the HID status, which grow with every
// read, and keeps whether the page would still act on the observation.
func hidStatusKey(data any) any {
	type endpoint struct {
		Name, State, Detail string
		WasAccepting, Fresh bool
	}
	key := []endpoint{}
	for _, device := range data.(*proto.GetHidStatusRsp).Devices {
		key = append(key, endpoint{
			Name:         device.Name,
			State:        device.State,
			Detail:       device.Detail,
			WasAccepting: device.WasAccepting,
			Fresh:        device.ObservedMsAgo < hidObservationFresh.Milliseconds(),
		})
	}
	return key
}
