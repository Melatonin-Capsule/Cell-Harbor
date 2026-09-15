// Package asterisk manages a dedicated PJSIP include, leaving hand-written accounts intact.
package asterisk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const banner = "; Managed by VoHive Asterisk user manager. Do not edit.\n"

var numberRE = regexp.MustCompile(`^[1-9][0-9]{2,9}$`)
var passwordRE = regexp.MustCompile(`^[A-Za-z0-9!@%_+=.-]{16,128}$`)
var ErrInvalid = errors.New("invalid user")
var ErrNotFound = errors.New("user not found")
var ErrConflict = errors.New("user already exists")

type User struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Password    string `json:"password,omitempty"`
	Enabled     bool   `json:"enabled"`
	MaxContacts int    `json:"max_contacts"`
	// WebRTC marks an account that may register from the built-in browser phone.
	// It deliberately remains opt-in: a normal UDP/TLS softphone must not be
	// forced into DTLS-SRTP just because a web client is enabled on the server.
	WebRTC bool `json:"webrtc"`
}
type Endpoint struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Registered bool   `json:"registered"`
}
type Snapshot struct {
	Users        []User                 `json:"users"`
	Endpoints    []Endpoint             `json:"endpoints"`
	Previews     []AccountPreview       `json:"previews"`
	DevicePorts  []DevicePortAssignment `json:"device_ports"`
	Running      bool                   `json:"running"`
	Error        string                 `json:"error,omitempty"`
	Pending      bool                   `json:"pending"`
	IncludeReady bool                   `json:"include_ready"`
	Preview      string                 `json:"preview"`
}
type DevicePortAssignment struct {
	EndpointID string `json:"endpoint_id"`
	DeviceID   string `json:"device_id"`
	ATPort     string `json:"at_port"`
}
type AccountPreview struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Builtin bool   `json:"builtin"`
	Config  string `json:"config"`
}
type Runner func(context.Context, string) (string, error)
type Manager struct {
	mu                   sync.Mutex
	statePath, configDir string
	run                  Runner
}

var atPortRE = regexp.MustCompile(`^/dev/[A-Za-z0-9._-]+$`)

func New(statePath, configDir string, run Runner) *Manager {
	if run == nil {
		run = func(ctx context.Context, command string) (string, error) {
			out, err := exec.CommandContext(ctx, "asterisk", "-rx", command).CombinedOutput()
			return string(out), err
		}
	}
	return &Manager{statePath: statePath, configDir: configDir, run: run}
}

func validate(u User) error {
	if !numberRE.MatchString(u.ID) {
		return fmt.Errorf("%w: 分机号应为 3–10 位数字且不能以 0 开头", ErrInvalid)
	}
	if len([]rune(u.Name)) > 60 || strings.ContainsAny(u.Name, "\r\n\x00") {
		return fmt.Errorf("%w: 名称过长或包含换行符", ErrInvalid)
	}
	if !passwordRE.MatchString(u.Password) {
		return fmt.Errorf("%w: 密码须为 16–128 位字母、数字或 !@%%_+=.-", ErrInvalid)
	}
	if u.MaxContacts < 1 || u.MaxContacts > 5 {
		return fmt.Errorf("%w: 注册数量须为 1–5", ErrInvalid)
	}
	return nil
}

func (m *Manager) load() ([]User, error) {
	b, err := os.ReadFile(m.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return []User{}, nil
	}
	if err != nil {
		return nil, err
	}
	var users []User
	if err = json.Unmarshal(b, &users); err != nil {
		return nil, errors.New("SIP 用户数据损坏")
	}
	seen := map[string]bool{}
	for _, u := range users {
		if validate(u) != nil || seen[u.ID] {
			return nil, errors.New("SIP 用户数据无效")
		}
		seen[u.ID] = true
	}
	if users == nil {
		users = []User{}
	}
	return users, nil
}

// atomicWrite preserves permissions and ownership of existing configuration files.
func atomicWrite(path string, b []byte, mode os.FileMode, owner os.FileInfo) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".vohive-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if owner != nil {
		if st, ok := owner.Sys().(*syscall.Stat_t); ok {
			if err = f.Chown(int(st.Uid), int(st.Gid)); err != nil {
				return err
			}
		}
	}
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (m *Manager) save(users []User) error {
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	b, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(m.statePath), 0700); err != nil {
		return err
	}
	return atomicWrite(m.statePath, b, 0600, nil)
}

func (m *Manager) devicePortsPath() string {
	return filepath.Join(filepath.Dir(m.statePath), "device_ports.json")
}

func (m *Manager) loadDevicePorts() ([]DevicePortAssignment, error) {
	b, err := os.ReadFile(m.devicePortsPath())
	if errors.Is(err, os.ErrNotExist) {
		return []DevicePortAssignment{}, nil
	}
	if err != nil {
		return nil, err
	}
	var assignments []DevicePortAssignment
	if err = json.Unmarshal(b, &assignments); err != nil {
		return nil, errors.New("Asterisk 设备端口关联数据损坏")
	}
	seen := map[string]bool{}
	for _, a := range assignments {
		if !numberRE.MatchString(a.EndpointID) || strings.TrimSpace(a.DeviceID) == "" || !atPortRE.MatchString(a.ATPort) || seen[a.EndpointID] {
			return nil, errors.New("Asterisk 设备端口关联数据无效")
		}
		seen[a.EndpointID] = true
	}
	return assignments, nil
}

func (m *Manager) saveDevicePorts(assignments []DevicePortAssignment) error {
	sort.Slice(assignments, func(i, j int) bool { return assignments[i].EndpointID < assignments[j].EndpointID })
	b, err := json.MarshalIndent(assignments, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(m.devicePortsPath()), 0700); err != nil {
		return err
	}
	return atomicWrite(m.devicePortsPath(), b, 0600, nil)
}

// SetDevicePort records an Asterisk-only serial-port reservation. The caller
// supplies the configured VoHive AT ports; reserving one of them is forbidden.
func (m *Manager) SetDevicePort(endpointID, deviceID, atPort string, configuredATPorts map[string]string) error {
	endpointID, deviceID, atPort = strings.TrimSpace(endpointID), strings.TrimSpace(deviceID), strings.TrimSpace(atPort)
	if !numberRE.MatchString(endpointID) || deviceID == "" || !atPortRE.MatchString(atPort) {
		return fmt.Errorf("%w: 设备或 AT 端口无效", ErrInvalid)
	}
	if owner, exists := configuredATPorts[atPort]; exists {
		return fmt.Errorf("%w: AT 端口 %s 已被设备管理中的设备 %s 占用", ErrConflict, atPort, owner)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	assignments, err := m.loadDevicePorts()
	if err != nil {
		return err
	}
	updated := false
	for i := range assignments {
		if assignments[i].EndpointID == endpointID {
			assignments[i] = DevicePortAssignment{EndpointID: endpointID, DeviceID: deviceID, ATPort: atPort}
			updated = true
			break
		}
	}
	if !updated {
		assignments = append(assignments, DevicePortAssignment{EndpointID: endpointID, DeviceID: deviceID, ATPort: atPort})
	}
	return m.saveDevicePorts(assignments)
}

// EnsureDefaultDevicePort gives a newly-created extension the same Asterisk
// modem reservation as the first existing extension.  The reservation is
// metadata for the dial plan; it must use the Asterisk voice port, not the AT
// port controlled by CellHarbor.  Existing explicit associations win.
func (m *Manager) EnsureDefaultDevicePort(endpointID string) error {
	if !numberRE.MatchString(strings.TrimSpace(endpointID)) {
		return fmt.Errorf("%w: 分机号无效", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	assignments, err := m.loadDevicePorts()
	if err != nil || len(assignments) == 0 {
		return err
	}
	for _, assignment := range assignments {
		if assignment.EndpointID == endpointID {
			return nil
		}
	}
	assignment := assignments[0]
	assignments = append(assignments, DevicePortAssignment{
		EndpointID: endpointID,
		DeviceID:   assignment.DeviceID,
		ATPort:     assignment.ATPort,
	})
	return m.saveDevicePorts(assignments)
}

// Put saves a draft. Passwords are write-only; an empty update preserves the old password.
func (m *Manager) Put(u User, create bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	users, err := m.load()
	if err != nil {
		return err
	}
	index := -1
	for i := range users {
		if users[i].ID == u.ID {
			index = i
			break
		}
	}
	if create && index >= 0 {
		return ErrConflict
	}
	if !create && index < 0 {
		return ErrNotFound
	}
	if index >= 0 && u.Password == "" {
		u.Password = users[index].Password
	}
	u.Name = strings.TrimSpace(u.Name)
	if err = validate(u); err != nil {
		return err
	}
	if index >= 0 {
		users[index] = u
	} else {
		users = append(users, u)
	}
	return m.save(users)
}

// WebRTCUsers returns only enabled browser-phone accounts. It is intentionally
// separate from Snapshot: the password is needed by the authenticated browser
// to complete SIP digest authentication, but must never appear in the general
// Asterisk user-status response.
func (m *Manager) WebRTCUsers() ([]User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	users, err := m.load()
	if err != nil {
		return nil, err
	}
	webUsers := make([]User, 0, len(users))
	for _, user := range users {
		if user.Enabled && user.WebRTC {
			webUsers = append(webUsers, user)
		}
	}
	return webUsers, nil
}
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	users, err := m.load()
	if err != nil {
		return err
	}
	for i, u := range users {
		if u.ID == id {
			return m.save(append(users[:i], users[i+1:]...))
		}
	}
	return ErrNotFound
}

// ResetBuiltinPassword changes only the authentication secret for the existing
// 1001 endpoint. Its endpoint, AOR, dialplan and other settings remain owned
// by the host configuration.
func (m *Manager) ResetBuiltinPassword(ctx context.Context, id, password string) error {
	if id != "1001" {
		return fmt.Errorf("%w: 仅允许重置内置分机 1001 的密码", ErrInvalid)
	}
	if !passwordRE.MatchString(password) {
		return fmt.Errorf("%w: 密码须为 16–128 位字母、数字或 !@%%_+=.-", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	path := filepath.Join(m.configDir, "pjsip_ec20.conf")
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated, err := replaceAuthPassword(old, id, password)
	if err != nil {
		return err
	}
	owner, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err = atomicWrite(path, updated, owner.Mode().Perm(), owner); err != nil {
		return err
	}
	if err = m.reload(ctx); err == nil {
		return nil
	}
	if rollback := atomicWrite(path, old, owner.Mode().Perm(), owner); rollback != nil {
		return errors.New("密码更新失败且配置回滚失败，请检查 Asterisk")
	}
	rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if m.reload(rctx) != nil {
		return errors.New("密码更新失败，已恢复原配置，但 Asterisk 重载失败，请检查服务")
	}
	return fmt.Errorf("密码更新失败，已恢复原配置: %w", err)
}

func replaceAuthPassword(config []byte, id, password string) ([]byte, error) {
	lines := strings.Split(string(config), "\n")
	inAuth := false
	passwordLine := -1
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inAuth = false
			continue
		}
		if trimmed == "type=auth" {
			// Find the enclosing section without accepting a similarly named auth.
			for j := i - 1; j >= 0; j-- {
				section := strings.TrimSpace(strings.TrimSuffix(lines[j], "\r"))
				if strings.HasPrefix(section, "[") && strings.HasSuffix(section, "]") {
					inAuth = strings.TrimSuffix(strings.TrimPrefix(section, "["), "]") == id
					break
				}
			}
			continue
		}
		if inAuth && strings.HasPrefix(trimmed, "password=") {
			if passwordLine >= 0 {
				return nil, errors.New("内置分机认证配置包含多个密码项")
			}
			passwordLine = i
		}
	}
	if passwordLine < 0 {
		return nil, errors.New("未找到内置分机 1001 的认证密码项")
	}
	ending := ""
	if strings.HasSuffix(lines[passwordLine], "\r") {
		ending = "\r"
	}
	lines[passwordLine] = "password=" + password + ending
	return []byte(strings.Join(lines, "\n")), nil
}

func render(users []User, redact bool) []byte {
	var b strings.Builder
	b.WriteString(banner)
	for _, u := range users {
		if !u.Enabled {
			continue
		}
		password := u.Password
		if redact {
			password = "<hidden>"
		}
		allow := "ulaw,alaw"
		webrtc := ""
		if u.WebRTC {
			// webrtc=yes enables AVPF, ICE, RTCP mux and received-transport;
			// DTLS-SRTP is required by browsers and never used for normal SIP users.
			allow = "opus,ulaw,alaw"
			webrtc = "webrtc=yes\nmedia_encryption=dtls\ndtls_auto_generate_cert=yes\ndtls_verify=fingerprint\n"
		}
		fmt.Fprintf(&b, "\n[%s]\ntype=endpoint\ncontext=ec20-remote\ndisallow=all\nallow=%s\nauth=vohive-auth-%s\naors=%s\ndirect_media=no\nforce_rport=yes\nrewrite_contact=yes\nrtp_symmetric=yes\nrtp_ipv6=yes\n%s\n[vohive-auth-%s]\ntype=auth\nauth_type=userpass\nusername=%s\npassword=%s\n\n[%s]\ntype=aor\nmax_contacts=%d\nremove_existing=yes\nqualify_frequency=60\n", u.ID, allow, u.ID, u.ID, webrtc, u.ID, u.ID, password, u.ID, u.MaxContacts)
	}
	return []byte(b.String())
}

func ParseEndpoints(out string) []Endpoint {
	result := []Endpoint{}
	byID := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[1], "<") {
			continue
		}
		if fields[0] == "Endpoint:" {
			id := strings.SplitN(fields[1], "/", 2)[0]
			state := "unknown"
			if len(fields) > 2 {
				state = strings.Join(fields[2:], " ")
			}
			result = append(result, Endpoint{ID: id, State: state})
			byID[id] = len(result) - 1
		} else if fields[0] == "Contact:" {
			// Asterisk normally nests Contact below its Endpoint, but different
			// CLI versions may print contacts in a separate section. Match the
			// AOR in the contact instead of assuming the previous output line.
			id := strings.SplitN(fields[1], "/", 2)[0]
			if index, found := byID[id]; found {
				result[index].Registered = true
			}
		}
	}
	return result
}
func (m *Manager) endpoints(ctx context.Context) ([]Endpoint, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := m.run(ctx, "pjsip show endpoints")
	if err != nil || !strings.Contains(out, "Objects found:") {
		return nil, errors.New("无法读取 Asterisk 分机状态，请检查服务和控制套接字权限")
	}
	return ParseEndpoints(out), nil
}
func (m *Manager) includeReady() bool {
	b, err := os.ReadFile(filepath.Join(m.configDir, "pjsip.conf"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.SplitN(line, ";", 2)[0])
		for _, prefix := range []string{"#include", "#tryinclude"} {
			if strings.HasPrefix(line, prefix+" ") || strings.HasPrefix(line, prefix+"\t") {
				if strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, prefix)), "\"") == "pjsip_vohive_users.conf" {
					return true
				}
			}
		}
	}
	return false
}
func (m *Manager) Snapshot(ctx context.Context) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	users, err := m.load()
	if err != nil {
		return Snapshot{}, err
	}
	devicePorts, err := m.loadDevicePorts()
	if err != nil {
		return Snapshot{}, err
	}
	want := render(users, false)
	current, _ := os.ReadFile(filepath.Join(m.configDir, "pjsip_vohive_users.conf"))
	previews := make([]AccountPreview, 0, len(users)+1)
	if builtin, err := m.builtinPreview(); err == nil {
		previews = append(previews, builtin)
	}
	for _, u := range users {
		previews = append(previews, AccountPreview{ID: u.ID, Name: u.Name, Config: string(render([]User{u}, true))})
	}
	s := Snapshot{Users: users, Endpoints: []Endpoint{}, Previews: previews, DevicePorts: devicePorts, Pending: !bytes.Equal(want, current), IncludeReady: m.includeReady(), Preview: string(render(users, true))}
	for i := range s.Users {
		s.Users[i].Password = ""
	}
	s.Endpoints, err = m.endpoints(ctx)
	if err != nil {
		s.Error = err.Error()
		s.Endpoints = []Endpoint{}
	} else {
		s.Running = true
	}
	return s, nil
}

func (m *Manager) builtinPreview() (AccountPreview, error) {
	b, err := os.ReadFile(filepath.Join(m.configDir, "pjsip_ec20.conf"))
	if err != nil {
		return AccountPreview{}, err
	}
	config := regexp.MustCompile(`(?m)^password=[^\r\n]*`).ReplaceAllString(string(b), "password=<hidden>")
	return AccountPreview{ID: "1001", Name: "内置 Groundwire 用户", Builtin: true, Config: config}, nil
}

func (m *Manager) reload(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := m.run(ctx, "pjsip reload")
	if err != nil || !strings.Contains(out, "reloaded successfully") {
		return errors.New("Asterisk 配置重载失败")
	}
	return nil
}

// Apply requires an explicit include installed by the operator. It never edits pjsip.conf.
func (m *Manager) Apply(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	users, err := m.load()
	if err != nil {
		return err
	}
	if !m.includeReady() {
		return errors.New("请先在 pjsip.conf 添加 #tryinclude \"pjsip_vohive_users.conf\"")
	}
	endpoints, err := m.endpoints(ctx)
	if err != nil {
		return err
	}
	path := filepath.Join(m.configDir, "pjsip_vohive_users.conf")
	old, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existed && !bytes.HasPrefix(old, []byte(banner)) {
		return errors.New("目标配置不是由 VoHive 生成，拒绝覆盖")
	}
	for _, u := range users {
		for _, e := range endpoints {
			if u.ID == e.ID && !bytes.Contains(old, []byte("\n["+u.ID+"]\ntype=endpoint\n")) {
				return fmt.Errorf("分机 %s 已由外部配置管理，请选择其他号码", u.ID)
			}
		}
	}
	owner, err := os.Stat(filepath.Join(m.configDir, "pjsip.conf"))
	if err != nil {
		return err
	}
	if err = atomicWrite(path, render(users, false), 0640, owner); err != nil {
		return err
	}
	if err = m.reload(ctx); err == nil {
		// Reload can acknowledge a command while rejecting an endpoint; check that all desired users exist.
		var actual []Endpoint
		actual, err = m.endpoints(ctx)
		if err == nil {
			expected := map[string]bool{}
			for _, match := range regexp.MustCompile(`(?m)^\[([1-9][0-9]{2,9})\]\ntype=endpoint$`).FindAllStringSubmatch(string(old), -1) {
				expected[match[1]] = false
			}
			for _, u := range users {
				expected[u.ID] = u.Enabled
			}
			for id, enabled := range expected {
				found := false
				for _, e := range actual {
					if e.ID == id {
						found = true
					}
				}
				if found != enabled {
					err = errors.New("重载后分机状态与配置不一致")
					break
				}
			}
		}
	}
	if err != nil {
		var rollback error
		if existed {
			rollback = atomicWrite(path, old, 0640, owner)
		} else {
			rollback = os.Remove(path)
		}
		if rollback != nil {
			return errors.New("应用失败且配置回滚失败，请检查服务器配置")
		}
		rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if m.reload(rctx) != nil {
			return errors.New("应用失败，文件已恢复，但旧配置重载失败，请检查 Asterisk")
		}
		return fmt.Errorf("%w；已恢复原配置", err)
	}
	return nil
}
