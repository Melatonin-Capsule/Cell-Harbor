package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAsteriskRoutesRequireLoginAndValidateUsers(t *testing.T) {
	t.Setenv("VOHIVE_ASTERISK_DATA_DIR", filepath.Join(t.TempDir(), "users"))
	t.Setenv("VOHIVE_ASTERISK_CONFIG_DIR", t.TempDir())
	s := &Server{}
	s.auth.Password = "test-admin-password"
	r := gin.New()
	g := r.Group("/api", s.authMiddleware())
	s.registerAsteriskRoutes(g)
	token, _, err := s.issueSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string, authorized bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authorized {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, route := range []struct{ method, path string }{{"GET", "/api/asterisk"}, {"POST", "/api/asterisk/users"}, {"PUT", "/api/asterisk/users/1002"}, {"DELETE", "/api/asterisk/users/1002"}, {"POST", "/api/asterisk/apply"}} {
		if w := request(route.method, route.path, `{}`, false); w.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s: %d", route.path, w.Code)
		}
	}
	body := `{"id":"1002","name":"Phone","password":"GoodPassword12345678","enabled":true,"max_contacts":1}`
	if w := request("POST", "/api/asterisk/users", body, true); w.Code != 200 || strings.Contains(w.Body.String(), "GoodPassword") {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w := request("POST", "/api/asterisk/users", body, true); w.Code != 409 {
		t.Fatal("duplicate status", w.Code)
	}
	if w := request("PUT", "/api/asterisk/users/1003", body, true); w.Code != 400 {
		t.Fatal("renamed user", w.Code)
	}
	if w := request("DELETE", "/api/asterisk/users/1002", "", true); w.Code != 200 {
		t.Fatal("delete failed", w.Code)
	}
}
