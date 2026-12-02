package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
)

func grantEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	api := router.Group("/api").Use(CheckToken())
	api.GET("/stream/h264", handler)
	api.GET("/ws", handler)
	api.POST("/vm/gpio", handler)
	api.POST("/made/up", handler)
	admin := router.Group("/api").Use(CheckToken(), RequireRole(authn.RoleAdmin))
	admin.GET("/vm/terminal", handler)
	admin.POST("/vm/system/reboot", handler)
	admin.GET("/storage/image", handler)
	admin.GET("/agent/tiers", handler)
	admin.POST("/agent/tiers", handler)
	admin.GET("/auth/users", handler)
	return router
}

func TestAUserReachesWhatItsGrantsOpen(t *testing.T) {
	store := withAccounts(t)
	router := grantEngine()
	secret := issueKey(t, "alice")

	reach := func(grants []authn.Grant) map[string]bool {
		t.Helper()
		if _, err := store.Update("admin", "alice", authn.UserPatch{Grants: &grants}); err != nil {
			t.Fatal(err)
		}
		reached := map[string]bool{}
		for _, route := range router.Routes() {
			request := httptest.NewRequest(route.Method, route.Path, nil)
			request.Header.Set("X-API-Key", secret)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			switch recorder.Code {
			case http.StatusNoContent:
				reached[route.Method+" "+route.Path] = true
			case http.StatusForbidden:
			default:
				t.Errorf("%v: %s %s: status %d", grants, route.Method, route.Path, recorder.Code)
			}
		}
		return reached
	}

	cases := []struct {
		grants []authn.Grant
		want   []string
	}{
		{[]authn.Grant{}, nil},
		{[]authn.Grant{authn.GrantConsoleControl}, []string{"GET /api/ws"}},
		{[]authn.Grant{authn.GrantPower}, []string{"POST /api/vm/gpio"}},
		{[]authn.Grant{authn.GrantTerminal}, []string{"GET /api/vm/terminal"}},
		{[]authn.Grant{authn.GrantReboot}, []string{"POST /api/vm/system/reboot"}},
		// Reading the library comes with writing it.
		{[]authn.Grant{authn.GrantLibraryWrite}, []string{"GET /api/storage/image"}},
		// Either grant opens the tiers, and neither sets them.
		{[]authn.Grant{authn.GrantMCP}, []string{"GET /api/agent/tiers"}},
		{[]authn.Grant{authn.GrantAI}, []string{"GET /api/agent/tiers"}},
	}
	for _, tc := range cases {
		reached := reach(tc.grants)
		want := append([]string{"GET /api/stream/h264"}, tc.want...)
		for _, route := range want {
			if !reached[route] {
				t.Errorf("%v does not reach %s", tc.grants, route)
			}
		}
		if len(reached) != len(want) {
			t.Errorf("%v reaches %v, want %v", tc.grants, reached, want)
		}
	}

	// Every grant there is still reaches no route that is not listed.
	var all []authn.Grant
	for _, info := range authn.GrantCatalog() {
		all = append(all, info.ID)
	}
	reached := reach(all)
	for _, route := range []string{"POST /api/made/up", "GET /api/auth/users", "POST /api/agent/tiers"} {
		if reached[route] {
			t.Errorf("a user with every grant reaches %s", route)
		}
	}
}

// RequireRole lets a user in only where a grant is listed for the route.
func TestRequireRoleDoesNotOpenAnUnlistedRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var all []authn.Grant
	for _, info := range authn.GrantCatalog() {
		all = append(all, info.ID)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(principalContextKey, Principal{Username: "alice", Role: authn.RoleUser, Grants: all})
	}, RequireRole(authn.RoleAdmin))
	router.GET("/api/audit", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/audit", nil))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status %d", recorder.Code)
	}
}

func TestAViewerHoldsOnlyTheView(t *testing.T) {
	for _, info := range authn.GrantCatalog() {
		viewer := Principal{Role: authn.RoleViewer, Grants: []authn.Grant{info.ID}}
		if got := viewer.Can(info.ID); got != (info.ID == authn.GrantConsoleView) {
			t.Errorf("%s: %v", info.ID, got)
		}
	}
}
