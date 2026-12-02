package auth

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/apikey"
)

type apiKeysEnvelope struct {
	Code int `json:"code"`
	Data struct {
		ID   string `json:"id"`
		Keys []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"keys"`
	} `json:"data"`
}

func apiKeyRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	restore := useTestStore(store)
	t.Cleanup(restore)
	if err := store.Create("alice", "alice-password", authn.RoleUser); err != nil {
		t.Fatal(err)
	}

	original := apikey.File
	apikey.File = filepath.Join(t.TempDir(), "api_keys.json")
	t.Cleanup(func() { apikey.File = original })

	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	keys := router.Group("/").Use(middleware.CheckSession())
	keys.GET("/api/auth/api-keys", service.GetAPIKeys)
	keys.POST("/api/auth/api-keys", service.CreateAPIKey)
	keys.DELETE("/api/auth/api-keys/:id", service.DeleteAPIKey)
	users := router.Group("/").Use(middleware.CheckSession(), middleware.RequireRole(authn.RoleAdmin))
	users.POST("/api/auth/users", service.CreateUser)
	users.DELETE("/api/auth/users/:username", service.DeleteUser)
	return router
}

func apiKeyCall(t *testing.T, router http.Handler, method, path string, body any, cookie *http.Cookie) apiKeysEnvelope {
	t.Helper()
	recorder := requestJSONRecorder(router, method, path, body, cookie)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s %s status = %d", method, path, recorder.Code)
	}
	var envelope apiKeysEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("%s %s: %s", method, path, err)
	}
	return envelope
}

func TestAUserSeesAndRevokesOnlyTheirOwnKeys(t *testing.T) {
	router := apiKeyRouter(t)
	adminCookie := loginCookie(t, router, "admin", "admin")
	aliceCookie := loginCookie(t, router, "alice", "alice-password")

	adminKey := apiKeyCall(t, router, http.MethodPost, "/api/auth/api-keys", map[string]string{"name": "prometheus"}, adminCookie).Data.ID
	apiKeyCall(t, router, http.MethodPost, "/api/auth/api-keys", map[string]string{"name": "script"}, aliceCookie)

	listed := apiKeyCall(t, router, http.MethodGet, "/api/auth/api-keys", nil, aliceCookie).Data.Keys
	if len(listed) != 1 || listed[0].Name != "script" {
		t.Fatalf("alice listed %+v, want only her own key", listed)
	}

	if rsp := apiKeyCall(t, router, http.MethodDelete, "/api/auth/api-keys/"+adminKey, nil, aliceCookie); rsp.Code == 0 {
		t.Fatal("alice revoked a key that belongs to admin")
	}

	listed = apiKeyCall(t, router, http.MethodGet, "/api/auth/api-keys", nil, adminCookie).Data.Keys
	if len(listed) != 2 {
		t.Fatalf("admin key must survive alice's revoke; admin listed %+v", listed)
	}
}

func TestAnAdministratorSeesEveryKeyWithItsOwnerAndCanRevokeIt(t *testing.T) {
	router := apiKeyRouter(t)
	adminCookie := loginCookie(t, router, "admin", "admin")
	aliceCookie := loginCookie(t, router, "alice", "alice-password")

	apiKeyCall(t, router, http.MethodPost, "/api/auth/api-keys", map[string]string{"name": "prometheus"}, adminCookie)
	aliceKey := apiKeyCall(t, router, http.MethodPost, "/api/auth/api-keys", map[string]string{"name": "script"}, aliceCookie).Data.ID

	listed := apiKeyCall(t, router, http.MethodGet, "/api/auth/api-keys", nil, adminCookie).Data.Keys
	owners := map[string]string{}
	for _, key := range listed {
		owners[key.Name] = key.Username
	}
	if len(listed) != 2 || owners["prometheus"] != "admin" || owners["script"] != "alice" {
		t.Fatalf("admin listed %+v, want every key with its owner", listed)
	}

	if rsp := apiKeyCall(t, router, http.MethodDelete, "/api/auth/api-keys/"+aliceKey, nil, adminCookie); rsp.Code != 0 {
		t.Fatalf("admin revoke of alice's key returned code %d", rsp.Code)
	}

	if listed := apiKeyCall(t, router, http.MethodGet, "/api/auth/api-keys", nil, aliceCookie).Data.Keys; len(listed) != 0 {
		t.Fatalf("alice still holds %+v after admin revoked her key", listed)
	}
}

// A key names its owner, so one that outlived its account would work for the
// next account of that name.
func TestDeletingAnAccountDeletesItsKeys(t *testing.T) {
	router := apiKeyRouter(t)
	adminCookie := loginCookie(t, router, "admin", "admin")
	if _, _, err := apikey.Create("hers", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := apikey.Create("other", "admin"); err != nil {
		t.Fatal(err)
	}

	if rsp := apiKeyCall(t, router, http.MethodDelete, "/api/auth/users/alice", nil, adminCookie); rsp.Code != 0 {
		t.Fatalf("delete returned code %d", rsp.Code)
	}
	keys, err := apikey.ListAll()
	if err != nil || len(keys) != 1 || keys[0].Name != "other" {
		t.Fatalf("keys after the delete %+v, %v", keys, err)
	}
}

func TestANewAccountDoesNotInheritKeys(t *testing.T) {
	router := apiKeyRouter(t)
	adminCookie := loginCookie(t, router, "admin", "admin")
	create := func(username string) int {
		return apiKeyCall(t, router, http.MethodPost, "/api/auth/users", map[string]any{
			"username": username, "password": encryptForRequest("valid-password"), "role": "user",
		}, adminCookie).Code
	}

	// Left by an account that an earlier server deleted.
	if _, _, err := apikey.Create("left", "bob"); err != nil {
		t.Fatal(err)
	}
	if code := create("bob"); code != 0 {
		t.Fatalf("create returned code %d", code)
	}
	if keys, err := apikey.List("bob"); err != nil || len(keys) != 0 {
		t.Fatalf("the new account has %+v, %v", keys, err)
	}

	// Creating a name that is taken takes nothing from its owner.
	if _, _, err := apikey.Create("hers", "alice"); err != nil {
		t.Fatal(err)
	}
	if code := create("alice"); code == 0 {
		t.Fatal("created an account that exists")
	}
	if keys, err := apikey.List("alice"); err != nil || len(keys) != 1 {
		t.Fatalf("alice has %+v, %v", keys, err)
	}
}
