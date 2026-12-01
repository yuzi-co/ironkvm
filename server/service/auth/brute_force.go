package auth

import (
	"net/netip"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/config"
	"NanoKVM-Server/service/events"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type loginAttempt struct {
	failures int
	// inFlight counts the credential checks admitted by BeginLoginAttempt
	// that have not ended yet. They count against the limit like failures,
	// so guesses sent at once cannot all pass the check before the first of
	// them has failed.
	inFlight   int
	lastFailed time.Time
	lockoutEnd time.Time
}

const (
	maxLoginAttemptsRecords = 3000
	cleanupInterval         = 6 * time.Hour

	// staleRecordWindow is how long a record with no lockout on it is kept
	// after its last failure.
	staleRecordWindow = 30 * time.Minute

	// prefixFailureFactor is how many times an address's failure budget the
	// /64 around an IPv6 address gets. An IPv6 client usually holds a whole
	// /64 and can take a fresh address from it for every guess, so failures
	// are counted for the /64 as well. The /64 gets a larger budget because on
	// a LAN every host on the link shares it, and one host's typing mistakes
	// should not lock the others out.
	prefixFailureFactor = 4

	// prefixKeyMark starts the record key of a /64. Address keys never
	// start with it, and Redfish's "address/account" keys cannot form it.
	prefixKeyMark = "net "
)

var (
	loginAttempts = make(map[string]*loginAttempt)
	loginMutex    sync.Mutex
	cleanupOnce   sync.Once
)

// limitKey is one record a source's attempts count under, with the multiple
// of the failure limit that record allows.
type limitKey struct {
	key    string
	factor int
}

// limitKeys returns the records a source counts under. The first is always
// the source itself, normalised: an IPv4-mapped IPv6 address counts as the
// IPv4 address and a zone is dropped. A global or link-local IPv6 address also
// counts under its /64. A Redfish source "address/account" keeps its account
// on both keys, so failures for one account never lock another.
func limitKeys(source string) []limitKey {
	address, account, hasAccount := strings.Cut(source, "/")

	ip, err := netip.ParseAddr(address)
	if err != nil {
		return []limitKey{{key: source, factor: 1}}
	}
	ip = ip.WithZone("").Unmap()

	suffix := ""
	if hasAccount {
		suffix = "/" + account
	}

	keys := []limitKey{{key: ip.String() + suffix, factor: 1}}
	if ip.Is6() && !ip.IsLoopback() {
		prefix := netip.PrefixFrom(ip, 64).Masked()
		keys = append(keys, limitKey{key: prefixKeyMark + prefix.String() + suffix, factor: prefixFailureFactor})
	}

	return keys
}

// failureLimit is the number of failures, and checks in flight, a record
// allows before it is refused.
func failureLimit(conf *config.Config, k limitKey) int {
	limit := conf.Security.LoginMaxFailures
	if limit < 1 {
		limit = 1
	}

	return limit * k.factor
}

// startCleanupRoutine starts a background routine to clean up memory
func startCleanupRoutine() {
	conf := config.GetInstance()
	if conf.Security.LoginLockoutDuration <= 0 {
		return
	}

	go func() {
		ticker := time.NewTicker(cleanupInterval)
		for range ticker.C {
			loginMutex.Lock()
			now := time.Now()
			for ip, attempt := range loginAttempts {
				if isExpiredLocked(attempt, now) {
					delete(loginAttempts, ip)
				}
			}
			loginMutex.Unlock()
		}
	}()
}

// GetClientIP gets a reliable real IP
func GetClientIP(c *gin.Context) string {
	ip := c.RemoteIP()
	if ip == "" {
		ip = c.ClientIP()
	}
	return ip
}

const lockedMessage = "Account locked due to too many failed attempts, please try again later"

// lockedOutLocked reports whether a record is under a lockout, and forgets
// the failures of one that has run out.
func lockedOutLocked(attempt *loginAttempt, now time.Time) bool {
	if now.Before(attempt.lockoutEnd) {
		return true
	}

	if !attempt.lockoutEnd.IsZero() {
		attempt.failures = 0
		attempt.lockoutEnd = time.Time{}
	}

	return false
}

// CheckLoginAttempt checks if a login attempt is allowed based on brute-force protection rules.
// Returning true means the IP/System is locked out, and an error string and error code are returned.
//
// It only looks. A caller that goes on to check a credential uses
// BeginLoginAttempt instead, which also counts the check while it runs.
func CheckLoginAttempt(clientIP string) (bool, int, string) {
	conf := config.GetInstance()
	if conf.Security.LoginLockoutDuration <= 0 {
		return false, 0, ""
	}

	cleanupOnce.Do(startCleanupRoutine)

	loginMutex.Lock()
	defer loginMutex.Unlock()

	now := time.Now()
	for _, k := range limitKeys(clientIP) {
		if attempt, exists := loginAttempts[k.key]; exists && lockedOutLocked(attempt, now) {
			log.Debugf("login blocked for %s: too many failed attempts (until %s)", k.key, attempt.lockoutEnd)
			return true, -5, lockedMessage
		}
	}

	return false, 0, ""
}

// LoginAttempt is one credential check admitted by BeginLoginAttempt. It
// holds a place in its source's failure budget until it ends. Every attempt
// ends exactly once: with Failed, with Succeeded, or with Done, which a caller
// defers so that any other way out also gives the place back. Calls after the
// first only do what is left: a Failed after a Done still counts the failure.
type LoginAttempt struct {
	source string
	keys   []limitKey
	ended  bool
}

// BeginLoginAttempt admits one credential check from clientIP, or refuses it
// when the source is locked out or already has as many checks in flight as it
// has failures left. The check and the count happen under one lock.
func BeginLoginAttempt(clientIP string) (*LoginAttempt, bool, int, string) {
	attempt := &LoginAttempt{source: clientIP}

	conf := config.GetInstance()
	if conf.Security.LoginLockoutDuration <= 0 {
		attempt.ended = true
		return attempt, false, 0, ""
	}

	cleanupOnce.Do(startCleanupRoutine)

	loginMutex.Lock()
	defer loginMutex.Unlock()

	now := time.Now()
	keys := limitKeys(clientIP)

	for _, k := range keys {
		record, exists := loginAttempts[k.key]
		if !exists {
			continue
		}
		if lockedOutLocked(record, now) {
			log.Debugf("login blocked for %s: too many failed attempts (until %s)", k.key, record.lockoutEnd)
			return attempt, true, -5, lockedMessage
		}
		if record.failures+record.inFlight >= failureLimit(conf, k) {
			log.Debugf("login blocked for %s: %d failures and %d checks in flight", k.key, record.failures, record.inFlight)
			return attempt, true, -5, lockedMessage
		}
	}

	for _, k := range keys {
		record := recordLocked(k.key)
		if record == nil {
			continue
		}
		record.inFlight++
		attempt.keys = append(attempt.keys, k)
	}

	return attempt, false, 0, ""
}

// releaseLocked gives back the attempt's places in flight, once.
func (a *LoginAttempt) releaseLocked() {
	if a.ended {
		return
	}
	a.ended = true

	for _, k := range a.keys {
		if record, exists := loginAttempts[k.key]; exists && record.inFlight > 0 {
			record.inFlight--
		}
	}
}

// Failed ends the attempt as a failure and counts it against the source.
func (a *LoginAttempt) Failed() (bool, int, string) {
	loginMutex.Lock()
	a.releaseLocked()
	loginMutex.Unlock()

	return RecordLoginFailure(a.source)
}

// Succeeded ends the attempt as a success and clears the source's own record.
// The /64 around an IPv6 source keeps its count, so a success on one address
// does not hand a fresh budget to every other address on the link.
func (a *LoginAttempt) Succeeded() {
	loginMutex.Lock()
	a.releaseLocked()
	loginMutex.Unlock()

	ClearLoginAttempt(a.source)
}

// Done ends the attempt without counting it either way, and drops a record
// that holds nothing else.
func (a *LoginAttempt) Done() {
	loginMutex.Lock()
	defer loginMutex.Unlock()

	if a.ended {
		return
	}
	a.releaseLocked()

	for _, k := range a.keys {
		record, exists := loginAttempts[k.key]
		if exists && record.failures == 0 && record.inFlight == 0 && record.lockoutEnd.IsZero() {
			delete(loginAttempts, k.key)
		}
	}
}

// recordLocked returns the record for key, making room for a new one when the
// table is full. It returns nil only when no record can be given up.
func recordLocked(key string) *loginAttempt {
	if record, exists := loginAttempts[key]; exists {
		return record
	}

	// Emptying the table here would hand every locked-out address a clean
	// slate, so an attacker with a range to spend could stay ahead of the
	// limit forever by flushing it. Reclaim one record instead, and pick
	// the one worth the least.
	if len(loginAttempts) >= maxLoginAttemptsRecords && !evictOneRecordLocked() {
		log.Warn("login attempt records are full and every record is in use; not tracking this source")
		return nil
	}

	record := &loginAttempt{}
	loginAttempts[key] = record

	return record
}

// RecordLoginFailure records a failed login attempt for the given IP address.
func RecordLoginFailure(clientIP string) (bool, int, string) {
	// The notifier counts failures whether or not the lockout is on. The key
	// of a Redfish failure is "address/account"; only the address is told,
	// because a mistyped account name may be a password.
	source, _, _ := strings.Cut(clientIP, "/")
	events.Publish(events.Event{
		Type:       events.LoginFailure,
		Title:      "Failed login",
		Fields:     map[string]string{"source": source},
		NoSnapshot: true,
	})

	conf := config.GetInstance()
	if conf.Security.LoginLockoutDuration <= 0 {
		return false, 0, ""
	}

	cleanupOnce.Do(startCleanupRoutine)

	loginMutex.Lock()
	defer loginMutex.Unlock()

	now := time.Now()
	window := time.Duration(conf.Security.LoginLockoutDuration) * time.Second

	for _, k := range limitKeys(clientIP) {
		attempt := recordLocked(k.key)
		if attempt == nil {
			continue
		}

		// Failure time window: if it has been a long time since the last
		// failure (beyond the lockout duration), start the count again.
		if !attempt.lastFailed.IsZero() && now.Sub(attempt.lastFailed) > window {
			attempt.failures = 0
		}

		attempt.failures++
		attempt.lastFailed = now

		// Reach the failure limit, lock out
		if attempt.failures >= failureLimit(conf, k) {
			attempt.lockoutEnd = now.Add(window)
			log.Debugf("login failures reached threshold for %s, locking out until %s", k.key, attempt.lockoutEnd)
		}
	}

	return false, 0, ""
}

// evictOneRecordLocked frees a slot in the record table, reporting whether it
// managed to. Records are given up in order of how little they are still worth:
// ones that have expired, then ones that are merely counting failures, and a
// live lockout only when there is nothing else left. A record with a check in
// flight is never given up.
func evictOneRecordLocked() bool {
	now := time.Now()

	var (
		oldestUnlockedIP string
		oldestUnlocked   time.Time

		soonestLockoutIP string
		soonestLockout   time.Time
	)

	// One pass, reclaiming every record that has expired rather than stopping
	// at the first: the scan costs the same either way, and taking them all
	// keeps the next few insertions from repeating it.
	reclaimed := false

	for ip, attempt := range loginAttempts {
		if attempt.inFlight > 0 {
			continue
		}

		if isExpiredLocked(attempt, now) {
			delete(loginAttempts, ip)
			reclaimed = true

			continue
		}

		if attempt.lockoutEnd.IsZero() {
			if oldestUnlockedIP == "" || attempt.lastFailed.Before(oldestUnlocked) {
				oldestUnlockedIP = ip
				oldestUnlocked = attempt.lastFailed
			}

			continue
		}

		if soonestLockoutIP == "" || attempt.lockoutEnd.Before(soonestLockout) {
			soonestLockoutIP = ip
			soonestLockout = attempt.lockoutEnd
		}
	}

	if reclaimed {
		return true
	}

	if oldestUnlockedIP != "" {
		delete(loginAttempts, oldestUnlockedIP)
		return true
	}

	if soonestLockoutIP != "" {
		delete(loginAttempts, soonestLockoutIP)
		return true
	}

	return false
}

// isExpiredLocked reports whether a record has outlived its usefulness: either
// its lockout has run out, or it never had one and has gone quiet. A record
// with a check in flight is still in use.
func isExpiredLocked(attempt *loginAttempt, now time.Time) bool {
	if attempt.inFlight > 0 {
		return false
	}

	if !attempt.lockoutEnd.IsZero() {
		return now.After(attempt.lockoutEnd)
	}

	return now.Sub(attempt.lastFailed) > staleRecordWindow
}

// ClearLoginAttempt clears the failed login attempt record for an IP upon
// successful login. Only the source's own record is cleared; see Succeeded.
func ClearLoginAttempt(clientIP string) {
	conf := config.GetInstance()
	if conf.Security.LoginLockoutDuration <= 0 {
		return
	}

	loginMutex.Lock()
	defer loginMutex.Unlock()

	key := limitKeys(clientIP)[0].key
	if record, exists := loginAttempts[key]; exists && record.inFlight > 0 {
		// Another check from the same source is still running: keep its
		// place, drop the failures.
		record.failures = 0
		record.lockoutEnd = time.Time{}
		record.lastFailed = time.Time{}
		return
	}

	delete(loginAttempts, key)
}
