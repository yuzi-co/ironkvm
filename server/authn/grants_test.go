package authn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func grantStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pwd")
	store := NewStore(path)
	if _, _, err := store.Authenticate("admin", "admin"); err != nil {
		t.Fatal(err)
	}
	return store, path
}

func mustGet(t *testing.T, store *Store, username string) *User {
	t.Helper()
	user, err := store.Get(username)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// An account without stored grants, as every older server wrote it, keeps what
// the user role could do.
func TestAUserWithoutGrantsKeepsWhatTheRoleHad(t *testing.T) {
	user := &User{Role: RoleUser}
	want := []Grant{GrantConsoleView, GrantConsoleControl, GrantPower}
	if got := user.EffectiveGrants(); !reflect.DeepEqual(got, want) {
		t.Fatalf("grants %v, want %v", got, want)
	}
	if user.lacksDefaultGrant() {
		t.Fatal("the default set lacks a default grant")
	}
}

func TestEffectiveGrantsFollowTheRole(t *testing.T) {
	for _, info := range GrantCatalog() {
		if !(&User{Role: RoleAdmin}).Can(info.ID) {
			t.Errorf("an administrator lacks %s", info.ID)
		}
		viewer := &User{Role: RoleViewer, Grants: []Grant{info.ID}}
		if got := viewer.Can(info.ID); got != (info.ID == GrantConsoleView) {
			t.Errorf("a viewer with %s stored: Can = %v", info.ID, got)
		}
	}

	none := &User{Role: RoleUser, Grants: []Grant{}}
	if got := none.EffectiveGrants(); !reflect.DeepEqual(got, []Grant{GrantConsoleView}) {
		t.Errorf("an empty set: %v", got)
	}
	writer := &User{Role: RoleUser, Grants: []Grant{GrantLibraryWrite, "made.up"}}
	want := []Grant{GrantConsoleView, GrantLibraryRead, GrantLibraryWrite}
	if got := writer.EffectiveGrants(); !reflect.DeepEqual(got, want) {
		t.Errorf("implied grants: %v, want %v", got, want)
	}
}

// An empty set and no set mean different things, through the cache and the
// file alike.
func TestAnEmptyGrantSetSurvivesTheFile(t *testing.T) {
	store, path := grantStore(t)
	if err := store.CreateWithGrants("none", "valid-password", RoleUser, []Grant{}); err != nil {
		t.Fatal(err)
	}
	if err := store.Create("plain", "valid-password", RoleUser); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{store, NewStore(path)} {
		if user := mustGet(t, s, "none"); user.Grants == nil || user.Can(GrantPower) || user.Can(GrantConsoleControl) {
			t.Errorf("the empty set reads back as %v", user.EffectiveGrants())
		}
		if user := mustGet(t, s, "plain"); user.Grants != nil || !user.Can(GrantPower) {
			t.Errorf("no set reads back as %#v", user.Grants)
		}
	}
	clone := (&database{Users: []User{{Grants: []Grant{}}, {}}}).clone()
	if clone.Users[0].Grants == nil || clone.Users[1].Grants != nil {
		t.Error("a clone mixes up an empty set and no set")
	}
}

func TestUpdateGrantsEndsTheSessions(t *testing.T) {
	store, _ := grantStore(t)
	if err := store.Create("alice", "valid-password", RoleUser); err != nil {
		t.Fatal(err)
	}
	before := mustGet(t, store, "alice").TokenVersion

	none := []Grant{}
	user, err := store.Update("admin", "alice", UserPatch{Grants: &none})
	if err != nil {
		t.Fatal(err)
	}
	if user.TokenVersion == before || user.Can(GrantPower) {
		t.Fatalf("token version %d (was %d), grants %v", user.TokenVersion, before, user.EffectiveGrants())
	}

	again, err := store.Update("admin", "alice", UserPatch{Grants: &none})
	if err != nil || again.TokenVersion != user.TokenVersion {
		t.Fatalf("the same grants again: version %d, %v", again.TokenVersion, err)
	}

	for _, bad := range [][]Grant{{"made.up"}, {GrantPower, GrantPower}} {
		if _, err := store.Update("admin", "alice", UserPatch{Grants: &bad}); err == nil {
			t.Errorf("%v was taken", bad)
		}
		if err := store.CreateWithGrants("bob", "valid-password", RoleUser, bad); err == nil {
			t.Errorf("an account with %v was created", bad)
		}
	}
}

// A server that predates the grants gives every user console control and
// power, so it must not be able to log in one who lacks either.
func TestARestrictedUserCannotLogInOnAnOlderServer(t *testing.T) {
	store, path := grantStore(t)
	for name, grants := range map[string][]Grant{
		"restricted": {GrantLibraryRead},
		"more":       {GrantConsoleControl, GrantPower, GrantDevice},
	} {
		if err := store.CreateWithGrants(name, "valid-password", RoleUser, grants); err != nil {
			t.Fatal(err)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk database
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	for _, user := range onDisk.Users {
		if user.Username == "admin" {
			continue
		}
		if got, want := strings.HasPrefix(user.PasswordHash, "$2"), user.Username == "more"; got != want {
			t.Errorf("%s: a usable hash on disk is %v", user.Username, got)
		}
	}

	for _, s := range []*Store{store, NewStore(path)} {
		for _, name := range []string{"restricted", "more"} {
			if _, ok, err := s.Authenticate(name, "valid-password"); err != nil || !ok {
				t.Errorf("%s cannot log in here: %v, %v", name, ok, err)
			}
		}
	}

	// Back to the default set: the hash is usable on disk again.
	grants := DefaultGrants()
	if _, err := store.Update("admin", "restricted", UserPatch{Grants: &grants}); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(path); strings.Contains(string(data), grantsHashPrefix) {
		t.Error("the hash is still marked")
	}
}

// Grants an account holds are kept while it has another role.
func TestGrantsComeBackWithTheUserRole(t *testing.T) {
	store, _ := grantStore(t)
	if err := store.CreateWithGrants("alice", "valid-password", RoleUser, []Grant{GrantLibraryRead}); err != nil {
		t.Fatal(err)
	}
	for _, role := range []Role{RoleViewer, RoleAdmin, RoleUser} {
		if _, err := store.Update("admin", "alice", UserPatch{Role: &role}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := store.Authenticate("alice", "valid-password"); err != nil || !ok {
			t.Fatalf("as %s: %v, %v", role, ok, err)
		}
	}
	user := mustGet(t, store, "alice")
	if !user.Can(GrantLibraryRead) || user.Can(GrantPower) {
		t.Fatalf("grants %v", user.EffectiveGrants())
	}
}
