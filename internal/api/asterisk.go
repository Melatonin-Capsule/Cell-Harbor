package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/1239t/vohive/internal/asterisk"
	"github.com/1239t/vohive/internal/config"
	"github.com/1239t/vohive/internal/db"
	"github.com/gin-gonic/gin"
)

var webDialNumber = regexp.MustCompile(`^\+?[0-9*#]{1,32}$`)

func newAsteriskManager() *asterisk.Manager {
	dataDir := os.Getenv("CELLHARBOR_ASTERISK_DATA_DIR")
	if dataDir == "" {
		dataDir = os.Getenv("VOHIVE_ASTERISK_DATA_DIR")
	}
	if dataDir == "" {
		dataDir = "data/asterisk"
	}
	configDir := os.Getenv("CELLHARBOR_ASTERISK_CONFIG_DIR")
	if configDir == "" {
		configDir = os.Getenv("VOHIVE_ASTERISK_CONFIG_DIR")
	}
	if configDir == "" {
		configDir = "/etc/asterisk"
	}
	return asterisk.New(filepath.Join(dataDir, "users.json"), configDir, nil)
}

// These routes must only be registered after the administrator authentication middleware.
func (s *Server) registerAsteriskRoutes(group *gin.RouterGroup) {
	m := newAsteriskManager()
	routes := group.Group("/asterisk")
	routes.GET("/webrtc", func(c *gin.Context) {
		users, err := m.WebRTCUsers()
		if err != nil {
			asteriskError(c, err)
			return
		}
		webUsers := make([]gin.H, 0, len(users))
		for _, user := range users {
			webUsers = append(webUsers, gin.H{"id": user.ID, "name": user.Name, "password": user.Password})
		}
		c.JSON(http.StatusOK, gin.H{"ready": m.WebRTCReady(), "port": 8089, "users": webUsers})
	})
	routes.POST("/webrtc/enable", func(c *gin.Context) {
		cert := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_CERT", acmeTLSDir+"/fullchain.pem")
		key := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_KEY", acmeTLSDir+"/key.pem")
		if err := m.EnableWebRTC(cert, key, 8089); err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "浏览器 WebRTC 的 WSS 配置已写入；请在无通话时重启 Asterisk 后使用。"})
	})
	routes.GET("", func(c *gin.Context) {
		state, err := m.Snapshot(c.Request.Context())
		if err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, state)
	})
	routes.GET("/call-records", func(c *gin.Context) {
		live, err := m.ListCallRecords(0)
		if err != nil {
			asteriskError(c, err)
			return
		}
		archived, err := db.ListImportedCallHistory()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取归档通话记录失败"})
			return
		}
		records := make([]asterisk.CallRecord, 0, len(live)+len(archived))
		seen := make(map[string]struct{})
		appendRecord := func(row asterisk.CallRecord) {
			key := strings.Join([]string{row.DeviceID, row.Extension, row.Number, row.Direction, row.StartedAt}, "\x00")
			if _, ok := seen[key]; ok {
				return
			}
			seen[key] = struct{}{}
			records = append(records, row)
		}
		for _, row := range live {
			appendRecord(row)
		}
		for _, row := range archived {
			appendRecord(asterisk.CallRecord{DeviceID: row.DeviceID, Extension: row.Extension, Number: row.Number, Direction: row.Direction, StartedAt: row.StartedAt})
		}
		sort.Slice(records, func(i, j int) bool { return records[i].StartedAt > records[j].StartedAt })
		if len(records) > 100 {
			records = records[:100]
		}
		c.JSON(http.StatusOK, gin.H{"records": records})
	})
	routes.DELETE("/call-records", func(c *gin.Context) {
		if err := m.ClearCallRecords(); err != nil {
			asteriskError(c, err)
			return
		}
		if err := db.ClearImportedCallHistory(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "清除归档通话记录失败"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "通话记录已清除"})
	})
	routes.POST("/dial", func(c *gin.Context) {
		var payload struct {
			DeviceID string `json:"device_id"`
			Number   string `json:"number"`
		}
		if c.ShouldBindJSON(&payload) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "拨号参数格式无效"})
			return
		}
		deviceID := strings.TrimSpace(payload.DeviceID)
		number := strings.TrimSpace(payload.Number)
		if deviceID == "" || !webDialNumber.MatchString(number) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择设备，并输入 1–32 位有效号码"})
			return
		}
		if s.pool == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "设备服务未就绪"})
			return
		}
		worker := s.pool.GetWorker(deviceID)
		if worker == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "所选 modem 设备不存在"})
			return
		}
		if worker.Modem == nil || !worker.Modem.CanExecuteAT() {
			c.JSON(http.StatusConflict, gin.H{"error": "所选设备没有可用的 AT 语音端口"})
			return
		}
		if err := worker.Modem.DialCall(number); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("设备拨号失败: %v", err)})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "拨号指令已发送", "device_id": deviceID, "number": number})
	})
	routes.POST("/hangup", func(c *gin.Context) {
		var payload struct {
			DeviceID string `json:"device_id"`
		}
		if c.ShouldBindJSON(&payload) != nil || strings.TrimSpace(payload.DeviceID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要挂断的设备"})
			return
		}
		if s.pool == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "设备服务未就绪"})
			return
		}
		worker := s.pool.GetWorker(strings.TrimSpace(payload.DeviceID))
		if worker == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "所选 modem 设备不存在"})
			return
		}
		if worker.Modem == nil || !worker.Modem.CanExecuteAT() {
			c.JSON(http.StatusConflict, gin.H{"error": "所选设备没有可用的 AT 语音端口"})
			return
		}
		if err := worker.Modem.HangupCall(); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("设备挂断失败: %v", err)})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "挂断指令已发送"})
	})
	write := func(create bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			var user asterisk.User
			if c.ShouldBindJSON(&user) != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "用户数据格式无效"})
				return
			}
			if !create && c.Param("id") != user.ID {
				c.JSON(http.StatusBadRequest, gin.H{"error": "不能修改分机号"})
				return
			}
			if err := m.Put(user, create); err != nil {
				asteriskError(c, err)
				return
			}
			if create {
				if err := m.EnsureDefaultDevicePort(user.ID); err != nil {
					asteriskError(c, err)
					return
				}
			}
			c.JSON(http.StatusOK, gin.H{"message": "已保存，请应用配置使修改生效"})
		}
	}
	routes.POST("/users", write(true))
	routes.PUT("/users/:id", write(false))
	routes.DELETE("/users/:id", func(c *gin.Context) {
		if err := m.Delete(c.Param("id")); err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "已删除，请应用配置使修改生效"})
	})
	routes.PUT("/builtin-users/:id/password", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		var payload struct {
			Password string `json:"password"`
		}
		if c.ShouldBindJSON(&payload) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "密码数据格式无效"})
			return
		}
		if err := m.ResetBuiltinPassword(c.Request.Context(), c.Param("id"), payload.Password); err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "1001 密码已更新并应用"})
	})
	routes.PUT("/users/:id/device-port", func(c *gin.Context) {
		var payload struct {
			DeviceID string `json:"device_id"`
			ATPort   string `json:"at_port"`
		}
		if c.ShouldBindJSON(&payload) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "设备端口数据格式无效"})
			return
		}
		configured := map[string]string{}
		knownDevice := false
		for _, d := range config.ListDevices() {
			if d.ID == strings.TrimSpace(payload.DeviceID) {
				knownDevice = true
			}
			if port := strings.TrimSpace(d.ATPort); port != "" {
				configured[port] = d.ID
			}
		}
		if !knownDevice {
			c.JSON(http.StatusNotFound, gin.H{"error": "设备不存在"})
			return
		}
		if err := m.SetDevicePort(c.Param("id"), payload.DeviceID, payload.ATPort, configured); err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Asterisk 专用 AT 端口已保存"})
	})
	routes.POST("/apply", func(c *gin.Context) {
		if err := m.Apply(c.Request.Context()); err != nil {
			asteriskError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "配置已应用；已有通话不会被主动挂断"})
	})
}

func asteriskError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, asterisk.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, asterisk.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, asterisk.ErrConflict):
		status = http.StatusConflict
	}
	c.JSON(status, gin.H{"error": err.Error()})
}
