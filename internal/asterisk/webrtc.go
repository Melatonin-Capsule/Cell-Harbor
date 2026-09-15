package asterisk

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

const webRTCHTTPInclude = "http_cellharbor.conf"

// EnableWebRTC installs a small, separately managed HTTP include for Asterisk's
// WSS listener.  Keeping it separate avoids taking ownership of an operator's
// existing http.conf settings.
func (m *Manager) EnableWebRTC(certPath, keyPath string, port int) error {
	if strings.TrimSpace(certPath) == "" || strings.TrimSpace(keyPath) == "" {
		return fmt.Errorf("%w: 未配置 TLS 证书", ErrInvalid)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("%w: WSS 端口无效", ErrInvalid)
	}
	if _, err := os.Stat(certPath); err != nil {
		return fmt.Errorf("TLS 证书不可读取: %w", err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		return fmt.Errorf("TLS 私钥不可读取: %w", err)
	}
	if err := GrantCertificateReadAccess(certPath, keyPath); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	httpPath := filepath.Join(m.configDir, "http.conf")
	httpConfig, err := os.ReadFile(httpPath)
	if err != nil {
		return err
	}
	include := "#include \"" + webRTCHTTPInclude + "\""
	if !bytes.Contains(httpConfig, []byte(include)) {
		owner, statErr := os.Stat(httpPath)
		if statErr != nil {
			return statErr
		}
		updated := append(append([]byte(nil), httpConfig...), []byte("\n; CellHarbor browser phone\n"+include+"\n")...)
		if err := atomicWrite(httpPath, updated, owner.Mode().Perm(), owner); err != nil {
			return err
		}
	}

	path := filepath.Join(m.configDir, webRTCHTTPInclude)
	owner, err := os.Stat(httpPath)
	if err != nil {
		return err
	}
	config := fmt.Sprintf("; Managed by CellHarbor. Do not edit.\n[general]\nenabled=yes\nbindaddr=0.0.0.0\ntlsenable=yes\ntlsbindaddr=[::]:%d\ntlscertfile=%s\ntlsprivatekey=%s\ntlsdisablev1=yes\ntlsdisablev11=yes\n", port, certPath, keyPath)
	if err := atomicWrite(path, []byte(config), 0640, owner); err != nil {
		return err
	}
	return nil
}

// GrantCertificateReadAccess permits only the Asterisk service group to read
// the certificate pair. Asterisk runs unprivileged, while CellHarbor's ACME
// client owns the files as root. This is intentionally not world-readable.
func GrantCertificateReadAccess(certPath, keyPath string) error {
	group, err := user.LookupGroup("asterisk")
	if err != nil {
		return fmt.Errorf("未找到 Asterisk 服务组: %w", err)
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return err
	}
	for _, path := range []struct {
		name string
		mode os.FileMode
	}{{certPath, 0644}, {keyPath, 0640}} {
		if err := os.Chown(path.name, -1, gid); err != nil {
			return fmt.Errorf("无法授权 Asterisk 读取 TLS 文件: %w", err)
		}
		if err := os.Chmod(path.name, path.mode); err != nil {
			return fmt.Errorf("无法设置 TLS 文件权限: %w", err)
		}
	}
	return nil
}

// WebRTCReady reports whether the managed WSS include exists. Asterisk must be
// restarted once after enabling it because HTTP listener addresses are opened at
// module start and cannot be safely rebound by a pjsip reload.
func (m *Manager) WebRTCReady() bool {
	b, err := os.ReadFile(filepath.Join(m.configDir, webRTCHTTPInclude))
	return err == nil && bytes.Contains(b, []byte("tlsenable=yes"))
}

func IsPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission)
}
