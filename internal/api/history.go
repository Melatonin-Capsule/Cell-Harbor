package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/1239t/vohive/internal/asterisk"
	"github.com/1239t/vohive/internal/db"
	"github.com/gin-gonic/gin"
)

const historyArchiveFormat = "cellharbor-history"
const historyArchiveVersion = 1

// historyArchive intentionally excludes configuration, credentials, TLS files
// and delivery metadata. It is portable historical data only.
type historyArchive struct {
	Format     string                `json:"format"`
	Version    int                   `json:"version"`
	ExportedAt time.Time             `json:"exported_at"`
	SMS        []historySMSRecord    `json:"sms"`
	Calls      []historyCallRecord   `json:"call_history"`
}

type historySMSRecord struct {
	IMSI       string    `json:"imsi"`
	ICCID      string    `json:"iccid"`
	LocalPhone string    `json:"local_phone"`
	Sender     string    `json:"sender"`
	Recipient  string    `json:"recipient"`
	Content    string    `json:"content"`
	Type       int       `json:"type"`
	Status     int       `json:"status"`
	Timestamp  time.Time `json:"timestamp"`
}

type historyCallRecord struct {
	DeviceID  string `json:"device_id"`
	Extension string `json:"extension"`
	Number    string `json:"number"`
	Direction string `json:"direction"`
	StartedAt string `json:"started_at"`
}

func historySMSFromDB(row db.SMS) historySMSRecord {
	return historySMSRecord{IMSI: row.IMSI, ICCID: row.ICCID, LocalPhone: row.LocalPhone, Sender: row.Sender, Recipient: row.Recipient, Content: row.Content, Type: row.Type, Status: row.Status, Timestamp: row.Timestamp}
}

func historyCallFromCDR(row asterisk.CallRecord) historyCallRecord {
	return historyCallRecord{DeviceID: row.DeviceID, Extension: row.Extension, Number: row.Number, Direction: row.Direction, StartedAt: row.StartedAt}
}

func historyCallFromDB(row db.CallHistory) historyCallRecord {
	return historyCallRecord{DeviceID: row.DeviceID, Extension: row.Extension, Number: row.Number, Direction: row.Direction, StartedAt: row.StartedAt}
}

func (s *Server) handleHistoryExport(c *gin.Context) {
	smsRows, err := db.ListAllSMS()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取短信历史失败"})
		return
	}
	archivedCalls, err := db.ListImportedCallHistory()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取归档通话记录失败"})
		return
	}
	liveCalls, err := newAsteriskManager().ListCallRecords(0)
	if err != nil {
		asteriskError(c, err)
		return
	}
	archive := historyArchive{Format: historyArchiveFormat, Version: historyArchiveVersion, ExportedAt: time.Now().UTC(), SMS: make([]historySMSRecord, 0, len(smsRows)), Calls: make([]historyCallRecord, 0, len(archivedCalls)+len(liveCalls))}
	for _, row := range smsRows {
		archive.SMS = append(archive.SMS, historySMSFromDB(row))
	}
	seenCalls := make(map[string]struct{})
	appendCall := func(row historyCallRecord) {
		key := strings.Join([]string{row.DeviceID, row.Extension, row.Number, row.Direction, row.StartedAt}, "\x00")
		if _, exists := seenCalls[key]; exists {
			return
		}
		seenCalls[key] = struct{}{}
		archive.Calls = append(archive.Calls, row)
	}
	for _, row := range liveCalls { appendCall(historyCallFromCDR(row)) }
	for _, row := range archivedCalls { appendCall(historyCallFromDB(row)) }
	sort.Slice(archive.Calls, func(i, j int) bool { return archive.Calls[i].StartedAt < archive.Calls[j].StartedAt })

	name := fmt.Sprintf("cellharbor-history-%s.json", time.Now().UTC().Format("2006-01-02"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.JSON(http.StatusOK, archive)
}

func (s *Server) handleHistoryImport(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 25<<20)
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择导出的 JSON 历史文件"})
		return
	}
	if ext := strings.ToLower(filepath.Ext(file.Filename)); ext != ".json" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 CellHarbor 导出的 JSON 文件"})
		return
	}
	f, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取导入文件"})
		return
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	var archive historyArchive
	if err := decoder.Decode(&archive); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "历史文件格式无效"})
		return
	}
	if archive.Format != historyArchiveFormat || archive.Version != historyArchiveVersion {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的历史文件版本"})
		return
	}
	if len(archive.SMS)+len(archive.Calls) > 100000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "历史记录数量超过上限"})
		return
	}
	smsRows := make([]db.SMS, 0, len(archive.SMS))
	for _, row := range archive.SMS {
		smsRows = append(smsRows, db.SMS{IMSI: row.IMSI, ICCID: row.ICCID, LocalPhone: row.LocalPhone, Sender: row.Sender, Recipient: row.Recipient, Content: row.Content, Type: row.Type, Status: row.Status, Timestamp: row.Timestamp})
	}
	callRows := make([]db.CallHistory, 0, len(archive.Calls))
	for _, row := range archive.Calls {
		callRows = append(callRows, db.CallHistory{DeviceID: row.DeviceID, Extension: row.Extension, Number: row.Number, Direction: row.Direction, StartedAt: row.StartedAt})
	}
	smsImported, smsSkipped, err := db.ImportSMS(smsRows)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "导入短信历史失败: " + err.Error()})
		return
	}
	callsImported, callsSkipped, err := db.ImportCallHistory(callRows)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "导入通话历史失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sms_imported": smsImported, "sms_skipped": smsSkipped, "calls_imported": callsImported, "calls_skipped": callsSkipped})
}
