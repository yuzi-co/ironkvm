package redfish

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/audit"
	"NanoKVM-Server/service/auth"
)

const principalKey = "redfish.principal"

// principal is who a request acts as.
type principal struct {
	username string
	admin    bool
	// sessionID is set when the request came with a session token.
	sessionID string
}

func currentPrincipal(c *gin.Context) principal {
	value, _ := c.Get(principalKey)
	p, _ := value.(principal)
	return p
}

// authenticate runs before every /redfish route. It accepts a session token
// or an API key in X-Auth-Token, or HTTP Basic credentials, and lets the
// public routes through without any.
func (s *Service) authenticate(c *gin.Context) {
	// Every answer carries it, the 204s from actions included.
	c.Header("OData-Version", "4.0")

	if s.deps.AuthDisabled() {
		c.Set(principalKey, principal{username: "admin", admin: true})
		c.Next()
		return
	}

	// Basic credentials a browser has cached would otherwise ride along on a
	// cross-site request, as a cookie does.
	if !middleware.SameOrigin(c.Request) {
		writeError(c, http.StatusForbidden, "InsufficientPrivilege", "cross-origin requests are refused")
		return
	}

	// OPTIONS on a public resource is public too.
	method := c.Request.Method
	if method == http.MethodOptions {
		method = http.MethodGet
	}
	if publicRoutes[method+" "+c.FullPath()] {
		c.Next()
		return
	}

	if token := c.GetHeader("X-Auth-Token"); token != "" {
		p, ok := s.tokenPrincipal(token)
		if !ok {
			unauthorized(c)
			return
		}
		c.Set(principalKey, p)
		c.Next()
		return
	}

	if username, password, ok := c.Request.BasicAuth(); ok {
		user, ok := s.checkPassword(c, username, password)
		if !ok {
			return
		}
		c.Set(principalKey, principal{username: user.Username, admin: user.Role == authn.RoleAdmin})
		c.Next()
		return
	}

	unauthorized(c)
}

// tokenPrincipal resolves X-Auth-Token: a session token first, then an API
// key. A session whose account has since been disabled, deleted or had its
// password changed is ended here.
func (s *Service) tokenPrincipal(token string) (principal, bool) {
	if sess, ok := s.sessions.byToken(token); ok {
		user, err := s.deps.Accounts.ValidateToken(sess.username, sess.tokenVersion)
		if err == nil && !user.Can(authn.GrantPower) {
			err = errors.New("account without power control")
		}
		if err != nil {
			s.sessions.remove(sess.id)
			return principal{}, false
		}
		return principal{username: user.Username, admin: user.Role == authn.RoleAdmin, sessionID: sess.id}, true
	}

	username, ok := s.deps.APIKeyUser(token)
	if !ok {
		return principal{}, false
	}
	user, err := s.deps.Accounts.Get(username)
	if err != nil || !user.Enabled || !user.Can(authn.GrantPower) {
		return principal{}, false
	}
	return principal{username: user.Username, admin: user.Role == authn.RoleAdmin}, true
}

// checkPassword checks one set of credentials under the login's brute-force
// limit. On failure it has answered already.
func (s *Service) checkPassword(c *gin.Context, username, password string) (*authn.User, bool) {
	ip := c.RemoteIP()
	if s.deps.Limiter.Locked(ip, username) {
		unauthorized(c)
		return nil, false
	}

	// Credentials that passed within the last minute, for the account as it
	// is now, skip the bcrypt. They skip the count of checks in flight too,
	// so a client sending many requests at once with the right password is
	// not refused for it.
	if user, err := s.deps.Accounts.Get(username); err == nil && user.Enabled && user.Can(authn.GrantPower) && s.credentials.has(user, password) {
		return user, true
	}

	check, ok := s.deps.Limiter.Begin(ip, username)
	if !ok {
		unauthorized(c)
		return nil, false
	}
	defer check.Done()

	user, ok, err := s.deps.Accounts.Authenticate(username, password)
	if err != nil {
		log.Errorf("redfish: load accounts: %s", err)
		writeError(c, http.StatusInternalServerError, "GeneralError", "authentication unavailable")
		return nil, false
	}
	if !ok {
		check.Failed()
		s.auditLogin(ip, username, nil, audit.OutcomeFail, "wrong username or password")
		time.Sleep(s.deps.FailureDelay)
		unauthorized(c)
		return nil, false
	}

	// Begin counts the checks in flight, so guesses sent at once cannot all
	// pass it. A lockout can still land while this check ran, put on the
	// address by the web login: a right password is refused then, as it
	// would have been had it come a moment later.
	if s.deps.Limiter.Locked(ip, username) {
		unauthorized(c)
		return nil, false
	}

	// Redfish reaches the power controls, so it takes the power grant. Answered
	// like a wrong password.
	if !user.Can(authn.GrantPower) {
		s.auditLogin(ip, username, user, audit.OutcomeDenied, "no power control")
		unauthorized(c)
		return nil, false
	}

	check.Succeeded()

	// The web UI makes such an account choose a password before it may do
	// anything else, and Redfish has no way to, as with VNC.
	if user.MustChangePassword {
		s.auditLogin(ip, username, user, audit.OutcomeDenied, "the password must be changed first")
		writeError(c, http.StatusForbidden, "InsufficientPrivilege", "change the password in the web UI first")
		return nil, false
	}

	s.credentials.remember(user, password)
	s.auditLogin(ip, username, user, audit.OutcomeOK, "")
	return user, true
}

// auditLogin records a password check. Credentials the cache answers for are
// not checked again, so a client that sends them on every request is recorded
// when they enter the cache. user is nil when the check failed.
func (s *Service) auditLogin(ip, username string, user *authn.User, outcome, detail string) {
	e := audit.Event{
		Actor:    username,
		Via:      "redfish",
		IP:       ip,
		Category: audit.CategoryAuth,
		Action:   "login",
		Outcome:  outcome,
		Detail:   detail,
	}
	if user != nil {
		e.Actor, e.Role = user.Username, string(user.Role)
	}
	s.deps.Audit(e)
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", `Basic realm="IronKVM"`)
	writeError(c, http.StatusUnauthorized, "NoValidSession", "")
}

// adminOnly wraps a handler that changes something: pressing a button,
// changing media, or ending another user's session.
func adminOnly(handler gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !currentPrincipal(c).admin {
			writeError(c, http.StatusForbidden, "InsufficientPrivilege", "")
			return
		}
		handler(c)
	}
}

// LoginLimiter applies the web login's brute-force limit from service/auth,
// counted per address and account: a success for one account must not wipe
// the failures against another, or a single valid account would buy
// unlimited guesses at the admin's password. A lockout the web login put on
// the whole address applies here too.
type LoginLimiter struct{}

// limiterKey is the record Redfish failures count under in the web login's
// table. It cannot clash with an address, which never holds a "/".
func limiterKey(ip, username string) string {
	return ip + "/" + username
}

func (LoginLimiter) Locked(ip, username string) bool {
	if locked, _, _ := auth.CheckLoginAttempt(ip); locked {
		return true
	}
	locked, _, _ := auth.CheckLoginAttempt(limiterKey(ip, username))
	return locked
}

func (l LoginLimiter) Begin(ip, username string) (PasswordCheck, bool) {
	if locked, _, _ := auth.CheckLoginAttempt(ip); locked {
		return nil, false
	}
	attempt, locked, _, _ := auth.BeginLoginAttempt(limiterKey(ip, username))
	if locked {
		return nil, false
	}
	return loginCheck{attempt}, true
}

// Failed and Succeeded record an outcome without a check admitted by Begin.
// IPMI uses them: its check spans the RAKP messages, and RAKP2 hands out a
// hash of the password that can be guessed at offline whatever the limit.
func (LoginLimiter) Failed(ip, username string) {
	auth.RecordLoginFailure(limiterKey(ip, username))
}

func (LoginLimiter) Succeeded(ip, username string) {
	auth.ClearLoginAttempt(limiterKey(ip, username))
}

// loginCheck is a PasswordCheck on the web login's table.
type loginCheck struct{ attempt *auth.LoginAttempt }

func (c loginCheck) Failed()    { c.attempt.Failed() }
func (c loginCheck) Succeeded() { c.attempt.Succeeded() }
func (c loginCheck) Done()      { c.attempt.Done() }
