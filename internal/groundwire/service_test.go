package groundwire

import (
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1239t/vohive/internal/db"
)

var testAccount = Account{Username: "1001", Token: strings.Repeat("a", 43), DeviceID: "modem1", IMSI: "001010000000001", Enabled: true}

func fixture(t *testing.T, send func(string, string) error) *Service {
	t.Helper()
	if err := db.Init(filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB.DB()
	t.Cleanup(func() { sqlDB.Close(); db.DB = nil })
	s, err := New(Config{PublicURL: "https://sms.example.test:7576", Accounts: []Account{testAccount}}, db.DB, func(a Account) (func(string, string) error, error) {
		if a.IMSI != testAccount.IMSI || a.DeviceID != testAccount.DeviceID {
			t.Fatal("account scope changed")
		}
		return send, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func call(s *Service, endpoint string, values url.Values) *httptest.ResponseRecorder {
	f := url.Values{"username": {testAccount.Username}, "password": {testAccount.Token}}
	for k, v := range values {
		f[k] = v
	}
	r := httptest.NewRequest("POST", "https://sms.example.test/api/groundwire/"+endpoint, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func outgoing(key string) url.Values {
	return url.Values{"sms_to": {"+8613800000000"}, "sms_body": {"中文短信 & <正文>\n第二行🙂"}, "request_id": {key}}
}
func seed(t *testing.T, imsi string, direction, status int) uint {
	t.Helper()
	id, err := db.SaveSMSWithLocalPhoneID(imsi, "", "106900", "+8613800000000", "历史 & 中文\n下一行", direction, status, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSendPersistsCanonicalIDAndRestartDeduplication(t *testing.T) {
	var sends atomic.Int32
	s := fixture(t, func(phone, body string) error {
		sends.Add(1)
		if !strings.Contains(body, "\n") || phone != "+8613800000000" {
			t.Fatal("message altered")
		}
		return nil
	})
	w := call(s, "send", outgoing("one"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result reply
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SMSID == "" {
		t.Fatal("missing canonical id")
	}
	s2, err := New(s.config, db.DB, s.prepare)
	if err != nil {
		t.Fatal(err)
	}
	w = call(s2, "send", outgoing("one"))
	if w.Code != 200 || sends.Load() != 1 {
		t.Fatal("duplicate submission", w.Code, sends.Load())
	}
	var row db.SMS
	if err := db.DB.First(&row, "id = ?", result.SMSID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Type != 2 || row.Status != 2 || row.IMSI != testAccount.IMSI {
		t.Fatal("incorrect history")
	}
	w = call(s, "fetch", nil)
	var h history
	json.Unmarshal(w.Body.Bytes(), &h)
	if len(h.Sent) != 1 || h.Sent[0].ID != result.SMSID {
		t.Fatal("send/fetch ID mismatch")
	}
	f := outgoing("one")
	f.Set("sms_body", "changed")
	if w = call(s, "send", f); w.Code != 409 || sends.Load() != 1 {
		t.Fatal("id reuse accepted")
	}
}

func TestAuthTLSInputAndAccountIsolation(t *testing.T) {
	var sends atomic.Int32
	s := fixture(t, func(string, string) error { sends.Add(1); return nil })
	seed(t, testAccount.IMSI, 1, 0)
	seed(t, "001010000000002", 1, 0)
	for _, bad := range []url.Values{{"password": {"wrong"}}, {"username": {"other"}}} {
		if w := call(s, "fetch", bad); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://sms.example.test/api/groundwire/fetch", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 426 {
		t.Fatal("HTTP accepted")
	}
	r = httptest.NewRequest("GET", "https://sms.example.test/api/groundwire/fetch", nil)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 405 {
		t.Fatal("GET accepted")
	}
	w = call(s, "fetch", url.Values{"imsi": {"001010000000002"}, "device_id": {"other"}})
	var h history
	json.Unmarshal(w.Body.Bytes(), &h)
	if w.Code != 200 || len(h.Received) != 1 {
		t.Fatal("SIM scope leakage", w.Body.String())
	}
	for _, bad := range []url.Values{{"sms_to": {"sip:1001@host"}, "sms_body": {"text"}}, {"sms_to": {"10086"}, "sms_body": {"text"}, "content_type": {"application/x-acro-delete-message+json"}}, {"sms_to": {"10086"}, "sms_body": {strings.Repeat("中", 1001)}}} {
		if w := call(s, "send", bad); w.Code < 400 {
			t.Fatal("invalid send accepted")
		}
	}
	if sends.Load() != 0 {
		t.Fatal("invalid requests reached modem")
	}
}

func TestConcurrentRetryAndUncertainSendNeverResubmits(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	var sends atomic.Int32
	s := fixture(t, func(string, string) error { sends.Add(1); close(started); <-finish; return errors.New("modem timeout") })
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(s, "send", outgoing("same")) }()
	<-started
	if w := call(s, "send", outgoing("same")); w.Code != 409 {
		t.Fatal("concurrent duplicate accepted")
	}
	close(finish)
	w := <-done
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	s2, err := New(s.config, db.DB, s.prepare)
	if err != nil {
		t.Fatal(err)
	}
	if w = call(s2, "send", outgoing("same")); w.Code != 409 || sends.Load() != 1 {
		t.Fatal("uncertain send retried")
	}
	var failed int64
	db.DB.Model(&db.SMS{}).Where("status = 3").Count(&failed)
	if failed != 1 {
		t.Fatal("failure history missing")
	}
	w = call(s, "fetch", nil)
	var h history
	json.Unmarshal(w.Body.Bytes(), &h)
	if len(h.Sent) != 0 {
		t.Fatal("uncertain result exported as sent")
	}
}

func TestHistoryPagingDoesNotReadOrCrossAccounts(t *testing.T) {
	s := fixture(t, func(string, string) error { t.Fatal("fetch sent an SMS"); return nil })
	for i := 0; i < 203; i++ {
		seed(t, testAccount.IMSI, 1, 0)
	}
	seed(t, testAccount.IMSI, 2, 2)
	seed(t, testAccount.IMSI, 2, 3)
	seed(t, "001010000000002", 1, 0)
	w := call(s, "fetch", nil)
	var h history
	if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Received) != 200 || len(h.Sent) != 1 {
		t.Fatal("incorrect page size")
	}
	last := h.Received[199].ID
	w = call(s, "fetch", url.Values{"last_id": {last}, "last_sent_id": {h.Sent[0].ID}})
	json.Unmarshal(w.Body.Bytes(), &h)
	if len(h.Received) != 3 || len(h.Sent) != 0 {
		t.Fatal("cursor lost or repeated rows")
	}
	var count int64
	db.DB.Model(&db.SMS{}).Where("imsi = ? AND type = 1 AND status = 0", testAccount.IMSI).Count(&count)
	if count != 203 {
		t.Fatal("fetch marked messages as read")
	}
	if w = call(s, "fetch", url.Values{"last_id": {"%last_known_sms_id%"}}); w.Code != 400 {
		t.Fatal("unexpanded cursor accepted")
	}
}

func TestXMLLegacyAndFallbackDeduplication(t *testing.T) {
	var sends atomic.Int32
	s := fixture(t, func(string, string) error { sends.Add(1); return nil })
	for i := 0; i < 2; i++ {
		if w := call(s, "send", outgoing("")); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	if sends.Load() != 1 {
		t.Fatal("fallback duplicate submitted")
	}
	seed(t, testAccount.IMSI, 1, 0)
	seed(t, testAccount.IMSI, 1, 1)
	f := url.Values{"username": {testAccount.Username}, "password": {testAccount.Token}, "format": {"legacy"}}
	r := httptest.NewRequest("POST", "https://sms.example.test/api/groundwire/fetch", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	var h legacyHistory
	if err := xml.Unmarshal(w.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Unread) != 1 || len(h.Read) != 1 || len(h.Sent) != 1 || !strings.Contains(h.Unread[0].Text, "& 中文\n") {
		t.Fatal(w.Body.String())
	}
}

func TestJSONAndDisabledAccountAndRateLimit(t *testing.T) {
	s := fixture(t, func(string, string) error { return nil })
	body, _ := json.Marshal(map[string]string{"username": testAccount.Username, "password": testAccount.Token})
	r := httptest.NewRequest(http.MethodPost, "https://sms.example.test/api/groundwire/fetch", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	s.config.Accounts[0].Enabled = false
	if w = call(s, "fetch", nil); w.Code != 401 {
		t.Fatal("disabled account accepted")
	}
	s.config.Accounts[0].Enabled = true
	for i := 0; i < 5; i++ {
		if w = call(s, "send", outgoing(strconv.Itoa(i))); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if w = call(s, "send", outgoing("rate")); w.Code != 429 {
		t.Fatal("rate limit missing")
	}
}
