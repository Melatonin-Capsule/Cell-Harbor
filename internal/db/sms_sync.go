package db

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// SMSSyncEvent keeps ordering and deletion tombstones independently of SMS rows.
// It deliberately keeps no message body, so deleting an SMS removes its content.
type SMSSyncEvent struct {
	ID        uint   `gorm:"primaryKey"`
	SMSID     uint   `gorm:"index:idx_sms_sync_source,priority:1"`
	IMSI      string `gorm:"index:idx_sms_sync_fetch,priority:1"`
	Kind      string `gorm:"index:idx_sms_sync_source,priority:2"`
	Direction int    `gorm:"index:idx_sms_sync_fetch,priority:2"`
	Peer      string
	CreatedAt time.Time
}

// EnableSMSSync uses SQLite triggers so web deletes, bulk deletes, modem inserts
// and state changes are recorded in the same transaction as the actual change.
func EnableSMSSync(database *gorm.DB) error {
	if err := database.AutoMigrate(&SMSSyncEvent{}); err != nil {
		return err
	}
	return database.Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_sms_sync_original ON sms_sync_events(sms_id) WHERE kind='message'`,
			`CREATE TRIGGER IF NOT EXISTS sms_sync_insert AFTER INSERT ON sms
WHEN NEW.type=1 OR (NEW.type=2 AND NEW.status=2)
BEGIN INSERT INTO sms_sync_events(sms_id,imsi,kind,direction,peer,created_at)
VALUES(NEW.id,NEW.imsi,'message',NEW.type,NEW.peer,NEW.created_at); END`,
			`CREATE TRIGGER IF NOT EXISTS sms_sync_submitted AFTER UPDATE OF status ON sms
WHEN NEW.type=2 AND NEW.status=2 AND OLD.status!=2
BEGIN INSERT OR IGNORE INTO sms_sync_events(sms_id,imsi,kind,direction,peer,created_at)
VALUES(NEW.id,NEW.imsi,'message',2,NEW.peer,strftime('%Y-%m-%d %H:%M:%f+00:00','now')); END`,
			`CREATE TRIGGER IF NOT EXISTS sms_sync_read AFTER UPDATE OF status ON sms
WHEN NEW.type=1 AND NEW.status=1 AND OLD.status=0
BEGIN INSERT INTO sms_sync_events(sms_id,imsi,kind,direction,peer,created_at)
VALUES(NEW.id,NEW.imsi,'read',1,NEW.peer,strftime('%Y-%m-%d %H:%M:%f+00:00','now')); END`,
			`CREATE TRIGGER IF NOT EXISTS sms_sync_delete BEFORE DELETE ON sms
WHEN EXISTS(SELECT 1 FROM sms_sync_events WHERE sms_id=OLD.id AND kind='message')
BEGIN INSERT INTO sms_sync_events(sms_id,imsi,kind,direction,peer,created_at)
VALUES(OLD.id,OLD.imsi,'delete',1,OLD.peer,strftime('%Y-%m-%d %H:%M:%f+00:00','now')); END`,
			`INSERT INTO sms_sync_events(sms_id,imsi,kind,direction,peer,created_at)
SELECT id,imsi,'message',type,peer,created_at FROM sms
WHERE (type=1 OR (type=2 AND status=2)) AND NOT EXISTS
(SELECT 1 FROM sms_sync_events e WHERE e.sms_id=sms.id AND e.kind='message') ORDER BY id`,
		}
		for _, stmt := range statements {
			if err := tx.Exec(stmt).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func MessageSyncID(database *gorm.DB, smsID uint) (uint, error) {
	var e SMSSyncEvent
	err := database.Where("sms_id = ? AND kind = 'message'", smsID).First(&e).Error
	return e.ID, err
}

// MarkSMSRead marks only explicitly selected incoming messages as read.
func MarkSMSRead(ids []uint) error {
	if DB == nil {
		return errors.New("database unavailable")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var rows []SMS
		if err := tx.Where("id IN ? AND type = 1 AND status = 0", ids).Find(&rows).Error; err != nil {
			return err
		}
		if err := tx.Model(&SMS{}).Where("id IN ? AND type = 1 AND status = 0", ids).Update("status", 1).Error; err != nil {
			return err
		}
		return rebuildChangedContacts(tx, rows)
	})
}
func rebuildChangedContacts(tx *gorm.DB, rows []SMS) error {
	seen := map[[2]string]bool{}
	for _, r := range rows {
		key := [2]string{r.IMSI, r.Peer}
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := rebuildSMSContactTx(tx, r.IMSI, r.Peer); err != nil {
			return err
		}
	}
	return nil
}

// ApplySMSRemoteChange authorizes the entire batch before mutating anything.
// Sync IDs survive deletion, so retries are harmless and never resurrect rows.
func ApplySMSRemoteChange(database *gorm.DB, imsi, kind string, eventIDs []uint) error {
	if kind != "read" && kind != "delete" && kind != "delivered" {
		return errors.New("invalid change")
	}
	return database.Transaction(func(tx *gorm.DB) error {
		seen := map[uint]bool{}
		ids := []uint{}
		for _, id := range eventIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			var event SMSSyncEvent
			if err := tx.Where("id = ? AND imsi = ? AND kind = 'message'", id, imsi).First(&event).Error; err != nil {
				return ErrSMSNotFound
			}
			if kind != "delete" && event.Direction != 1 {
				return ErrSMSNotFound
			}
			ids = append(ids, event.SMSID)
		}
		if kind == "delivered" {
			return nil
		} // Delivery to our client is not a read receipt.
		var rows []SMS
		if err := tx.Where("id IN ? AND imsi = ?", ids, imsi).Find(&rows).Error; err != nil {
			return err
		}
		query := tx.Where("id IN ? AND imsi = ?", ids, imsi)
		if kind == "delete" {
			if err := query.Delete(&SMS{}).Error; err != nil {
				return err
			}
		} else {
			if err := query.Model(&SMS{}).Where("type = 1 AND status = 0").Update("status", 1).Error; err != nil {
				return err
			}
		}
		return rebuildChangedContacts(tx, rows)
	})
}
