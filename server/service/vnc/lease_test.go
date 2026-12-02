package vnc

import (
	"bytes"
	"io"
	"testing"
	"time"

	"NanoKVM-Server/config"
)

func (h *harness) heldSession(t *testing.T) heldSession {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		if len(h.held) > 0 {
			held := h.held[0]
			h.mu.Unlock()
			return held
		}
		h.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the session was not put on watch")
	return heldSession{}
}

// A session is watched with the account it was opened with, and ends when the
// watch says so, with its keys released.
func TestARevokedAccountEndsTheSession(t *testing.T) {
	h := newHarness(t, config.VNC{})
	c := h.connect(t)
	held := h.heldSession(t)
	if held.user != "admin" || !held.valid() {
		t.Fatalf("held as %q, valid %v", held.user, held.valid())
	}
	delete(h.srv.deps.Accounts.(fakeAccounts), "admin")
	if held.valid() {
		t.Fatal("still valid without the account")
	}

	_, input := h.session(t, 0)
	held.end()
	_, _ = io.Copy(io.Discard, c.r)
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, _, closed := input.snapshot()
		h.mu.Lock()
		released := h.released
		h.mu.Unlock()
		if closed && released == 1 && h.srv.State().Session == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("input closed %v, released %d, session %v", closed, released, h.srv.State().Session)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A plain VNC session lasts while the password it used is the password and the
// method is on.
func TestAPlainSessionFollowsThePasswordAndTheSetting(t *testing.T) {
	h := newHarness(t, config.VNC{VNCAuth: true})
	_ = h.password.Set("secret12")
	c := dial(t, h.addr)
	if types := c.securityTypes("RFB 003.008\n"); !bytes.Contains(types, []byte{securityVNCAuth}) {
		t.Fatalf("security types %v", types)
	}
	c.write([]byte{securityVNCAuth})
	response, err := vncAuthResponse("secret12", c.read(16))
	if err != nil {
		t.Fatal(err)
	}
	c.write(response)
	if code, reason := c.securityResult(); code != 0 {
		t.Fatalf("refused: %s", reason)
	}
	c.init()

	valid := h.heldSession(t).valid
	if !valid() {
		t.Fatal("not valid at the start")
	}
	_ = h.password.Set("other123")
	if valid() {
		t.Fatal("valid with another password")
	}
	_ = h.password.Set("secret12")
	h.updateSettings(func(s *config.VNC) { s.VNCAuth = false })
	if valid() {
		t.Fatal("valid with the method off")
	}
}
