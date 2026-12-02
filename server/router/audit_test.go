package router

import (
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/service/audit"
)

func TestRepeatedLoginsAreRecordedNowAndThen(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var got []string
	record := fewerLogins(func(e audit.Event) {
		got = append(got, strings.Join([]string{e.Action, e.Actor, e.IP, e.Outcome}, " "))
	}, func() time.Time { return now })
	expect := func(want ...string) {
		t.Helper()
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Fatalf("recorded %q, want %q", got, want)
		}
		got = nil
	}
	login := func(actor, ip, outcome string) {
		record(audit.Event{Action: "login", Actor: actor, IP: ip, Outcome: outcome})
	}

	login("admin", "10.0.0.1", audit.OutcomeOK)
	login("admin", "10.0.0.1", audit.OutcomeOK)
	login("admin", "10.0.0.2", audit.OutcomeOK)
	login("alice", "10.0.0.1", audit.OutcomeOK)
	expect("login admin 10.0.0.1 ok", "login admin 10.0.0.2 ok", "login alice 10.0.0.1 ok")

	// Failures: one a minute from an address. The next success is news.
	login("admin", "10.0.0.1", audit.OutcomeFail)
	login("nobody", "10.0.0.1", audit.OutcomeFail)
	login("admin", "10.0.0.1", audit.OutcomeOK)
	expect("login admin 10.0.0.1 fail", "login admin 10.0.0.1 ok")
	now = now.Add(loginFailRepeat)
	login("nobody", "10.0.0.1", audit.OutcomeFail)
	expect("login nobody 10.0.0.1 fail")

	now = now.Add(loginRepeat)
	login("admin", "10.0.0.1", audit.OutcomeOK)
	expect("login admin 10.0.0.1 ok")

	// Anything else passes.
	record(audit.Event{Action: "eject", Actor: "admin"})
	record(audit.Event{Action: "eject", Actor: "admin"})
	expect("eject admin  ", "eject admin  ")
}
