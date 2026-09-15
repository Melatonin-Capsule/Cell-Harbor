package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/1239t/vohive/internal/asterisk"
	"github.com/1239t/vohive/pkg/logger"
	"github.com/gin-gonic/gin"
)

const ddnsConfigPath = "/opt/ddns-go/.ddns_go_config.yaml"

const (
	ddnsUpdateUnit = "ddns-go-update.service"
	ddnsUnit       = "docker.service"
	acmeBinary     = "/root/.acme.sh/acme.sh"
	acmeHome       = "/root/.acme.sh"
	acmeConfigPath = "/opt/cellharbor/infrastructure/acme.json"
	acmeTLSDir     = "/opt/cellharbor/tls"
	acmeLogPath    = "/opt/cellharbor/infrastructure/acme.log"
)

var acmeDomainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type acmeConfiguration struct {
	Domain string `json:"domain"`
	Email  string `json:"email,omitempty"`
}

// runInfrastructureCommand executes only fixed administrator commands.  None
// of the arguments originate from a request, so this endpoint cannot be used
// as a shell command runner.
func runInfrastructureCommand(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func infrastructureServiceState(unit string) string {
	out, err := runInfrastructureCommand(5*time.Second, "systemctl", "is-active", unit)
	if err != nil || out == "" {
		return "unknown"
	}
	return out
}

func normalizeACMEDomain(value string) (string, error) {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	if len(domain) == 0 || len(domain) > 253 || !strings.Contains(domain, ".") {
		return "", fmt.Errorf("请输入有效的域名")
	}
	for _, label := range strings.Split(domain, ".") {
		if !acmeDomainLabel.MatchString(label) {
			return "", fmt.Errorf("请输入有效的域名")
		}
	}
	return domain, nil
}

func readACMEConfiguration() (acmeConfiguration, error) {
	data, err := os.ReadFile(acmeConfigPath)
	if os.IsNotExist(err) {
		return acmeConfiguration{}, nil
	}
	if err != nil {
		return acmeConfiguration{}, err
	}
	var config acmeConfiguration
	if err := json.Unmarshal(data, &config); err != nil {
		return acmeConfiguration{}, err
	}
	return config, nil
}

func writeACMEConfiguration(config acmeConfiguration) error {
	if err := os.MkdirAll(filepath.Dir(acmeConfigPath), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	temp := acmeConfigPath + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(temp, acmeConfigPath)
}

func appendACMELog(action, output string) {
	if err := os.MkdirAll(filepath.Dir(acmeLogPath), 0700); err != nil {
		return
	}
	f, err := os.OpenFile(acmeLogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] %s\n%s\n", time.Now().Format(time.RFC3339), action, strings.TrimSpace(output))
}

func tailACMELog(lines int) []string {
	f, err := os.Open(acmeLogPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	entries := make([]string, 0, lines)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		entries = append(entries, scanner.Text())
	}
	if len(entries) > lines {
		return entries[len(entries)-lines:]
	}
	return entries
}

// ddnsDomain returns the first domain managed by ddns-go.  The configuration
// is administrator-owned YAML; only the domains list is needed for UI hints.
func ddnsDomain() string {
	data, err := os.ReadFile(ddnsConfigPath)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "domains:" {
			continue
		}
		for _, candidate := range lines[i+1:] {
			trimmed := strings.TrimSpace(candidate)
			if strings.HasPrefix(trimmed, "- ") {
				return strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			}
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(line, " ") {
				break
			}
		}
	}
	return ""
}

func (s *Server) handleInfrastructureStatus(c *gin.Context) {
	config, configErr := readACMEConfiguration()
	acmeOutput, acmeErr := runInfrastructureCommand(10*time.Second, acmeBinary, "--list")
	certLine := ""
	for _, line := range strings.Split(acmeOutput, "\n") {
		if strings.Contains(line, "LetsEncrypt") {
			certLine = strings.TrimSpace(line)
			break
		}
	}
	if certLine == "" && acmeErr != nil {
		certLine = "无法读取 ACME 证书状态"
	}

	ddnsURL := ""
	if host := strings.TrimSpace(c.Request.Host); host != "" {
		name := strings.Trim(host, "[]")
		if i := strings.LastIndex(name, ":"); i > 0 {
			name = name[:i]
		}
		ddnsURL = "http://" + name + ":9876"
	}
	c.JSON(http.StatusOK, gin.H{
		"ddns": gin.H{
			"container":   infrastructureServiceState(ddnsUnit),
			"update_unit": infrastructureServiceState(ddnsUpdateUnit),
			"url":         ddnsURL,
			"domain":      ddnsDomain(),
			"ipv6":        true,
		},
		"acme": gin.H{
			"certificate": certLine,
			"renewal":     "acme.sh cron",
			"configured":  configErr == nil && func() bool { _, err := os.Stat(acmeBinary); return err == nil }(),
			"domain":      config.Domain,
			"email":       config.Email,
		},
	})
}

func (s *Server) handleInfrastructureDDNSUpdate(c *gin.Context) {
	out, err := runInfrastructureCommand(2*time.Minute, "systemctl", "start", ddnsUpdateUnit)
	if err != nil {
		logger.Error("ddns-go 更新失败", "err", err, "output", out)
		c.JSON(http.StatusBadGateway, gin.H{"message": "ddns-go 更新失败", "detail": out})
		return
	}
	logger.Info("ddns-go 已通过管理页面触发更新")
	c.JSON(http.StatusOK, gin.H{"message": "ddns-go 更新完成", "output": out})
}

func (s *Server) handleInfrastructureACMEConfigure(c *gin.Context) {
	var config acmeConfiguration
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "配置格式无效"})
		return
	}
	domain, err := normalizeACMEDomain(config.Domain)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	config.Domain = domain
	config.Email = strings.TrimSpace(config.Email)
	if config.Email != "" {
		address, err := mail.ParseAddress(config.Email)
		if err != nil || address.Address != config.Email {
			c.JSON(http.StatusBadRequest, gin.H{"message": "请输入有效的联系邮箱"})
			return
		}
	}
	if err := writeACMEConfiguration(config); err != nil {
		logger.Error("保存 ACME 配置失败", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存 ACME 配置失败"})
		return
	}
	appendACMELog("已保存 ACME 配置，域名="+config.Domain, "")
	logger.Info("已通过管理页面保存 ACME 配置", "domain", config.Domain)
	c.JSON(http.StatusOK, gin.H{"message": "ACME 配置已保存"})
}

func (s *Server) handleInfrastructureACMEIssue(c *gin.Context) {
	config, err := readACMEConfiguration()
	if err != nil || config.Domain == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请先保存 ACME 域名配置"})
		return
	}
	if err := os.MkdirAll(acmeTLSDir, 0700); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "无法创建证书目录"})
		return
	}
	if config.Email != "" {
		output, updateErr := runInfrastructureCommand(1*time.Minute, acmeBinary, "--update-account", "-m", config.Email, "--home", acmeHome)
		appendACMELog("更新 ACME 联系邮箱", output)
		if updateErr != nil {
			c.JSON(http.StatusBadGateway, gin.H{"message": "更新 ACME 联系邮箱失败", "detail": output})
			return
		}
	}
	// --force also migrates an existing certificate that was issued with a
	// different validation method to the configured DNS provider.
	issueOutput, issueErr := runInfrastructureCommand(5*time.Minute, acmeBinary, "--issue", "--dns", "dns_ali", "-d", config.Domain, "--keylength", "ec-256", "--force", "--home", acmeHome)
	appendACMELog("申请或更新证书，域名="+config.Domain, issueOutput)
	if issueErr != nil {
		logger.Error("ACME 申请证书失败", "domain", config.Domain, "err", issueErr)
		c.JSON(http.StatusBadGateway, gin.H{"message": "申请证书失败", "detail": issueOutput})
		return
	}
	installOutput, installErr := runInfrastructureCommand(1*time.Minute, acmeBinary, "--install-cert", "-d", config.Domain, "--ecc", "--key-file", filepath.Join(acmeTLSDir, "key.pem"), "--fullchain-file", filepath.Join(acmeTLSDir, "fullchain.pem"), "--home", acmeHome)
	appendACMELog("安装证书，域名="+config.Domain, installOutput)
	if installErr != nil {
		logger.Error("ACME 安装证书失败", "domain", config.Domain, "err", installErr)
		c.JSON(http.StatusBadGateway, gin.H{"message": "安装证书失败", "detail": installOutput})
		return
	}
	if newAsteriskManager().WebRTCReady() {
		if err := asterisk.GrantCertificateReadAccess(filepath.Join(acmeTLSDir, "fullchain.pem"), filepath.Join(acmeTLSDir, "key.pem")); err != nil {
			logger.Warn("ACME 证书已安装，但无法恢复 Asterisk WebRTC 读取权限", "err", err)
		}
	}
	logger.Info("已通过管理页面申请并安装 ACME 证书", "domain", config.Domain)
	c.JSON(http.StatusOK, gin.H{"message": "证书已申请并安装；HTTPS 新连接会自动使用新证书", "output": installOutput})
}

func (s *Server) handleInfrastructureACMERenew(c *gin.Context) {
	out, err := runInfrastructureCommand(2*time.Minute, acmeBinary, "--cron", "--home", acmeHome)
	appendACMELog("执行 ACME 续期检查", out)
	if err != nil {
		logger.Error("ACME 续期检查失败", "err", err, "output", out)
		c.JSON(http.StatusBadGateway, gin.H{"message": "ACME 续期检查失败", "detail": out})
		return
	}
	if newAsteriskManager().WebRTCReady() {
		if accessErr := asterisk.GrantCertificateReadAccess(filepath.Join(acmeTLSDir, "fullchain.pem"), filepath.Join(acmeTLSDir, "key.pem")); accessErr != nil {
			logger.Warn("ACME 续期完成，但无法恢复 Asterisk WebRTC 读取权限", "err", accessErr)
		}
	}
	logger.Info("已通过管理页面完成 ACME 续期检查")
	c.JSON(http.StatusOK, gin.H{"message": "ACME 续期检查完成", "output": out})
}

func (s *Server) handleInfrastructureLogs(c *gin.Context) {
	lines := 120
	if n, err := strconv.Atoi(c.DefaultQuery("lines", "120")); err == nil && n > 0 && n <= 500 {
		lines = n
	}
	logs := make([]string, 0, lines*3)
	updateOutput, updateErr := runInfrastructureCommand(10*time.Second, "journalctl", "--no-pager", "-n", strconv.Itoa(lines), "-u", ddnsUpdateUnit)
	if updateErr == nil && strings.TrimSpace(updateOutput) != "" {
		logs = append(logs, "--- ddns-go 更新日志 ---")
		logs = append(logs, strings.Split(updateOutput, "\n")...)
	}
	containerOutput, containerErr := runInfrastructureCommand(10*time.Second, "docker", "logs", "--tail", strconv.Itoa(lines), "ddns-go")
	if containerErr == nil && strings.TrimSpace(containerOutput) != "" {
		logs = append(logs, "", "--- ddns-go 运行日志 ---")
		logs = append(logs, strings.Split(containerOutput, "\n")...)
	}
	if acmeLogs := tailACMELog(lines); len(acmeLogs) > 0 {
		logs = append(logs, "", "--- ACME 日志 ---")
		logs = append(logs, acmeLogs...)
	}
	if len(logs) == 0 {
		logs = append(logs, "暂无 ddns-go 或 ACME 日志")
	}
	c.JSON(http.StatusOK, gin.H{"logs": logs})
}
