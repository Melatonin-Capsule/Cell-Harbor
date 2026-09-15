package asterisk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testUser() User {
	return User{ID: "1002", Name: "手机", Password: "GoodPassword12345678", Enabled: true, MaxContacts: 1}
}
func fixture(t *testing.T, runner Runner) *Manager {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pjsip.conf"), []byte("#tryinclude \"pjsip_vohive_users.conf\"\n"), 0640); err != nil {
		t.Fatal(err)
	}
	return New(filepath.Join(dir, "data", "users.json"), dir, runner)
}

func TestPasswordWriteOnlyAndPreserved(t *testing.T) {
	m := fixture(t, func(context.Context, string) (string, error) { return "Objects found: 0", nil })
	u := testUser()
	if err := m.Put(u, true); err != nil {
		t.Fatal(err)
	}
	u.Password = ""
	u.Name = "改名"
	if err := m.Put(u, false); err != nil {
		t.Fatal(err)
	}
	state, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(state)
	if strings.Contains(string(b), testUser().Password) || strings.Contains(string(b), `"password"`) {
		t.Fatal("password leaked")
	}
	stored, err := m.load()
	if err != nil || stored[0].Password != testUser().Password {
		t.Fatal("password not preserved", err)
	}
	info, _ := os.Stat(m.statePath)
	if info.Mode().Perm() != 0600 {
		t.Fatal("unsafe credential permissions")
	}
	if !state.Pending || !state.IncludeReady {
		t.Fatal("missing draft state")
	}
}

func TestValidationRejectsConfigInjection(t *testing.T) {
	for _, field := range []string{"id", "password", "name", "contacts"} {
		t.Run(field, func(t *testing.T) {
			m := fixture(t, nil)
			u := testUser()
			switch field {
			case "id":
				u.ID = "1002]\n[evil"
			case "password":
				u.Password = "longpassword1234\nauth_type=none"
			case "name":
				u.Name = "foo\nbar"
			case "contacts":
				u.MaxContacts = 99
			}
			if !errors.Is(m.Put(u, true), ErrInvalid) {
				t.Fatal("accepted invalid input")
			}
		})
	}
}

func TestDuplicateMissingAndDelete(t *testing.T) {
	m := fixture(t, nil)
	u := testUser()
	if !errors.Is(m.Put(u, false), ErrNotFound) {
		t.Fatal("updated missing user")
	}
	if err := m.Put(u, true); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(m.Put(u, true), ErrConflict) {
		t.Fatal("duplicate accepted")
	}
	if err := m.Delete(u.ID); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(m.Delete(u.ID), ErrNotFound) {
		t.Fatal("missing delete accepted")
	}
}

func TestApplyConflictAndRollback(t *testing.T) {
	t.Run("external account", func(t *testing.T) {
		m := fixture(t, func(context.Context, string) (string, error) {
			return "Endpoint: 1002 Not in use\nObjects found: 1", nil
		})
		if err := m.Put(testUser(), true); err != nil {
			t.Fatal(err)
		}
		if err := m.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "外部配置") {
			t.Fatal("external account overwritten", err)
		}
		if _, err := os.Stat(filepath.Join(m.configDir, "pjsip_vohive_users.conf")); !os.IsNotExist(err) {
			t.Fatal("unexpected file write")
		}
	})
	t.Run("reload failure restores file", func(t *testing.T) {
		reloads := 0
		m := fixture(t, func(_ context.Context, cmd string) (string, error) {
			if cmd == "pjsip reload" {
				reloads++
				if reloads == 1 {
					return "", errors.New("failed")
				}
				return "reloaded successfully", nil
			}
			return "Objects found: 0", nil
		})
		path := filepath.Join(m.configDir, "pjsip_vohive_users.conf")
		if err := os.WriteFile(path, []byte(banner), 0640); err != nil {
			t.Fatal(err)
		}
		if err := m.Put(testUser(), true); err != nil {
			t.Fatal(err)
		}
		if err := m.Apply(context.Background()); err == nil {
			t.Fatal("reported success")
		}
		actual, _ := os.ReadFile(path)
		if string(actual) != banner || reloads != 2 {
			t.Fatal("rollback failed")
		}
	})
}

func TestApplyAndDisable(t *testing.T) {
	var m *Manager
	m = fixture(t, func(_ context.Context, cmd string) (string, error) {
		if cmd == "pjsip reload" {
			return "Module reloaded successfully.", nil
		}
		b, _ := os.ReadFile(filepath.Join(m.configDir, "pjsip_vohive_users.conf"))
		if strings.Contains(string(b), "[1002]\ntype=endpoint") {
			return "Endpoint: 1002 Not in use\nObjects found: 1", nil
		}
		return "Objects found: 0", nil
	})
	u := testUser()
	if err := m.Put(u, true); err != nil {
		t.Fatal(err)
	}
	if err := m.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, err := m.Snapshot(context.Background())
	if err != nil || s.Pending {
		t.Fatal("configuration not applied", err)
	}
	u.Enabled = false
	u.Password = ""
	if err := m.Put(u, false); err != nil {
		t.Fatal(err)
	}
	if err := m.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(m.configDir, "pjsip_vohive_users.conf"))
	if strings.Contains(string(b), "password=") {
		t.Fatal("disabled account still present")
	}
}

func TestParseEndpoints(t *testing.T) {
	out := "Endpoint: <Endpoint/CID....> <State>\nContact: <Aor/ContactUri> <Hash>\nEndpoint: 1001/Desk Not in use 0 of inf\nEndpoint: 1002 Unavailable 0 of inf\nContact: 1001/sip:1001@[::1]:1234 abc NonQual -nan\nObjects found: 2"
	got := ParseEndpoints(out)
	if len(got) != 2 || got[0].ID != "1001" || !got[0].Registered || got[1].Registered {
		t.Fatalf("bad parse: %+v", got)
	}
}

func TestEnsureDefaultDevicePort(t *testing.T) {
	m := fixture(t, nil)
	if err := m.SetDevicePort("1001", "modem-a", "/dev/ttyUSB2", nil); err != nil {
		t.Fatal(err)
	}
	if err := m.EnsureDefaultDevicePort("1002"); err != nil {
		t.Fatal(err)
	}
	assignments, err := m.loadDevicePorts()
	if err != nil || len(assignments) != 2 || assignments[1].EndpointID != "1002" || assignments[1].ATPort != "/dev/ttyUSB2" {
		t.Fatalf("bad default mapping: %+v, %v", assignments, err)
	}
}

func TestResetBuiltinPasswordOnlyUpdatesAuthSecret(t *testing.T) {
	var reloaded int
	m := fixture(t, func(_ context.Context, cmd string) (string, error) {
		if cmd == "pjsip reload" {
			reloaded++
			return "reloaded successfully", nil
		}
		return "Objects found: 0", nil
	})
	path := filepath.Join(m.configDir, "pjsip_ec20.conf")
	old := "[1001]\ntype=endpoint\nauth=1001\naors=1001\n\n[1001]\ntype=auth\nauth_type=userpass\nusername=1001\npassword=OldPassword12345678\n\n[1001]\ntype=aor\nmax_contacts=1\n"
	if err := os.WriteFile(path, []byte(old), 0640); err != nil {
		t.Fatal(err)
	}
	if err := m.ResetBuiltinPassword(context.Background(), "1001", "NewPassword12345678"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "OldPassword") || !strings.Contains(string(got), "password=NewPassword12345678") || !strings.Contains(string(got), "type=endpoint\nauth=1001") || reloaded != 1 {
		t.Fatalf("unexpected config: %q, reloads=%d", got, reloaded)
	}
	if err := m.ResetBuiltinPassword(context.Background(), "1002", "NewPassword12345678"); !errors.Is(err, ErrInvalid) {
		t.Fatal("allowed non-builtin account", err)
	}
}

func TestSnapshotPreviewsEachAccountAndRedactsBuiltinPassword(t *testing.T) {
	m := fixture(t, func(context.Context, string) (string, error) { return "Objects found: 0", nil })
	if err := m.Put(testUser(), true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.configDir, "pjsip_ec20.conf"), []byte("[1001]\ntype=auth\npassword=SecretBuiltinPassword123\n"), 0640); err != nil {
		t.Fatal(err)
	}
	s, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Previews) != 2 || s.Previews[0].ID != "1001" || !s.Previews[0].Builtin || strings.Contains(s.Previews[0].Config, "SecretBuiltinPassword") || !strings.Contains(s.Previews[1].Config, "[1002]") {
		t.Fatalf("bad previews: %+v", s.Previews)
	}
}

func TestSetDevicePortRejectsConfiguredATPort(t *testing.T) {
	m := fixture(t, nil)
	if err := m.SetDevicePort("1001", "device-a", "/dev/ttyUSB3", map[string]string{"/dev/ttyUSB2": "device-a"}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetDevicePort("1001", "device-a", "/dev/ttyUSB2", map[string]string{"/dev/ttyUSB2": "device-a"}); !errors.Is(err, ErrConflict) {
		t.Fatal("configured port accepted", err)
	}
	assignments, err := m.loadDevicePorts()
	if err != nil || len(assignments) != 1 || assignments[0].ATPort != "/dev/ttyUSB3" {
		t.Fatalf("unexpected assignments: %+v, %v", assignments, err)
	}
}

func TestMissingIncludeRefusesWrite(t *testing.T) {
	m := fixture(t, nil)
	if err := os.WriteFile(filepath.Join(m.configDir, "pjsip.conf"), []byte(";#tryinclude \"pjsip_vohive_users.conf\""), 0640); err != nil {
		t.Fatal(err)
	}
	if err := m.Apply(context.Background()); err == nil {
		t.Fatal("accepted inactive include")
	}
}

func TestDeletedEndpointMustDisappear(t *testing.T) {
	m := fixture(t, func(_ context.Context, cmd string) (string, error) {
		if cmd == "pjsip reload" {
			return "reloaded successfully", nil
		}
		return "Endpoint: 1002 Not in use\nObjects found: 1", nil
	})
	old := render([]User{testUser()}, false)
	path := filepath.Join(m.configDir, "pjsip_vohive_users.conf")
	if err := os.WriteFile(path, old, 0640); err != nil {
		t.Fatal(err)
	}
	// No saved users means the old user is scheduled for deletion.
	if err := m.Apply(context.Background()); err == nil {
		t.Fatal("reported success while deleted endpoint remains")
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(old) {
		t.Fatal("did not restore original configuration")
	}
}
