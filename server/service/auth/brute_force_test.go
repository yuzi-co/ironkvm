package auth

import (
	"fmt"
	"testing"
	"time"

	"NanoKVM-Server/config"
)

// useLockout turns brute-force protection on for the duration of a test and
// clears any state left behind by another one.
func useLockout(t *testing.T, maxFailures int) {
	t.Helper()

	conf := config.GetInstance()

	originalDuration := conf.Security.LoginLockoutDuration
	originalFailures := conf.Security.LoginMaxFailures

	conf.Security.LoginLockoutDuration = 600
	conf.Security.LoginMaxFailures = maxFailures

	t.Cleanup(func() {
		conf.Security.LoginLockoutDuration = originalDuration
		conf.Security.LoginMaxFailures = originalFailures

		loginMutex.Lock()
		defer loginMutex.Unlock()
		loginAttempts = make(map[string]*loginAttempt)
	})

	loginMutex.Lock()
	defer loginMutex.Unlock()
	loginAttempts = make(map[string]*loginAttempt)
}

func isLockedOut(ip string) bool {
	locked, _, _ := CheckLoginAttempt(ip)
	return locked
}

// An attacker who can reach the device from many addresses must not be able to
// wash out the record of an address that is already locked out.
func TestLockoutSurvivesRecordPressure(t *testing.T) {
	useLockout(t, 2)

	const victim = "192.0.2.10"

	RecordLoginFailure(victim)
	RecordLoginFailure(victim)

	if !isLockedOut(victim) {
		t.Fatal("victim should be locked out after reaching the failure limit")
	}

	for i := range maxLoginAttemptsRecords * 2 {
		RecordLoginFailure(fmt.Sprintf("198.51.100.%d", i))
	}

	if !isLockedOut(victim) {
		t.Fatal("lockout was lost while other addresses filled the table")
	}
}

func TestRecordTableStaysBounded(t *testing.T) {
	useLockout(t, 5)

	for i := range maxLoginAttemptsRecords * 2 {
		RecordLoginFailure(fmt.Sprintf("203.0.113.%d", i))
	}

	loginMutex.Lock()
	size := len(loginAttempts)
	loginMutex.Unlock()

	if size > maxLoginAttemptsRecords {
		t.Fatalf("table holds %d records, want at most %d", size, maxLoginAttemptsRecords)
	}
}

// Records for addresses that have gone quiet are the ones worth reclaiming.
func TestStaleRecordsAreReclaimedBeforeActiveOnes(t *testing.T) {
	useLockout(t, 5)

	const recent = "192.0.2.20"

	loginMutex.Lock()
	for i := range maxLoginAttemptsRecords {
		loginAttempts[fmt.Sprintf("198.51.100.%d", i)] = &loginAttempt{
			failures:   1,
			lastFailed: time.Now().Add(-24 * time.Hour),
		}
	}
	loginMutex.Unlock()

	RecordLoginFailure(recent)

	loginMutex.Lock()
	_, kept := loginAttempts[recent]
	loginMutex.Unlock()

	if !kept {
		t.Fatal("the new record was dropped instead of a stale one")
	}
}

// Guesses sent at once must not all pass the check before the first of them
// has failed: no more checks are admitted than the source has failures left.
func TestParallelChecksAreBoundedByTheFailureLimit(t *testing.T) {
	useLockout(t, 3)

	const source = "192.0.2.30"

	var admitted []*LoginAttempt
	for range 10 {
		attempt, locked, _, _ := BeginLoginAttempt(source)
		if !locked {
			admitted = append(admitted, attempt)
		}
	}
	if len(admitted) != 3 {
		t.Fatalf("admitted %d checks at once, want 3", len(admitted))
	}

	for _, attempt := range admitted {
		attempt.Failed()
	}
	if !isLockedOut(source) {
		t.Fatal("not locked out after the admitted checks failed")
	}
	if _, locked, _, _ := BeginLoginAttempt(source); !locked {
		t.Fatal("a check was admitted under a lockout")
	}
}

// A check that ends without a verdict gives its place back, and leaves no
// record behind.
func TestDoneGivesThePlaceBack(t *testing.T) {
	useLockout(t, 1)

	const source = "192.0.2.31"

	attempt, locked, _, _ := BeginLoginAttempt(source)
	if locked {
		t.Fatal("first check refused")
	}
	if _, locked, _, _ := BeginLoginAttempt(source); !locked {
		t.Fatal("a second check was admitted while the only place was taken")
	}

	attempt.Done()
	attempt.Done()

	second, locked, _, _ := BeginLoginAttempt(source)
	if locked {
		t.Fatal("the place was not given back")
	}
	second.Done()

	loginMutex.Lock()
	size := len(loginAttempts)
	loginMutex.Unlock()
	if size != 0 {
		t.Fatalf("%d records left after checks that ended without a verdict", size)
	}
}

// A Failed after the deferred Done would still count; a Done after Failed
// must not give back a second place.
func TestAnAttemptEndsOnce(t *testing.T) {
	useLockout(t, 2)

	const source = "192.0.2.32"

	attempt, _, _, _ := BeginLoginAttempt(source)
	attempt.Failed()
	attempt.Done()

	loginMutex.Lock()
	record := *loginAttempts[source]
	loginMutex.Unlock()

	if record.failures != 1 || record.inFlight != 0 {
		t.Fatalf("failures %d, in flight %d; want 1 and 0", record.failures, record.inFlight)
	}
}

// An IPv6 client can take a new address from its /64 for every guess. The
// /64 is counted as well, with a larger budget than one address.
func TestIPv6FailuresCountForTheSlash64(t *testing.T) {
	useLockout(t, 2)

	for i := range 2 * prefixFailureFactor {
		RecordLoginFailure(fmt.Sprintf("2001:db8:1:2::%x", i+1))
	}

	if !isLockedOut("2001:db8:1:2::ffff") {
		t.Fatal("a fresh address in a /64 that used up its budget is not locked out")
	}
	if isLockedOut("2001:db8:1:3::1") {
		t.Fatal("the next /64 is locked out too")
	}
}

// One address in a /64 locks itself out long before it locks the link.
func TestOneIPv6AddressDoesNotLockItsNeighbours(t *testing.T) {
	useLockout(t, 2)

	RecordLoginFailure("2001:db8::1")
	RecordLoginFailure("2001:db8::1")

	if !isLockedOut("2001:db8::1") {
		t.Fatal("the address is not locked out")
	}
	if isLockedOut("2001:db8::2") {
		t.Fatal("a neighbour in the /64 is locked out by one address's failures")
	}
}

// A success clears the address, not the /64 it shares with other hosts.
func TestSuccessClearsTheAddressNotThePrefix(t *testing.T) {
	useLockout(t, 2)

	RecordLoginFailure("2001:db8::1")

	attempt, _, _, _ := BeginLoginAttempt("2001:db8::1")
	attempt.Succeeded()

	loginMutex.Lock()
	_, addressKept := loginAttempts["2001:db8::1"]
	prefix, prefixKept := loginAttempts[prefixKeyMark+"2001:db8::/64"]
	loginMutex.Unlock()

	if addressKept {
		t.Fatal("the address record survived a success")
	}
	if !prefixKept || prefix.failures != 1 {
		t.Fatal("the /64 lost its count on a success")
	}
}

func TestLimitKeys(t *testing.T) {
	cases := []struct {
		source string
		want   []string
	}{
		{"192.0.2.1", []string{"192.0.2.1"}},
		{"::ffff:192.0.2.1", []string{"192.0.2.1"}},
		{"::1", []string{"::1"}},
		{"fe80::1%eth0", []string{"fe80::1", prefixKeyMark + "fe80::/64"}},
		{"2001:db8:1:2:3:4:5:6", []string{"2001:db8:1:2:3:4:5:6", prefixKeyMark + "2001:db8:1:2::/64"}},
		{"2001:db8::1/admin", []string{"2001:db8::1/admin", prefixKeyMark + "2001:db8::/64/admin"}},
		{"192.0.2.1/admin", []string{"192.0.2.1/admin"}},
		{"not an address", []string{"not an address"}},
	}

	for _, tc := range cases {
		var got []string
		for _, k := range limitKeys(tc.source) {
			got = append(got, k.key)
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("limitKeys(%q) = %v, want %v", tc.source, got, tc.want)
		}
	}
}
