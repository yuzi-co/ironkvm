package middleware

import (
	"fmt"
	"slices"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
)

// userRoutes is what every account with the user role may reach beyond what a
// viewer may (viewerRoutes): reads that tell nothing a viewer is kept from,
// and the account's own settings.
//
// Like viewerRoutes, userRoutes and grantRoutes list what is allowed, so a
// route added tomorrow is for administrators until someone decides otherwise
// here. The check runs where a request is authenticated (allowByRole).
var userRoutes = []string{
	"GET /api/auth/api-keys",
	"POST /api/auth/api-keys",
	"DELETE /api/auth/api-keys/:id",
	"GET /api/auth/totp",
	"POST /api/auth/totp/setup",
	"POST /api/auth/totp/enable",
	"POST /api/auth/totp/disable",
	"POST /api/auth/totp/recovery-codes",
	"POST /api/origin-check",

	"GET /api/edid/current",
	"GET /api/edid/presets",
	"GET /api/edid/presets/:id",
	"GET /api/edid/presets/:id/bin",
	"POST /api/edid/decode",
	"GET /api/hid/host-layout",
	"GET /api/hid/leds",
	"GET /api/hid/mode",
	"GET /api/hid/status",
	"GET /api/metrics",
	"GET /api/nut/state",
	"GET /api/stream/mjpeg/detect",
	"GET /api/vm/gpio",
	"GET /api/vm/gpio/power-led",
	"GET /api/vm/ion",
}

// grantRoutes is what each grant opens to an account with the user role. A
// route may be under more than one grant, and any of them opens it.
//
// A route here that has RequireRole(authn.RoleAdmin) in front of it is open to
// a user who holds the grant (see RequireRole), so listing a route is what
// hands it out.
var grantRoutes = map[authn.Grant][]string{
	authn.GrantConsoleControl: {
		// The socket carries the keyboard and mouse.
		"GET /api/ws",
		"POST /api/hid/autotap",
		"POST /api/hid/key",
		"POST /api/hid/macro/play",
		"GET /api/hid/macros",
		"POST /api/hid/paste",
		"POST /api/hid/paste/cancel",
		"POST /api/hid/paste/check",
		"GET /api/hid/paste/status",
		"GET /api/hid/sequence",
		"POST /api/hid/sequence/stop",
		"GET /api/hid/shortcut/leader-key",
		"GET /api/hid/shortcuts",
		// The encoder and the capture are shared by everyone who watches.
		"POST /api/stream/mjpeg/detect",
		"POST /api/stream/mjpeg/detect/stop",
		"POST /api/vm/hdmi/reset",
		"POST /api/vm/input-region",
		"POST /api/vm/screen",
		"GET /api/dashcam",
		"GET /api/dashcam/clips",
		"GET /api/dashcam/clips/:name",
		"POST /api/dashcam/save",
	},
	authn.GrantPower: {
		"POST /api/vm/gpio",
		"POST /api/network/wol",
		"GET /api/network/wol/check",
		"GET /api/network/wol/devices",
		"GET /api/network/wol/mac",
		"POST /api/network/wol/device",
		"DELETE /api/network/wol/mac",
		"POST /api/network/wol/mac/name",
		"GET /api/network/wol/scan",
		"GET /api/agent/power/confirmations",
		"POST /api/agent/power/confirmations/:id/confirm",
		"POST /api/agent/power/confirmations/:id/deny",
	},
	authn.GrantMediumAttach: {
		"POST /api/storage/drives/:id/eject",
		"POST /api/storage/drives/:id/insert",
		"POST /api/storage/image/mount",
		"POST /api/storage/url/eject",
		"POST /api/storage/url/mount",
		"POST /api/ventoy/eject",
		"POST /api/ventoy/insert",
	},
	authn.GrantLibraryRead: {
		"GET /api/download/image/enabled",
		"GET /api/download/image/netboot/update",
		"GET /api/download/image/status",
		"GET /api/storage/cdrom",
		"GET /api/storage/drives",
		"GET /api/storage/files",
		"GET /api/storage/files/download",
		"GET /api/storage/files/status",
		"GET /api/storage/image",
		"GET /api/storage/image/download",
		"GET /api/storage/image/mounted",
		"GET /api/storage/image/space",
		"GET /api/storage/url",
		"GET /api/ventoy/status",
		"GET /api/ventoy/update",
	},
	authn.GrantLibraryWrite: {
		"POST /api/download/file",
		"POST /api/download/image",
		"POST /api/download/image/cancel",
		"POST /api/download/image/netboot",
		"POST /api/download/image/netboot/update",
		"POST /api/download/image/netboot/update/check",
		"POST /api/storage/files/delete",
		"POST /api/storage/files/mkdir",
		"POST /api/storage/files/upload",
		"POST /api/storage/image/create",
		"POST /api/storage/image/delete",
		"POST /api/ventoy/images",
		"POST /api/ventoy/install",
		"POST /api/ventoy/uninstall",
		"POST /api/ventoy/update",
		"POST /api/ventoy/update/check",
	},
	authn.GrantTerminal: {
		"GET /api/vm/terminal",
		"DELETE /api/vm/script",
		"GET /api/vm/script",
		"POST /api/vm/script/run",
		"POST /api/vm/script/upload",
	},
	authn.GrantDevice: {
		"POST /api/hid/host-layout",
		"DELETE /api/hid/macro",
		"POST /api/hid/macro",
		"POST /api/hid/mode",
		"POST /api/hid/reset",
		"DELETE /api/hid/shortcut",
		"POST /api/hid/shortcut",
		"POST /api/hid/shortcut/leader-key",
		"GET /api/vm/cpufreq",
		"POST /api/vm/cpufreq",
		"GET /api/vm/device/usb-identity",
		"POST /api/vm/device/usb-identity",
		"GET /api/vm/device/usb-network",
		"POST /api/vm/device/usb-network",
		"GET /api/vm/device/virtual",
		"POST /api/vm/device/virtual",
		"POST /api/vm/device/virtual/apply",
		"POST /api/vm/failsafe/retry",
		"POST /api/vm/gpio/power-led",
		"POST /api/vm/hdmi/disable",
		"POST /api/vm/hdmi/enable",
		"POST /api/vm/hdmi/timeout",
		"POST /api/vm/hostname",
		"GET /api/vm/key-jiggler",
		"POST /api/vm/key-jiggler/",
		"GET /api/vm/mdns",
		"POST /api/vm/mdns/disable",
		"POST /api/vm/mdns/enable",
		"GET /api/vm/memory",
		"GET /api/vm/memory/limit",
		"POST /api/vm/memory/limit",
		"GET /api/vm/mouse-jiggler",
		"POST /api/vm/mouse-jiggler/",
		"GET /api/vm/oled",
		"POST /api/vm/oled",
		"GET /api/vm/swap",
		"POST /api/vm/swap",
		"GET /api/vm/video-clock",
		"POST /api/vm/video-clock",
		"POST /api/vm/web-title",
		"GET /api/vm/zram",
		"POST /api/vm/zram",
	},
	authn.GrantReboot: {
		"POST /api/vm/system/reboot",
	},
	authn.GrantSSH: {
		"GET /api/vm/ssh",
		"POST /api/vm/ssh/disable",
		"POST /api/vm/ssh/enable",
		"DELETE /api/vm/ssh/keys",
		"GET /api/vm/ssh/keys",
		"POST /api/vm/ssh/keys",
		"POST /api/vm/ssh/keys-only",
		"POST /api/vm/ssh/port",
	},
	// Not the wired address, whose trial only an administrator's session may
	// confirm, nor the allowlist and syslog, which guard against the accounts
	// themselves.
	authn.GrantNetwork: {
		"GET /api/network/dns",
		"POST /api/network/dns",
		"GET /api/network/ipv6",
		"POST /api/network/ipv6",
		"GET /api/network/webrtc",
		"POST /api/network/webrtc",
		"GET /api/network/webrtc/stun",
		"POST /api/network/webrtc/stun",
		"GET /api/network/wifi",
		"POST /api/network/wifi/connect",
		"POST /api/network/wifi/disconnect",
		"GET /api/vm/tls",
		"POST /api/vm/tls",
		"DELETE /api/vm/tls/cert",
		"GET /api/vm/tls/cert",
		"POST /api/vm/tls/cert",
		"POST /api/vm/tls/cert/check",
	},
	authn.GrantUpdate: {
		"GET /api/application/preview",
		"POST /api/application/preview",
		"POST /api/application/update",
		"GET /api/application/update-server",
		"POST /api/application/update-server",
		"POST /api/application/update/offline",
		"GET /api/application/version",
		"GET /api/slot",
		"POST /api/slot/confirm",
		"GET /api/slot/images",
		"GET /api/slot/install",
		"POST /api/slot/install",
		"POST /api/slot/revert",
		"POST /api/slot/try",
		"GET /api/ui",
		"GET /api/ui/latest",
		"POST /api/ui/rollback",
		"POST /api/ui/update",
		"POST /api/ui/upload",
	},
	// Not what an MCP client or the agent may do (POST /api/agent/tiers),
	// which an administrator decides.
	authn.GrantMCP: {
		"GET /api/mcp/config",
		"POST /api/mcp/config",
		"POST /api/mcp/key/regenerate",
		"GET /api/agent/tiers",
	},
	authn.GrantVPN: vpnRoutes,
	authn.GrantAI: {
		"GET /api/agent/chat/ws",
		"POST /api/agent/runtime/install",
		"DELETE /api/agent/runtime/session",
		"POST /api/agent/runtime/start",
		"GET /api/agent/runtime/status",
		"POST /api/agent/runtime/stop",
		"POST /api/agent/runtime/uninstall",
		"GET /api/agent/sessions",
		"DELETE /api/agent/sessions/:id",
		"GET /api/agent/sessions/:id",
		"GET /api/agent/tiers",
		"PUT /api/ai/control/mode",
		"GET /api/ai/control/status",
		"POST /api/picoclaw/agent/profile",
		"GET /api/picoclaw/gateway/ws",
		"POST /api/picoclaw/model/config",
		"POST /api/picoclaw/runtime/install",
		"DELETE /api/picoclaw/runtime/session",
		"POST /api/picoclaw/runtime/start",
		"GET /api/picoclaw/runtime/status",
		"POST /api/picoclaw/runtime/stop",
		"POST /api/picoclaw/runtime/uninstall",
		"GET /api/picoclaw/sessions",
		"DELETE /api/picoclaw/sessions/:id",
		"GET /api/picoclaw/sessions/:id",
	},
}

var vpnRoutes = []string{
	"POST /api/extensions/netbird/boot",
	"POST /api/extensions/netbird/connect",
	"POST /api/extensions/netbird/disconnect",
	"POST /api/extensions/netbird/down",
	"POST /api/extensions/netbird/install",
	"POST /api/extensions/netbird/login",
	"POST /api/extensions/netbird/logout",
	"POST /api/extensions/netbird/restart",
	"POST /api/extensions/netbird/start",
	"GET /api/extensions/netbird/status",
	"POST /api/extensions/netbird/stop",
	"POST /api/extensions/netbird/uninstall",
	"POST /api/extensions/netbird/up",
	"GET /api/extensions/netbird/update",
	"POST /api/extensions/netbird/update",
	"POST /api/extensions/tailscale/boot",
	"POST /api/extensions/tailscale/connect",
	"POST /api/extensions/tailscale/disconnect",
	"POST /api/extensions/tailscale/down",
	"POST /api/extensions/tailscale/install",
	"POST /api/extensions/tailscale/login",
	"POST /api/extensions/tailscale/login-server",
	"POST /api/extensions/tailscale/logout",
	"POST /api/extensions/tailscale/restart",
	"POST /api/extensions/tailscale/start",
	"GET /api/extensions/tailscale/status",
	"POST /api/extensions/tailscale/stop",
	"POST /api/extensions/tailscale/uninstall",
	"POST /api/extensions/tailscale/up",
	"GET /api/extensions/tailscale/update",
	"POST /api/extensions/tailscale/update",
	"DELETE /api/network/wireguard",
	"GET /api/network/wireguard",
	"POST /api/network/wireguard",
	"POST /api/network/wireguard/boot",
	"POST /api/network/wireguard/down",
	"POST /api/network/wireguard/import",
	"POST /api/network/wireguard/key",
	"POST /api/network/wireguard/up",
}

// routeGrants maps each route in grantRoutes to the grants that open it, and
// each route in userRoutes to the grant every account holds.
var routeGrants = buildRouteGrants()

func buildRouteGrants() map[string][]authn.Grant {
	routes := make(map[string][]authn.Grant)
	for _, route := range userRoutes {
		if _, viewer := viewerRoutes[route]; viewer || routes[route] != nil {
			panic(fmt.Sprintf("%s is listed twice", route))
		}
		routes[route] = []authn.Grant{authn.GrantConsoleView}
	}
	for grant, list := range grantRoutes {
		for _, route := range list {
			_, viewer := viewerRoutes[route]
			held := routes[route]
			if viewer || slices.Contains(held, grant) || slices.Contains(held, authn.GrantConsoleView) {
				panic(fmt.Sprintf("%s is listed twice", route))
			}
			routes[route] = append(held, grant)
		}
	}
	return routes
}

// GrantRoutes returns the routes of userRoutes and grantRoutes with the grants
// that open each, for the router test.
func GrantRoutes() map[string][]authn.Grant {
	routes := make(map[string][]authn.Grant, len(routeGrants))
	for route, grants := range routeGrants {
		routes[route] = slices.Clone(grants)
	}
	return routes
}

// grantsOf is the grants that open the route of a request, or none when no
// grant does.
func grantsOf(c *gin.Context) []authn.Grant {
	return routeGrants[c.Request.Method+" "+c.FullPath()]
}

// userMayReach reports whether a principal with the user role may call a
// route: one a viewer may call, or one a grant it holds opens.
func userMayReach(principal Principal, method, route string) bool {
	if ViewerMayReach(method, route) {
		return true
	}
	return slices.ContainsFunc(routeGrants[method+" "+route], principal.Can)
}
