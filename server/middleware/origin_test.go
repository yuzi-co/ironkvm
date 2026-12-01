package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func requestWithOrigin(host string, origin string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/vm/script/run", nil)
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	return r
}

func TestSameOriginAllowsRequestWithoutOriginHeader(t *testing.T) {
	// Non-browser clients (curl, scripts, the picoclaw agent) send no Origin.
	// Browsers always send one on cross-site POSTs and websocket handshakes,
	// so absence cannot be forged by a page and must stay allowed.
	if !SameOrigin(requestWithOrigin("nanokvm.local", "")) {
		t.Fatal("request without an Origin header must be allowed")
	}
}

func TestSameOriginAllowsMatchingHost(t *testing.T) {
	if !SameOrigin(requestWithOrigin("nanokvm.local", "http://nanokvm.local")) {
		t.Fatal("same-host origin must be allowed")
	}
}

func TestSameOriginAllowsMatchingHostAndPort(t *testing.T) {
	if !SameOrigin(requestWithOrigin("nanokvm.local:8080", "http://nanokvm.local:8080")) {
		t.Fatal("same host:port origin must be allowed")
	}
}

func TestSameOriginAllowsHttpsOriginOnHttpHost(t *testing.T) {
	// The device serves the same UI over both http:80 and https:443, so a
	// request from one to the other is still the same device.
	if !SameOrigin(requestWithOrigin("nanokvm.local", "https://nanokvm.local")) {
		t.Fatal("https origin on the same host must be allowed")
	}
}

func TestSameOriginAllowsIPv6Host(t *testing.T) {
	if !SameOrigin(requestWithOrigin("[fe80::1]:443", "https://[fe80::1]")) {
		t.Fatal("matching IPv6 origin must be allowed")
	}
}

func TestSameOriginRejectsForeignHost(t *testing.T) {
	if SameOrigin(requestWithOrigin("nanokvm.local", "https://evil.example.com")) {
		t.Fatal("cross-site origin must be rejected")
	}
}

func TestSameOriginRejectsForeignHostSharingSuffix(t *testing.T) {
	if SameOrigin(requestWithOrigin("nanokvm.local", "https://evilnanokvm.local")) {
		t.Fatal("origin that merely shares a suffix must be rejected")
	}
}

func TestSameOriginRejectsNullOrigin(t *testing.T) {
	// Sandboxed iframes and some redirects produce "null".
	if SameOrigin(requestWithOrigin("nanokvm.local", "null")) {
		t.Fatal("null origin must be rejected")
	}
}

func TestSameOriginRejectsUnparsableOrigin(t *testing.T) {
	if SameOrigin(requestWithOrigin("nanokvm.local", "://not a url")) {
		t.Fatal("unparsable origin must be rejected")
	}
}

func TestSameOriginRejectsOriginWithoutHost(t *testing.T) {
	if SameOrigin(requestWithOrigin("nanokvm.local", "file://")) {
		t.Fatal("origin without a host must be rejected")
	}
}

func TestSameOriginRejectsOtherPortOnSameHost(t *testing.T) {
	// Another program on the device, on its own port, is not the KVM.
	if SameOrigin(requestWithOrigin("nanokvm.local", "http://nanokvm.local:8080")) {
		t.Fatal("origin on another port must be rejected when the request came to a default port")
	}
	if SameOrigin(requestWithOrigin("nanokvm.local:8443", "https://nanokvm.local:9000")) {
		t.Fatal("origin on another port must be rejected")
	}
	if SameOrigin(requestWithOrigin("nanokvm.local:8443", "https://nanokvm.local")) {
		t.Fatal("origin on the default port must be rejected when the request names another")
	}
}

func TestSameOriginAllowsDefaultPortOrigins(t *testing.T) {
	// A reverse proxy that serves https may reach the device over http and
	// pass the Host header without a port.
	for _, origin := range []string{"https://kvm.example", "https://kvm.example:443", "http://kvm.example"} {
		if !SameOrigin(requestWithOrigin("kvm.example", origin)) {
			t.Fatalf("%s must be allowed for a Host without a port", origin)
		}
	}
}

func requestViaProxy(host, origin, fwdHost, fwdPort string) *http.Request {
	r := requestWithOrigin(host, origin)
	if fwdHost != "" {
		r.Header.Set("X-Forwarded-Host", fwdHost)
	}
	if fwdPort != "" {
		r.Header.Set("X-Forwarded-Port", fwdPort)
	}
	return r
}

func TestSameOriginAllowsProxyOnOtherPort(t *testing.T) {
	// A proxy on 8443 that passes on Host without its port.
	if !SameOrigin(requestViaProxy("kvm.example", "https://kvm.example:8443", "kvm.example:8443", "")) {
		t.Fatal("origin matching X-Forwarded-Host must be allowed")
	}
	if !SameOrigin(requestViaProxy("kvm.example", "https://kvm.example:8443", "kvm.example", "8443")) {
		t.Fatal("origin matching X-Forwarded-Host and X-Forwarded-Port must be allowed")
	}
}

func TestSameOriginAllowsProxyRewritingHost(t *testing.T) {
	if !SameOrigin(requestViaProxy("10.0.0.5", "https://kvm.example", "kvm.example, other", "")) {
		t.Fatal("origin matching the first X-Forwarded-Host must be allowed")
	}
}

func TestSameOriginRejectsOriginMatchingNeitherHost(t *testing.T) {
	if SameOrigin(requestViaProxy("kvm.example", "https://kvm.example:9000", "kvm.example:8443", "")) {
		t.Fatal("origin on a port neither host names must be rejected")
	}
	if SameOrigin(requestViaProxy("kvm.example", "https://evil.example", "kvm.example", "")) {
		t.Fatal("foreign origin must be rejected behind a proxy")
	}
}
