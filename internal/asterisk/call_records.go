package asterisk

import (
	"encoding/csv"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

const defaultCDRPath = "/var/log/asterisk/cdr-csv/Master.csv"

var pjsipExtensionRE = regexp.MustCompile(`(?i)PJSIP/([1-9][0-9]{2,9})-`)

// CallRecord is a completed cellular call reported by Asterisk's CDR CSV backend.
type CallRecord struct {
	DeviceID  string `json:"device_id"`
	Extension string `json:"extension"`
	Number    string `json:"number"`
	Direction string `json:"direction"`
	StartedAt string `json:"started_at"`
}

func (m *Manager) cdrPath() string {
	if path := strings.TrimSpace(os.Getenv("CELLHARBOR_ASTERISK_CDR_PATH")); path != "" {
		return path
	}
	if path := strings.TrimSpace(os.Getenv("VOHIVE_ASTERISK_CDR_PATH")); path != "" {
		return path
	}
	return defaultCDRPath
}

// ListCallRecords reads recent cellular calls from the CSV CDR backend.
func (m *Manager) ListCallRecords(limit int) ([]CallRecord, error) {
	// A zero limit is used by a history export and means all CDR rows.
	if limit < 0 || limit > 500 {
		limit = 100
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	f, err := os.Open(m.cdrPath())
	if errors.Is(err, os.ErrNotExist) {
		return []CallRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	assignments, err := m.loadDevicePorts()
	if err != nil {
		return nil, err
	}
	deviceByExtension := make(map[string]string, len(assignments))
	for _, assignment := range assignments {
		deviceByExtension[assignment.EndpointID] = assignment.DeviceID
	}

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	records := make([]CallRecord, 0)
	for {
		row, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
		if record, ok := cdrRowToCallRecord(row, deviceByExtension); ok {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].StartedAt > records[j].StartedAt })
	if limit > 0 && len(records) > limit {
		records = records[:limit]
	}
	return records, nil
}

func cdrRowToCallRecord(row []string, deviceByExtension map[string]string) (CallRecord, bool) {
	// Asterisk Master.csv columns: accountcode, src, dst, dcontext, clid,
	// channel, dstchannel, lastapp, lastdata, start, answer, end, ...
	if len(row) < 10 {
		return CallRecord{}, false
	}
	src, dst, contextName := strings.TrimSpace(row[1]), strings.TrimSpace(row[2]), strings.TrimSpace(row[3])
	channel, dstChannel := strings.TrimSpace(row[5]), strings.TrimSpace(row[6])
	cellular := strings.Contains(strings.ToLower(channel), "quectel/") || strings.Contains(strings.ToLower(dstChannel), "quectel/")
	if !cellular && contextName != "ec20-remote" && contextName != "ec20-inbound" {
		return CallRecord{}, false
	}

	record := CallRecord{StartedAt: strings.TrimSpace(row[9])}
	if contextName == "ec20-inbound" {
		record.Direction, record.Number = "inbound", src
		record.Extension = pjsipExtension(dstChannel)
		if record.Extension == "" && numberRE.MatchString(dst) {
			record.Extension = dst
		}
	} else {
		record.Direction, record.Number = "outbound", dst
		record.Extension = pjsipExtension(channel)
		if record.Extension == "" && numberRE.MatchString(src) {
			record.Extension = src
		}
	}
	if record.Number == "" || record.Extension == "" {
		return CallRecord{}, false
	}
	record.DeviceID = deviceByExtension[record.Extension]
	return record, true
}

func pjsipExtension(channel string) string {
	match := pjsipExtensionRE.FindStringSubmatch(channel)
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

// ClearCallRecords removes all entries in Asterisk's CSV CDR file.
func (m *Manager) ClearCallRecords() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	file, err := os.OpenFile(m.cdrPath(), os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0640)
	if err != nil {
		return err
	}
	return file.Close()
}
