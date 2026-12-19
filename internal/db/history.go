package db

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ListAllSMS is used only for a user-requested history export.
func ListAllSMS() ([]SMS, error) {
	if DB == nil {
		return nil, errors.New("database unavailable")
	}
	var rows []SMS
	err := DB.Order("timestamp asc, id asc").Find(&rows).Error
	return rows, err
}

// ImportSMS inserts historical messages without calling modem, notification or
// Groundwire code. Existing messages are identified by their stable content
// fields and are skipped, making retrying an import safe.
func ImportSMS(rows []SMS) (imported, skipped int, err error) {
	if DB == nil {
		return 0, 0, errors.New("database unavailable")
	}
	if len(rows) > 100000 {
		return 0, 0, errors.New("too many SMS records")
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		contacts := make(map[[2]string]struct{})
		hasSyncEvents := tx.Migrator().HasTable(&SMSSyncEvent{})
		for _, row := range rows {
			row.ID = 0 // archive IDs belong to the source database.
			row.IMSI = strings.TrimSpace(row.IMSI)
			row.ICCID = strings.TrimSpace(row.ICCID)
			row.Sender = strings.TrimSpace(row.Sender)
			row.Recipient = strings.TrimSpace(row.Recipient)
			// SMS body is intentionally not normalized: leading/trailing whitespace
			// is part of the original message and must survive a backup restore.
			if row.IMSI == "" || row.Timestamp.IsZero() || (row.Type != 1 && row.Type != 2) || (row.Type == 1 && row.Sender == "") || (row.Type == 2 && row.Recipient == "") {
				return fmt.Errorf("invalid SMS archive record")
			}
			if row.Status < 0 || row.Status > 3 {
				return fmt.Errorf("invalid SMS status")
			}
			row.Timestamp = row.Timestamp.Truncate(time.Second)
			row.Peer = normalizeSMSPeer(row.Type, row.Sender, row.Recipient)
			row.LocalPhone = normalizeSMSLocalPhone(row.IMSI, row.Type, row.LocalPhone, row.Sender, row.Recipient)
			if row.ICCID == "" {
				row.ICCID = GetICCIDForIMSI(row.IMSI)
			}
			var exists int64
			if err := tx.Model(&SMS{}).Where("imsi = ? AND type = ? AND sender = ? AND recipient = ? AND content = ? AND timestamp = ?", row.IMSI, row.Type, row.Sender, row.Recipient, row.Content, row.Timestamp).Count(&exists).Error; err != nil {
				return err
			}
			if exists != 0 {
				skipped++
				continue
			}
			row.CreatedAt = time.Now().UTC()
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			// SQLite sync triggers may be enabled for Groundwire. Imported history
			// must remain local and must never appear as newly received SMS.
			if hasSyncEvents {
				if err := tx.Where("sms_id = ?", row.ID).Delete(&SMSSyncEvent{}).Error; err != nil {
					return err
				}
			}
			contacts[[2]string{row.IMSI, row.Peer}] = struct{}{}
			imported++
		}
		for key := range contacts {
			if _, err := rebuildSMSContactTx(tx, key[0], key[1]); err != nil {
				return err
			}
		}
		return nil
	})
	return imported, skipped, err
}

func ListImportedCallHistory() ([]CallHistory, error) {
	if DB == nil {
		return nil, errors.New("database unavailable")
	}
	var rows []CallHistory
	err := DB.Order("started_at desc").Find(&rows).Error
	return rows, err
}

func ClearImportedCallHistory() error {
	if DB == nil {
		return errors.New("database unavailable")
	}
	return DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&CallHistory{}).Error
}

func callFingerprint(row CallHistory) string {
	value := strings.Join([]string{strings.TrimSpace(row.DeviceID), strings.TrimSpace(row.Extension), strings.TrimSpace(row.Number), strings.TrimSpace(row.Direction), strings.TrimSpace(row.StartedAt)}, "\x00")
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// ImportCallHistory archives call records without editing Asterisk Master.csv.
func ImportCallHistory(rows []CallHistory) (imported, skipped int, err error) {
	if DB == nil {
		return 0, 0, errors.New("database unavailable")
	}
	if len(rows) > 100000 {
		return 0, 0, errors.New("too many call records")
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			row.DeviceID = strings.TrimSpace(row.DeviceID)
			row.Extension = strings.TrimSpace(row.Extension)
			row.Number = strings.TrimSpace(row.Number)
			row.Direction = strings.TrimSpace(row.Direction)
			row.StartedAt = strings.TrimSpace(row.StartedAt)
			if row.Number == "" || row.StartedAt == "" || (row.Direction != "inbound" && row.Direction != "outbound") {
				return errors.New("invalid call history record")
			}
			row.Fingerprint = callFingerprint(row)
			row.ImportedAt = time.Now().UTC()
			result := tx.Create(&row)
			if result.Error == nil {
				imported++
				continue
			}
			if errors.Is(result.Error, gorm.ErrDuplicatedKey) || strings.Contains(strings.ToLower(result.Error.Error()), "unique") {
				skipped++
				continue
			}
			return result.Error
		}
		return nil
	})
	return imported, skipped, err
}
