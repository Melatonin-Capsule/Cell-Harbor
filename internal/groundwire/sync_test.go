package groundwire

import (
	"encoding/json"
	"net/url"
	"strconv"
	"testing"

	"github.com/1239t/vohive/internal/db"
)

func fetchHistory(t *testing.T, s *Service, last string) history {
	t.Helper()
	w := call(s, "fetch", url.Values{"last_id": {last}})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var h history
	if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWebReadAndDeleteReachOfflineClientWithoutResurrection(t *testing.T) {
	s := fixture(t, func(string, string) error { t.Fatal("state sync reached modem"); return nil })
	id := seed(t, testAccount.IMSI, 1, 0)
	h := fetchHistory(t, s, "")
	if len(h.Received) != 1 {
		t.Fatal("missing SMS")
	}
	first := h.Received[0]
	if first.Disposition != first.ID+":display" {
		t.Fatal("missing display receipt request")
	}
	if err := db.MarkSMSRead([]uint{id}); err != nil {
		t.Fatal(err)
	}
	h = fetchHistory(t, s, first.ID)
	if len(h.Received) != 1 || h.Received[0].ContentType != dispositionContentType {
		t.Fatal("missing read event", h)
	}
	var read receipt
	json.Unmarshal([]byte(h.Received[0].Text), &read)
	if read.ID != first.ID || read.Display == nil || read.Delivery != nil {
		t.Fatal("incorrect read event")
	}
	readCursor := h.Received[0].ID
	if _, _, _, err := db.DeleteSMSByID(id); err != nil {
		t.Fatal(err)
	}
	h = fetchHistory(t, s, readCursor)
	if len(h.Received) != 1 || h.Received[0].ContentType != deleteContentType {
		t.Fatal("missing tombstone")
	}
	var deleted []deletion
	json.Unmarshal([]byte(h.Received[0].Text), &deleted)
	if len(deleted) != 1 || deleted[0].ID != first.ID || deleted[0].Scope != "here" {
		t.Fatal("incorrect delete event")
	}
	// A new/reinstalled client must not receive a deleted message's body.
	h = fetchHistory(t, s, "")
	for _, m := range h.Received {
		if m.ContentType != deleteContentType {
			t.Fatal("deleted SMS resurrected")
		}
	}
	last := h.Received[len(h.Received)-1].ID
	if next := fetchHistory(t, s, last); len(next.Received) != 0 {
		t.Fatal("tombstone cursor did not advance")
	}
}

func TestRemoteReadAndDeleteAuthorizeWholeBatchAndNeverSendSMS(t *testing.T) {
	s := fixture(t, func(string, string) error { t.Fatal("metadata sent as carrier SMS"); return nil })
	id := seed(t, testAccount.IMSI, 1, 0)
	other := seed(t, "001010000000002", 1, 0)
	wire, _ := db.MessageSyncID(db.DB, id)
	foreign, _ := db.MessageSyncID(db.DB, other)
	readJSON := `{"message_id":"` + strconv.Itoa(int(wire)) + `","display-notification":{"status":"displayed","datetime":"2026-09-11T10:00:00Z"}}`
	w := call(s, "send", url.Values{"content_type": {dispositionContentType}, "sms_body": {readJSON}})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var sms db.SMS
	db.DB.First(&sms, id)
	if sms.Status != 1 {
		t.Fatal("Groundwire read not reflected on web")
	}
	badJSON, _ := json.Marshal([]deletion{{ID: strconv.Itoa(int(wire)), Scope: "here"}, {ID: strconv.Itoa(int(foreign)), Scope: "here"}})
	w = call(s, "send", url.Values{"content_type": {deleteContentType}, "sms_body": {string(badJSON)}})
	if w.Code != 404 {
		t.Fatal("cross-account delete accepted")
	}
	var count int64
	db.DB.Model(&db.SMS{}).Count(&count)
	if count != 2 {
		t.Fatal("batch partially deleted")
	}
	goodJSON, _ := json.Marshal([]deletion{{ID: strconv.Itoa(int(wire)), Scope: "here"}})
	for i := 0; i < 2; i++ {
		w = call(s, "send", url.Values{"content_type": {deleteContentType}, "sms_body": {string(goodJSON)}})
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	db.DB.Model(&db.SMS{}).Count(&count)
	if count != 1 {
		t.Fatal("delete did not reach web")
	}
	db.DB.Model(&db.SMSSyncEvent{}).Where("sms_id = ? AND kind = 'delete'", id).Count(&count)
	if count != 1 {
		t.Fatal("delete retry duplicated change")
	}
	badJSON, _ = json.Marshal([]deletion{{ID: strconv.Itoa(int(wire)), Scope: "everywhere"}})
	if w = call(s, "send", url.Values{"content_type": {deleteContentType}, "sms_body": {string(badJSON)}}); w.Code != 400 {
		t.Fatal("carrier recall accepted")
	}
}

func TestBulkWebDeletionRecordsEveryTombstone(t *testing.T) {
	s := fixture(t, func(string, string) error { return nil })
	for i := 0; i < 4; i++ {
		seed(t, testAccount.IMSI, 1, 0)
	}
	h := fetchHistory(t, s, "")
	last := h.Received[3].ID
	n, err := db.DeleteSMSByIMSIAndPeer(testAccount.IMSI, "106900")
	if err != nil || n != 4 {
		t.Fatal(n, err)
	}
	h = fetchHistory(t, s, last)
	if len(h.Received) != 4 {
		t.Fatal("lost bulk deletion events")
	}
	for _, m := range h.Received {
		if m.ContentType != deleteContentType {
			t.Fatal("invalid bulk deletion event")
		}
	}
}
