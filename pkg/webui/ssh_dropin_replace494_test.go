package webui

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dropInDir lists what else lies beside a drop-in: a temporary copy left behind would show here.
func dropInDir(t *testing.T, p string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Review of #494: the SSH drop-ins were rewritten in place (os.WriteFile truncates the unit file systemd
// reads first), so a power cut or a crash part-way left half an ExecStart, and on a writable /etc that
// survives a reboot and can keep SSH from starting. A new drop-in now replaces the old one by a rename:
// a new file (not the old one rewritten), mode 0644, nothing left beside it. First generation with /etc
// read-only (/run) and writable (/etc), and the second generation's stock sshd drop-in.
func TestSSHDropInsAreReplacedNotRewritten494(t *testing.T) {
	check := func(t *testing.T, p, want string, before os.FileInfo) {
		t.Helper()
		after, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(before, after) {
			t.Fatalf("%s was rewritten in place, not replaced", p)
		}
		if after.Mode().Perm() != 0o644 {
			t.Fatalf("%s mode %v", p, after.Mode().Perm())
		}
		if b, _ := os.ReadFile(p); !strings.Contains(string(b), want) {
			t.Fatalf("%s: %q", p, b)
		}
		if names := dropInDir(t, p); len(names) != 1 {
			t.Fatalf("left beside the drop-in: %q", names)
		}
	}
	t.Run("first generation, read-only /etc", func(t *testing.T) {
		asDeck(t, "inmusic,jp07")
		u := &unitRunner{state: "active"}
		SetSystemRunner(u.run)
		defer SetSystemRunner(nil)
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "etc"), nil, 0o644) // a file: /etc cannot be written
		savedEtc, savedRun := gen1SSHDropInPath, gen1SSHRunDropInPath
		gen1SSHDropInPath = filepath.Join(dir, "etc", "enginex-sshd.service.d", "51-port.conf")
		gen1SSHRunDropInPath = filepath.Join(dir, "run", "enginex-sshd.service.d", "51-port.conf")
		defer func() { gen1SSHDropInPath, gen1SSHRunDropInPath = savedEtc, savedRun }()
		s := New(Config{StateDir: t.TempDir(), UIDir: t.TempDir()}, nil)
		defer s.Close()
		if w := sshCall(s, http.MethodPost, `{"enabled":true,"port":2222}`); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		before, err := os.Stat(gen1SSHRunDropInPath)
		if err != nil {
			t.Fatal(err)
		}
		if w := sshCall(s, http.MethodPost, `{"port":2223}`); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		check(t, gen1SSHRunDropInPath, "-p 2223\n", before)
	})
	t.Run("first generation, writable /etc", func(t *testing.T) {
		asDeck(t, "inmusic,jp07")
		u := &unitRunner{state: "active"}
		SetSystemRunner(u.run)
		defer SetSystemRunner(nil)
		dir := t.TempDir()
		savedEtc, savedRun := gen1SSHDropInPath, gen1SSHRunDropInPath
		gen1SSHDropInPath = filepath.Join(dir, "etc", "enginex-sshd.service.d", "51-port.conf")
		gen1SSHRunDropInPath = filepath.Join(dir, "run", "enginex-sshd.service.d", "51-port.conf")
		defer func() { gen1SSHDropInPath, gen1SSHRunDropInPath = savedEtc, savedRun }()
		state := t.TempDir()
		s := New(Config{StateDir: state, UIDir: t.TempDir()}, nil)
		defer s.Close()
		if w := sshCall(s, http.MethodPost, `{"enabled":true,"port":2222}`); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		before, err := os.Stat(gen1SSHDropInPath)
		if err != nil {
			t.Fatal(err)
		}
		// The boot path rewrites it too (RestoreSSH, after the settings changed).
		os.WriteFile(filepath.Join(state, "ssh-config.json"), []byte(`{"enabled":true,"port":2224}`), 0o600)
		New(Config{StateDir: state, UIDir: t.TempDir()}, nil).RestoreSSH(context.Background())
		check(t, gen1SSHDropInPath, "-p 2224\n", before)
	})
	t.Run("second generation", func(t *testing.T) {
		asDeck(t, "inmusic,jp21")
		u := &unitRunner{state: "active"}
		SetSystemRunner(u.run)
		defer SetSystemRunner(nil)
		dir := t.TempDir()
		savedEtc, savedRun := sshPortDropInPath, sshRunDropInPath
		sshPortDropInPath = filepath.Join(dir, "etc", "sshd.service.d", "51-port.conf")
		sshRunDropInPath = filepath.Join(dir, "run", "sshd.service.d", "51-port.conf")
		defer func() { sshPortDropInPath, sshRunDropInPath = savedEtc, savedRun }()
		s := New(Config{StateDir: t.TempDir(), UIDir: t.TempDir()}, nil)
		defer s.Close()
		if w := sshCall(s, http.MethodPost, `{"enabled":true,"port":2222}`); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		before, err := os.Stat(sshPortDropInPath)
		if err != nil {
			t.Fatal(err)
		}
		if w := sshCall(s, http.MethodPost, `{"port":2223}`); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		check(t, sshPortDropInPath, "-p 2223\n", before)
	})
}

// Review of #494: the password store replaces all of /etc/shadow, so a damaged one (cut off by a power
// cut: no final newline, no root line, a root line without a hash) must never be mounted, or root could
// lose its key logins too. Password login stays off and the keys keep working.
func TestSSHGen1DamagedStoreIsNeverMounted494(t *testing.T) {
	for name, store := range map[string]string{
		"cut off":      "root:$6$salt$hash:20000:0:99999:7:::\ndaemon:*:20000:0:9",
		"no root line": "daemon:*:20000:0:99999:7:::\n",
		"root no hash": "root::20000:0:99999:7:::\n",
		"root cut":     "root:$6$salt$hash:20000\n",
		"two roots":    "root:$6$a$b:20000:0:99999:7:::\nroot:$6$c$d:20000:0:99999:7:::\n",
	} {
		t.Run(name, func(t *testing.T) {
			asDeck(t, "inmusic,jp07")
			u := &unitRunner{state: "active"}
			SetSystemRunner(u.run)
			defer SetSystemRunner(nil)
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "etc"), nil, 0o644)
			savedEtc, savedRun := gen1SSHDropInPath, gen1SSHRunDropInPath
			gen1SSHDropInPath = filepath.Join(dir, "etc", "enginex-sshd.service.d", "51-port.conf")
			gen1SSHRunDropInPath = filepath.Join(dir, "run", "enginex-sshd.service.d", "51-port.conf")
			defer func() { gen1SSHDropInPath, gen1SSHRunDropInPath = savedEtc, savedRun }()
			state := t.TempDir()
			os.WriteFile(filepath.Join(state, "ssh-shadow"), []byte(store), 0o600)
			os.WriteFile(filepath.Join(state, "ssh-config.json"), []byte(`{"enabled":true,"port":2222,"hasPassword":true}`), 0o600)
			New(Config{StateDir: state, UIDir: t.TempDir()}, nil).RestoreSSH(context.Background())
			for _, c := range u.cmds {
				if strings.Contains(c, "mount --bind") {
					t.Fatalf("a damaged store was mounted: %q", u.cmds)
				}
			}
			if b, err := os.ReadFile(gen1SSHRunDropInPath); err != nil || strings.Contains(string(b), "Password") || !strings.Contains(string(b), "-p 2222\n") {
				t.Fatalf("drop-in with a damaged store: %v %q", err, b)
			}
		})
	}
}
