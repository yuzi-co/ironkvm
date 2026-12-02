package router

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/apikey"

	"github.com/gin-gonic/gin"
)

// adminPaths are the paths only an administrator reaches, whatever grants an
// account holds. A route is here, or open to a viewer, or listed with its
// grant in middleware/grant_policy.go: a new route has to be put in one.
var adminPaths = []string{
	"/api/agent/tiers", // POST; reading them is a grant
	"/api/audit",
	"/api/auth/grants",
	"/api/auth/oidc/pending",
	"/api/auth/oidc/settings",
	"/api/auth/sessions/all",
	"/api/auth/share-links",
	"/api/auth/users",
	"/api/dashcam/clips/:name", // DELETE
	"/api/dashcam/settings",
	"/api/debug/pprof",
	"/api/diagnostics/bundle",
	"/api/hostlog",
	"/api/ipmi",
	"/api/netboot",
	"/api/network/allowlist",
	"/api/network/ethernet",
	"/api/network/syslog",
	"/api/notify",
	"/api/nut/settings",
	"/api/redfish",
	"/api/room-mic", // POST
	"/api/settings",
	"/api/stream/rtsp",
	"/api/stream/srt",
	"/api/stream/whep",
	"/api/vnc",
	"/api/watchdog",
}

func adminOnly(path string) bool {
	for _, prefix := range adminPaths {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// TestEveryRouteIsAdminOrHasAGrant walks every route the server registers. A
// user without a grant must get 403 from each one that is not open to every
// account, and a user with every grant must get 403 from the administrators'
// ones. The requests are made; only requests that must be refused are, so no
// handler runs.
func TestEveryRouteIsAdminOrHasAGrant(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	if _, _, err := store.Authenticate("admin", "admin"); err != nil {
		t.Fatal(err)
	}
	var all []authn.Grant
	for _, info := range authn.GrantCatalog() {
		all = append(all, info.ID)
	}
	if err := store.CreateWithGrants("none", "valid-password", authn.RoleUser, []authn.Grant{}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateWithGrants("all", "valid-password", authn.RoleUser, all); err != nil {
		t.Fatal(err)
	}
	originalStore, originalKeys := authn.DefaultStore, apikey.File
	authn.DefaultStore, apikey.File = store, filepath.Join(t.TempDir(), "api_keys.json")
	conf := config.GetInstance()
	originalAuthentication := conf.Authentication
	conf.Authentication = "enable"
	t.Cleanup(func() {
		authn.DefaultStore, apikey.File = originalStore, originalKeys
		conf.Authentication = originalAuthentication
	})
	noneKey, _, err := apikey.Create("none", "none")
	if err != nil {
		t.Fatal(err)
	}
	allKey, _, err := apikey.Create("all", "all")
	if err != nil {
		t.Fatal(err)
	}

	chains := make(map[string][]string)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if c.GetHeader(probeHeader) == "" {
			return
		}
		chains[c.Request.Method+" "+c.FullPath()] = c.HandlerNames()
		c.AbortWithStatus(http.StatusTeapot)
	})
	server(r)

	request := func(method, path, header, value string) int {
		req := httptest.NewRequest(method, concretePath(path), nil)
		req.Header.Set(header, value)
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, req)
		return recorder.Code
	}

	var problems []string
	grants := middleware.GrantRoutes()
	found := make(map[string]bool)
	refused := 0
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		request(route.Method, route.Path, probeHeader, "1")
		chain := chains[key]
		if isLoopbackRoute(chain) || !isGated(chain) {
			continue
		}
		opens, listed := grants[key]
		found[key] = true
		if middleware.ViewerMayReach(route.Method, route.Path) {
			continue
		}
		if !listed && !adminOnly(route.Path) {
			problems = append(problems, key+": neither for administrators nor listed with a grant")
		}

		// A route that takes a login session refuses an API key before it
		// looks at a grant, which is a refusal too.
		refusal := func(code int) bool {
			return code == http.StatusForbidden || (chainHas(chain, "CheckSession") && code == http.StatusUnauthorized)
		}
		everyone := listed && len(opens) == 1 && opens[0] == authn.GrantConsoleView
		if !everyone {
			refused++
			if code := request(route.Method, route.Path, "X-API-Key", noneKey); !refusal(code) {
				problems = append(problems, key+": a user without grants got "+http.StatusText(code))
			}
		}
		if !listed {
			if code := request(route.Method, route.Path, "X-API-Key", allKey); !refusal(code) {
				problems = append(problems, key+": a user with every grant got "+http.StatusText(code))
			}
		}
	}
	for route := range grants {
		// The UI packages' routes are there only once web() has made the store.
		if !found[route] && !(uiStore == nil && strings.Contains(route, " /api/ui")) {
			problems = append(problems, route+": listed with a grant but not a route")
		}
	}

	sort.Strings(problems)
	for _, problem := range problems {
		t.Error(problem)
	}
	if refused < 100 {
		t.Fatalf("only %d routes checked", refused)
	}
}
