package groundwire

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/1239t/vohive/internal/db"
	"gorm.io/gorm"
)

const deleteContentType = "application/x-acro-delete-message+json"
const dispositionContentType = "application/x-acro-disposition-notification"

type deletion struct {
	ID    string `json:"sms_id"`
	Scope string `json:"scope"`
	URL   string `json:"content_url,omitempty"`
}
type receiptStatus struct {
	Date   string `json:"datetime"`
	Status string `json:"status"`
}
type receipt struct {
	ID       string         `json:"message_id"`
	Delivery *receiptStatus `json:"delivery-notification,omitempty"`
	Display  *receiptStatus `json:"display-notification,omitempty"`
}

func (s *Service) control(w http.ResponseWriter, a Account, f url.Values, asJSON bool) {
	ids := []uint{}
	kind := "delete"
	if f.Get("content_type") == deleteContentType {
		var changes []deletion
		if json.Unmarshal([]byte(f.Get("sms_body")), &changes) != nil || len(changes) == 0 || len(changes) > 100 {
			failure(w, 400, "删除请求格式无效", asJSON)
			return
		}
		for _, c := range changes {
			id, err := cursor(c.ID)
			if err != nil || id == 0 || c.Scope != "here" || c.URL != "" {
				failure(w, 400, "仅支持删除本人短信记录，不支持撤回运营商短信", asJSON)
				return
			}
			ids = append(ids, uint(id))
		}
	} else {
		var changes []receipt
		body := []byte(f.Get("sms_body"))
		if strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
			if json.Unmarshal(body, &changes) != nil {
				failure(w, 400, "回执格式无效", asJSON)
				return
			}
		} else {
			var change receipt
			if json.Unmarshal(body, &change) != nil {
				failure(w, 400, "回执格式无效", asJSON)
				return
			}
			changes = []receipt{change}
		}
		if len(changes) == 0 || len(changes) > 100 {
			failure(w, 400, "回执数量无效", asJSON)
			return
		}
		// A batch is validated in full before applying either kind of receipt.
		readIDs := []uint{}
		for _, c := range changes {
			id, err := cursor(c.ID)
			if err != nil || id == 0 || (c.Display == nil && c.Delivery == nil) {
				failure(w, 400, "回执标识无效", asJSON)
				return
			}
			if c.Display != nil {
				if c.Display.Status != "displayed" {
					failure(w, 400, "已读状态无效", asJSON)
					return
				}
				readIDs = append(readIDs, uint(id))
			}
			if c.Delivery != nil {
				if c.Delivery.Status != "delivered" {
					failure(w, 400, "投递状态无效", asJSON)
					return
				}
			}
			ids = append(ids, uint(id))
		}
		// Authorize all IDs before updating; the mutation also rechecks scope.
		if err := db.ApplySMSRemoteChange(s.database, a.IMSI, "delivered", ids); err != nil {
			failure(w, 404, "短信记录不存在", asJSON)
			return
		}
		if len(readIDs) == 0 {
			respond(w, 200, reply{Description: "回执已接收"}, asJSON)
			return
		}
		ids = readIDs
		kind = "read"
	}
	if err := db.ApplySMSRemoteChange(s.database, a.IMSI, kind, ids); err != nil {
		if errors.Is(err, db.ErrSMSNotFound) {
			failure(w, 404, "短信记录不存在", asJSON)
		} else {
			failure(w, 503, "状态同步暂不可用", asJSON)
		}
		return
	}
	respond(w, 200, reply{Description: "状态已同步"}, asJSON)
}

func (s *Service) fetch(w http.ResponseWriter, a Account, f url.Values, asJSON bool) {
	rid, e1 := cursor(f.Get("last_id"))
	sid, e2 := cursor(f.Get("last_sent_id"))
	if e1 != nil || e2 != nil {
		failure(w, 400, "历史游标无效，请检查 SMS Fetcher 参数", asJSON)
		return
	}
	h := history{Date: time.Now().UTC().Format(time.RFC3339Nano), Received: []Message{}, Sent: []Message{}}
	err := s.database.Transaction(func(tx *gorm.DB) error {
		for _, direction := range []int{1, 2} {
			last := rid
			if direction == 2 {
				last = sid
			}
			var events []db.SMSSyncEvent
			if err := tx.Where("imsi = ? AND direction = ? AND id > ?", a.IMSI, direction, last).Order("id asc").Limit(200).Find(&events).Error; err != nil {
				return err
			}
			for _, event := range events {
				m := Message{ID: strconv.FormatUint(uint64(event.ID), 10), Date: event.CreatedAt.UTC().Format(time.RFC3339Nano), Sender: event.Peer, ContentType: "text/plain"}
				var row db.SMS
				err := tx.Where("id = ? AND imsi = ?", event.SMSID, a.IMSI).First(&row).Error
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				original, lookupErr := db.MessageSyncID(tx, event.SMSID)
				if lookupErr != nil {
					return lookupErr
				}
				originalID := strconv.FormatUint(uint64(original), 10)
				if event.Kind == "delete" || errors.Is(err, gorm.ErrRecordNotFound) {
					body, _ := json.Marshal([]deletion{{ID: originalID, Scope: "here"}})
					m.Text = string(body)
					m.ContentType = deleteContentType
				} else if event.Kind == "read" {
					body, _ := json.Marshal(receipt{ID: originalID, Display: &receiptStatus{Date: m.Date, Status: "displayed"}})
					m.Text = string(body)
					m.ContentType = dispositionContentType
				} else {
					m.Text = row.Content
					if direction == 1 {
						m.Sender = row.Sender
						m.Displayed = row.Status == 1
						m.Disposition = originalID + ":display"
					} else {
						m.Sender = ""
						m.Recipient = row.Recipient
					}
				}
				// Control messages for previously deleted outgoing records retain
				// their sent-stream position, so its cursor also advances safely.
				if direction == 2 {
					m.Sender = ""
					m.Recipient = event.Peer
					h.Sent = append(h.Sent, m)
				} else {
					h.Received = append(h.Received, m)
				}
			}
		}
		return nil
	})
	if err != nil {
		failure(w, 503, "无法读取短信历史", asJSON)
		return
	}
	if f.Get("format") == "legacy" {
		l := legacyHistory{Date: h.Date, Unread: []Message{}, Read: []Message{}, Sent: h.Sent}
		for _, m := range h.Received {
			if m.Displayed {
				l.Read = append(l.Read, m)
			} else {
				l.Unread = append(l.Unread, m)
			}
		}
		respond(w, 200, l, asJSON)
		return
	}
	respond(w, 200, h, asJSON)
}
