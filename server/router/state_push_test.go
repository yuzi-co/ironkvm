package router

import (
	"reflect"
	"testing"

	"NanoKVM-Server/proto"
)

func TestHidStatusKeyFollowsTheStateAndNotTheAges(t *testing.T) {
	status := func(state string, stateFor, observedAgo int64) any {
		return hidStatusKey(&proto.GetHidStatusRsp{Devices: []proto.HidDeviceStatus{{
			Name: "mouse-absolute", State: state, StateForMs: stateFor, ObservedMsAgo: observedAgo, WasAccepting: true,
		}}})
	}
	base := status("stalled", 1000, 1000)
	if !reflect.DeepEqual(base, status("stalled", 11000, 5000)) {
		t.Error("the ages alone must not push the status again")
	}
	if reflect.DeepEqual(base, status("accepting", 0, 0)) {
		t.Error("a state change must push the status")
	}
	// The page drops its warning once the observation is a minute old.
	if reflect.DeepEqual(base, status("stalled", 61000, 60000)) {
		t.Error("an observation that stops counting must push the status")
	}
}
