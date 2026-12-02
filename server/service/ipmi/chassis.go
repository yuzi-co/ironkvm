package ipmi

import (
	"errors"

	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/service/hostpower"
)

// The Chassis Control actions, IPMI 2.0 table 28-4.
const (
	controlPowerDown  = 0x00
	controlPowerUp    = 0x01
	controlPowerCycle = 0x02
	controlHardReset  = 0x03
	controlDiagInt    = 0x04
	controlSoftOff    = 0x05
)

// controlOps maps the Chassis Control actions to what they do to the host.
// The diagnostic interrupt is missing: there is no NMI line.
var controlOps = map[byte]hostpower.Op{
	controlPowerDown:  hostpower.OpForceOff,
	controlPowerUp:    hostpower.OpOn,
	controlPowerCycle: hostpower.OpCycle,
	controlHardReset:  hostpower.OpReset,
	controlSoftOff:    hostpower.OpShutdown,
}

// chassisStatus is Get Chassis Status, IPMI 2.0 section 28.2. IPMI has no
// way to say the power state is unknown, and "off" would be a lie a tool
// might act on, so without the LED the command fails.
func (s *Service) chassisStatus() (byte, []byte) {
	connected, on, err := s.deps.Power.LED()
	if !connected {
		return ccNotInPresentState, nil
	}
	if err != nil {
		log.Errorf("ipmi: read the power LED: %s", err)
		return ccUnspecified, nil
	}

	// Bits 6:5 of the power state are the restore policy, 11b unknown: the
	// board does not control what the host does when power returns.
	power := byte(0x60)
	if on {
		power |= 0x01
	}
	// Bit 6 of the third byte says Chassis Identify is supported, with its
	// state, off, in bits 5:4.
	const identifySupported = 0x40
	return ccOK, []byte{power, 0x00, identifySupported}
}

// chassisControl is Chassis Control, IPMI 2.0 section 28.3. It answers as
// soon as the presses are planned and makes them after, because a 5 second
// hold is longer than ipmitool waits for an answer. A command that arrives
// while presses are running, from here or from anywhere else, or before the
// host had time to follow them, answers "node busy".
func (s *Service) chassisControl(sess *session, data []byte) (byte, []byte) {
	if len(data) < 1 {
		return ccRequestDataLength, nil
	}
	action := data[0] & 0x0f
	op, ok := controlOps[action]
	if !ok {
		return ccInvalidDataField, nil
	}

	run, err := s.deps.Power.TryStart(op)
	switch {
	case errors.Is(err, hostpower.ErrBusy):
		return ccNodeBusy, nil
	case errors.Is(err, hostpower.ErrUnknownState) && !s.deps.Power.LEDConnected():
		return ccNotInPresentState, nil
	case err != nil:
		log.Errorf("ipmi: chassis control %d: %s", action, err)
		return ccUnspecified, nil
	case run == nil && op == hostpower.OpCycle:
		// The specification leaves a cycle of a host that is off to the
		// BMC. Turning it on would surprise whoever asked for a cycle.
		return ccNotInPresentState, nil
	case run == nil:
		// The host is already in the state asked for.
		return ccOK, nil
	}

	log.Infof("ipmi: %q: chassis control %d", sess.username, action)
	go func() {
		if err := run(); err != nil {
			log.Errorf("ipmi: chassis control %d: %s", action, err)
		}
	}()
	return ccOK, nil
}
