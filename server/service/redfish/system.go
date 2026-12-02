package redfish

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/service/hostpower"
)

const resetAction = "ComputerSystem.Reset"

// resetTypes are the ResetType values the board can carry out. PowerCycle,
// Nmi and GracefulRestart are left out: two buttons and an LED cannot do them.
var resetTypes = []string{"On", "ForceOff", "GracefulShutdown", "ForceRestart", "PushPowerButton"}

// blindResetTypes press the same button whatever the host's state, so they
// are all a board without its power LED wired can offer.
var blindResetTypes = []string{"ForceRestart", "PushPowerButton"}

// offeredResetTypes are the ResetType values the system lists as allowed.
func (s *Service) offeredResetTypes() []string {
	if !s.deps.Power.LEDConnected() {
		return blindResetTypes
	}
	return resetTypes
}

// resetOps maps the ResetType values to what they do to the host.
var resetOps = map[string]hostpower.Op{
	"On":               hostpower.OpOn,
	"ForceOff":         hostpower.OpForceOff,
	"GracefulShutdown": hostpower.OpShutdown,
	"ForceRestart":     hostpower.OpReset,
	"PushPowerButton":  hostpower.OpPush,
}

// powerState is the PowerState property: "On", "Off", or null when unknown.
func (s *Service) powerState() any {
	switch s.deps.Power.State() {
	case hostpower.On:
		return "On"
	case hostpower.Off:
		return "Off"
	}
	return nil
}

func systems(c *gin.Context) {
	writeJSON(c, http.StatusOK, newCollection(systemsPath, "ComputerSystemCollection", "Computer System Collection", []string{systemPath}))
}

func (s *Service) system(c *gin.Context) {
	body := newResource(systemPath, "ComputerSystem.v1_13_0.ComputerSystem")
	body["Id"] = "1"
	body["Name"] = "Managed host"
	body["SystemType"] = "Physical"
	body["PowerState"] = s.powerState()
	body["VirtualMedia"] = link(systemMediaPath)
	body["Links"] = object{
		"Chassis":   links(chassisPath),
		"ManagedBy": links(managerPath),
	}
	body["Actions"] = object{
		"#" + resetAction: object{
			"target":                            resetPath,
			"ResetType@Redfish.AllowableValues": s.offeredResetTypes(),
		},
	}

	writeTagged(c, body)
}

// resetSettle is how long a reset waits after a press before it answers, so
// that a client that reads PowerState next has a fair chance of the new one.
// Tests shorten it.
var resetSettle = hostpower.Settle

// reset answers 204 once the press is done and has settled. The LED may still
// take longer: an ATX host can need seconds, and clients poll PowerState.
func (s *Service) reset(c *gin.Context) {
	params, ok := decodeParams(c)
	if !ok {
		return
	}
	for name := range params {
		if name != "ResetType" {
			writeError(c, http.StatusBadRequest, "ActionParameterNotSupported", "", name, resetAction)
			return
		}
	}
	if !present(params, "ResetType") {
		writeError(c, http.StatusBadRequest, "ActionParameterMissing", "", resetAction, "ResetType")
		return
	}

	var resetType string
	if err := json.Unmarshal(params["ResetType"], &resetType); err != nil {
		writeError(c, http.StatusBadRequest, "ActionParameterValueTypeError", "", string(params["ResetType"]), "ResetType", resetAction)
		return
	}

	op, ok := resetOps[resetType]
	if !ok {
		writeError(c, http.StatusBadRequest, "ActionParameterValueNotInList", "", resetType, "ResetType", resetAction)
		return
	}

	pressed, err := s.deps.Power.Do(op)
	switch {
	case errors.Is(err, hostpower.ErrUnknownState) && !s.deps.Power.LEDConnected():
		writeError(c, http.StatusBadRequest, "ActionNotSupported",
			"the power LED is not connected, so the power state is unknown and "+resetType+
				" cannot tell whether to press; use PushPowerButton or ForceRestart, or, if the LED header is wired, "+
				"turn on hardware.powerLed (Power LED connected, in the web UI's power menu)", resetAction)
		return
	case errors.Is(err, hostpower.ErrUnknownState):
		writeError(c, http.StatusConflict, "ActionNotSupported",
			"the power LED cannot be read, so "+resetType+" cannot tell whether to press; use PushPowerButton or ForceRestart", resetAction)
		return
	case err != nil:
		log.Errorf("redfish: %s: press: %s", resetType, err)
		writeError(c, http.StatusInternalServerError, "GeneralError", "the button press failed: "+err.Error())
		return
	case pressed:
		time.Sleep(resetSettle)
	}

	c.Status(http.StatusNoContent)
}
