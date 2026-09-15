package api

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1239t/vohive/internal/config"
	"github.com/1239t/vohive/internal/db"
	"github.com/1239t/vohive/internal/groundwire"
)

func TestGroundwireSetupRequiresAdministratorAndHTTPS(t *testing.T) {
	if err := db.Init(filepath.Join(t.TempDir(), "groundwire.db")); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB.DB()
	t.Cleanup(func() { sqlDB.Close(); db.DB = nil })
	s := New(&config.Config{Web: config.WebConfig{Username: "admin", Password: "admin-test-password"}}, nil, nil, nil, nil, nil, "")
	secret := strings.Repeat("x", 43)
	var err error
	s.groundwire, err = groundwire.New(groundwire.Config{PublicURL: "https://sms.example.test", Accounts: []groundwire.Account{{Username: "1001", Token: secret, DeviceID: "dev", IMSI: "001010000000001", Enabled: true}}}, db.DB, func(groundwire.Account) (func(string, string) error, error) {
		t.Fatal("setup must not send")
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	router := s.newRouter()
	token, _, err := s.issueSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		scheme, token string
		code          int
	}{{"https", "", 401}, {"http", token, 426}, {"https", token, 200}} {
		r := httptest.NewRequest("GET", test.scheme+"://sms.example.test/api/groundwire/setup", nil)
		if test.token != "" {
			r.Header.Set("Authorization", "Bearer "+test.token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != test.code {
			t.Fatal(w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), secret) != (test.code == 200) {
			t.Fatal("secret disclosure")
		}
	}
}
