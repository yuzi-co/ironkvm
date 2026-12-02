package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/service/apikey"
)

// keyRequest runs a request that lasts until the test ends, as a websocket
// does, and returns its context.
func keyRequest(t *testing.T, secret string) context.Context {
	t.Helper()
	started := make(chan context.Context, 1)
	finish := make(chan struct{})
	done := make(chan struct{})
	r := gin.New()
	r.GET("/api/vm/terminal", CheckToken(), func(c *gin.Context) {
		started <- c.Request.Context()
		<-finish
	})
	go func() {
		defer close(done)
		req := httptest.NewRequest(http.MethodGet, "/api/vm/terminal", nil)
		req.Header.Set("X-API-Key", secret)
		r.ServeHTTP(httptest.NewRecorder(), req)
	}()
	t.Cleanup(func() { close(finish); <-done })
	select {
	case ctx := <-started:
		return ctx
	case <-time.After(5 * time.Second):
		t.Fatal("the request was refused")
		return nil
	}
}

func expectEnded(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatalf("a connection opened with an API key outlived %s", what)
	}
}

func TestRevokingAKeyEndsItsConnections(t *testing.T) {
	withAccounts(t)
	secret, key, err := apikey.Create("script", "admin")
	if err != nil {
		t.Fatal(err)
	}
	other := keyRequest(t, issueKey(t, "admin"))
	ctx := keyRequest(t, secret)
	if err := apikey.RevokeAny(key.ID); err != nil {
		t.Fatal(err)
	}
	RevokeAPIKey(key.ID)
	expectEnded(t, ctx, "the key")
	if other.Err() != nil {
		t.Fatal("revoking one key ended another's connection")
	}
}

// The handlers call RevokeUserSessions for every change to an account.
func TestAnAccountChangeEndsItsKeysConnections(t *testing.T) {
	withAccounts(t)
	ctx := keyRequest(t, issueKey(t, "admin"))
	RevokeUserSessions("admin")
	expectEnded(t, ctx, "a change to its account")
}

func TestSigningOutOtherSessionsKeepsKeyConnections(t *testing.T) {
	withAccounts(t)
	ctx := keyRequest(t, issueKey(t, "admin"))
	RevokeOtherSessions("admin", "some-session")
	if ctx.Err() != nil {
		t.Fatal("signing out other login sessions ended an API key's connection")
	}
}

// A change made behind the server's back is found by the recheck.
func TestTheRecheckEndsKeyConnections(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *authn.Store, string){
		"a revoked key": func(t *testing.T, _ *authn.Store, id string) {
			if err := apikey.RevokeAny(id); err != nil {
				t.Fatal(err)
			}
		},
		"a disabled account": func(t *testing.T, store *authn.Store, _ string) {
			enabled := false
			if _, err := store.Update("admin", "bob", authn.UserPatch{Enabled: &enabled}); err != nil {
				t.Fatal(err)
			}
		},
		"a lost role": func(t *testing.T, store *authn.Store, _ string) {
			role := authn.RoleUser
			if _, err := store.Update("admin", "bob", authn.UserPatch{Role: &role}); err != nil {
				t.Fatal(err)
			}
		},
		"a deleted account": func(t *testing.T, store *authn.Store, _ string) {
			if err := store.Delete("admin", "bob"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := withAccounts(t)
			if err := store.Create("bob", "valid-password", authn.RoleAdmin); err != nil {
				t.Fatal(err)
			}
			secret, key, err := apikey.Create("script", "bob")
			if err != nil {
				t.Fatal(err)
			}
			ctx := keyRequest(t, secret)
			activeSessions.recheck()
			if ctx.Err() != nil {
				t.Fatal("a good connection was ended")
			}
			change(t, store, key.ID)
			activeSessions.recheck()
			expectEnded(t, ctx, name)
		})
	}
}

func TestHoldSession(t *testing.T) {
	withAccounts(t)
	ended := make(chan struct{}, 8)
	end := func() { ended <- struct{}{} }
	expect := func(want int, what string) {
		t.Helper()
		if len(ended) != want {
			t.Fatalf("%s: ended %d times, want %d", what, len(ended), want)
		}
	}

	valid := true
	release := HoldSession("holder", func() bool { return valid }, end)
	activeSessions.recheck()
	expect(0, "a valid session")
	valid = false
	activeSessions.recheck()
	expect(1, "a session that is no longer valid")
	release()
	activeSessions.recheck()
	expect(1, "a released session")

	defer HoldSession("holder", func() bool { return true }, end)()
	RevokeUserSessions("holder")
	expect(2, "RevokeUserSessions")

	// The credential went before the watch began.
	defer HoldSession("holder", func() bool { return false }, end)()
	expect(3, "a session invalid from the start")
}
