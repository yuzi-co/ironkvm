package middleware

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/config"
	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// SameOrigin reports whether the request may act on the device.
//
// Browsers always attach an Origin header to cross-site POST requests and to
// websocket handshakes, so comparing it against the host the request was sent
// to is what stops a hostile page from riding the session cookie (CSRF and
// cross-site websocket hijacking). Requests without an Origin header come from
// non-browser clients, which cannot be driven by a web page, and are allowed.
//
// The port counts too: a page served by another program on the device, an
// add-on on its own port for example, is not the KVM. When the Host header
// names a port, the origin must use the same one. When it names none, the
// request came to a default port, and the origin must use a default port as
// well, 80 or 443: a reverse proxy may speak http to the device for a page
// the browser loaded over https, and with HTTPS on, plain http on the device
// only redirects, so the UI is never served from both.
//
// A reverse proxy that listens on another port, or passes on the Host without
// its port, would fail that test, so the host a proxy names in
// X-Forwarded-Host counts as well. A page cannot forge that header: a browser
// sends no custom header on a websocket handshake, and on a cross-site fetch
// only after a preflight the device never grants.
func SameOrigin(r *http.Request) bool {
	if r == nil {
		return false
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}

	if originMatchesHost(u, r.Host) {
		return true
	}

	forwarded := forwardedHost(r)
	return forwarded != "" && originMatchesHost(u, forwarded)
}

// originMatchesHost reports whether origin u names the host and port of a
// Host header.
func originMatchesHost(u *url.URL, host string) bool {
	if !strings.EqualFold(u.Hostname(), hostname(host)) {
		return false
	}
	return samePort(originPort(u), hostPort(host))
}

// forwardedHost is the host the client asked a reverse proxy for: the first
// entry of X-Forwarded-Host, with X-Forwarded-Port added when the entry names
// no port and the header gives one. It is "" without X-Forwarded-Host.
func forwardedHost(r *http.Request) string {
	host, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Host"), ",")
	host = strings.TrimSpace(host)
	if host == "" || hostPort(host) != "" {
		return host
	}
	port, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Port"), ",")
	port = strings.TrimSpace(port)
	if port == "" {
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}

// originPort is the port of an origin, the default of its scheme when it
// names none, or "" for a scheme without one.
func originPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	}
	return ""
}

// hostPort is the port a Host header names, or "" when it names none.
func hostPort(hostport string) string {
	if _, port, err := net.SplitHostPort(hostport); err == nil {
		return port
	}
	return ""
}

func samePort(origin, host string) bool {
	if host == "" {
		return origin == "80" || origin == "443"
	}
	return origin == host
}

// allowByOrigin applies SameOrigin unless authentication is switched off, a
// mode in which the API is deliberately open (main.go also enables permissive
// CORS there) and origin enforcement would contradict the operator's choice.
func allowByOrigin(r *http.Request) bool {
	if config.GetInstance().Authentication == "disable" {
		return true
	}

	return SameOrigin(r)
}

func hostname(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.Trim(host, "[]")
	}

	return strings.Trim(hostport, "[]")
}

// ForbiddenOrigin is the data of a 403 that refused a request's origin. Both
// names are ones the requester already holds: the Origin it sent and the Host
// the device saw. A page behind a reverse proxy that rewrites Host reads them
// to tell the operator which names disagree (ironkvm-dist#178).
type ForbiddenOrigin struct {
	Origin string `json:"origin"`
	Host   string `json:"host"`
}

// originHost is the host part of an Origin header, or the header as sent when
// it does not parse.
func originHost(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		return u.Host
	}
	return origin
}

const originLogInterval = time.Minute

var (
	originLogMu   sync.Mutex
	originLogLast time.Time
	// originNow and originWarn are vars so a test can drive the clock and
	// watch the log.
	originNow  = time.Now
	originWarn = func(origin, host string) {
		log.Warnf("rejected request from origin %s to host %s: a reverse proxy in front of the device must pass the original Host header", origin, host)
	}
)

// logForbiddenOrigin warns about a refused origin at most once a minute. A page
// whose socket keeps retrying would otherwise fill the log.
func logForbiddenOrigin(origin, host string) {
	originLogMu.Lock()
	now := originNow()
	if !originLogLast.IsZero() && now.Sub(originLogLast) < originLogInterval {
		originLogMu.Unlock()
		return
	}
	originLogLast = now
	originLogMu.Unlock()

	originWarn(origin, host)
}

// OriginCheck answers a page that asks whether the device accepts its origin.
// The route sits behind CheckToken, which refuses a foreign origin with a 403
// that names both hosts, so reaching here means origin and session both pass.
func OriginCheck(c *gin.Context) {
	(&proto.Response{}).OkRsp(c)
}
