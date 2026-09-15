package api

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/1239t/vohive/internal/config"
	"github.com/gin-gonic/gin"
)

type panelSettingsRequest struct {
	ListenPort    int  `json:"listen_port"`
	ServerUDPPort int  `json:"server_udp_port"`
	SSLEnabled    bool `json:"ssl_enabled"`
}

var asteriskUDP6Bind = regexp.MustCompile(`(?m)^bind=\[::\]:(\d+)\s*$`)

func asteriskUDPPort() int {
	data, err := os.ReadFile("/etc/asterisk/pjsip_ec20.conf")
	if err != nil {
		return 65170
	}
	m := asteriskUDP6Bind.FindStringSubmatch(string(data))
	if len(m) != 2 {
		return 65170
	}
	p, _ := strconv.Atoi(m[1])
	return p
}

func updateAsteriskUDPPort(port int) error {
	path := "/etc/asterisk/pjsip_ec20.conf"
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !asteriskUDP6Bind.Match(data) {
		return os.ErrNotExist
	}
	return os.WriteFile(path, []byte(asteriskUDP6Bind.ReplaceAllString(string(data), "bind=[::]:"+strconv.Itoa(port))), 0640)
}

func configuredTLSPath(envName, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value
	}
	return fallback
}

func (s *Server) handleGetPanelSettings(c *gin.Context) {
	port := strings.TrimPrefix(strings.TrimSpace(s.fullCfg.Server.Port), ":")
	certPath := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_CERT", acmeTLSDir+"/fullchain.pem")
	keyPath := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_KEY", acmeTLSDir+"/key.pem")
	acme, _ := readACMEConfiguration()
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	fromACME := acme.Domain != "" && certErr == nil && keyErr == nil &&
		certPath == acmeTLSDir+"/fullchain.pem" && keyPath == acmeTLSDir+"/key.pem"
	c.JSON(http.StatusOK, gin.H{
		"listen_port":      port,
		"server_udp_port":  asteriskUDPPort(),
		"ssl_enabled":      s.fullCfg.Server.SSLEnabled,
		"restart_required": true,
		"certificate": gin.H{
			"public_key_path":  certPath,
			"private_key_path": keyPath,
			"exists":           certErr == nil && keyErr == nil,
			"source": func() string {
				if fromACME {
					return "acme"
				}
				return "manual"
			}(),
			"domain": acme.Domain,
		},
	})
}

func (s *Server) handleUpdatePanelSettings(c *gin.Context) {
	var req panelSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ListenPort < 1 || req.ListenPort > 65535 || req.ServerUDPPort < 1 || req.ServerUDPPort > 65535 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "端口必须在 1 到 65535 之间"})
		return
	}
	certPath := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_CERT", acmeTLSDir+"/fullchain.pem")
	keyPath := configuredTLSPath("CELLHARBOR_GROUNDWIRE_TLS_KEY", acmeTLSDir+"/key.pem")
	if req.SSLEnabled {
		if _, err := os.Stat(certPath); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "未找到 SSL 证书，不能开启 HTTPS"})
			return
		}
		if _, err := os.Stat(keyPath); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "未找到 SSL 私钥，不能开启 HTTPS"})
			return
		}
	}
	if err := config.UpdateServerPortInFile(s.configPath, strconv.Itoa(req.ListenPort)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存监听端口失败"})
		return
	}
	if err := config.UpdateServerSSLEnabledInFile(s.configPath, req.SSLEnabled); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存 SSL 设置失败"})
		return
	}
	s.fullCfg.Server.SSLEnabled = req.SSLEnabled
	// Keep future in-process config reads consistent; the HTTP listener itself
	// intentionally changes only after the service restart.
	s.fullCfg.Server.Port = ":" + strconv.Itoa(req.ListenPort)
	if err := updateAsteriskUDPPort(req.ServerUDPPort); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存 Asterisk UDP 端口失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "端口已保存；重启 CellHarbor 与 Asterisk 服务后生效", "restart_required": true})
}
