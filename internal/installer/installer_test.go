package installer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tempDir points os.TempDir() at the test's private dir so downloads never
// touch the real /tmp. Returns the dir.
func tempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	return dir
}

func TestDownloadExecutable(t *testing.T) {
	t.Run("rejects 404 without writing anything", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("Not found\n"))
		}))
		defer srv.Close()

		dir := tempDir(t)
		dest := filepath.Join(t.TempDir(), "gt")

		err := downloadExecutable(context.Background(), srv.URL, dest)
		if err == nil {
			t.Fatal("expected error for 404 response, got nil")
		}
		if !strings.Contains(err.Error(), "unexpected http status: 404") {
			t.Errorf("error = %q, want it to mention the http status", err)
		}
		// Neither the temp file nor the destination may exist afterwards:
		// the bug in #294 wrote the 404 body to disk as a 0755 binary.
		if _, err := os.Stat(filepath.Join(dir, "gt")); !os.IsNotExist(err) {
			t.Errorf("tmp file was created for a 404 response: %v", err)
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("destination was created for a 404 response: %v", err)
		}
	})

	t.Run("aborts on canceled context", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("payload"))
		}))
		defer srv.Close()

		tempDir(t)
		dest := filepath.Join(t.TempDir(), "changelog")

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := downloadExecutable(ctx, srv.URL, dest)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("destination was created for a canceled request: %v", err)
		}
	})

	t.Run("installs 200 payload as 0755 binary", func(t *testing.T) {
		if _, err := exec.LookPath("sudo"); err != nil {
			t.Skip("sudo not available")
		}
		if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
			t.Skip("sudo needs a password")
		}

		const payload = "#!/bin/sh\necho hi\n"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(payload))
		}))
		defer srv.Close()

		dir := tempDir(t)
		dest := filepath.Join(t.TempDir(), "gt")

		if err := downloadExecutable(context.Background(), srv.URL, dest); err != nil {
			t.Fatalf("downloadExecutable: %v", err)
		}

		got, err := os.ReadFile(dest)
		if err != nil {
			t.Fatalf("read installed binary: %v", err)
		}
		if string(got) != payload {
			t.Errorf("installed content = %q, want %q", got, payload)
		}
		fi, err := os.Stat(dest)
		if err != nil {
			t.Fatalf("stat installed binary: %v", err)
		}
		if fi.Mode().Perm() != 0o755 {
			t.Errorf("installed mode = %o, want 755", fi.Mode().Perm())
		}
		if _, err := os.Stat(filepath.Join(dir, "gt")); !os.IsNotExist(err) {
			t.Errorf("temp file not cleaned up: %v", err)
		}
	})
}

func TestNewestEvenMinor(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"picks highest even minor", "7.4.5\n7.5.2\n7.6.10\n7.7.0\n", "7.6.10"},
		{"last patch of best minor wins", "7.6.3\n7.6.10\n", "7.6.10"},
		{"no even minor", "7.3.1\n7.5.0\n", ""},
		{"empty", "", ""},
		{"garbage lines ignored", "v9\n10.x\n10.2.1\n", "10.2.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := newestEvenMinor([]byte(tc.input)); got != tc.want {
				t.Errorf("newestEvenMinor(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestEnsureOpenCodeConfig(t *testing.T) {
	configPath := func(home string) string {
		return filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	}

	t.Run("writes update policy when missing", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", "")

		if err := ensureOpenCodeConfig(); err != nil {
			t.Fatalf("ensureOpenCodeConfig: %v", err)
		}

		got, err := os.ReadFile(configPath(home))
		if err != nil {
			t.Fatalf("read config: %v", err)
		}
		if !strings.Contains(string(got), `"update": "disable"`) {
			t.Errorf("config %q does not disable self-update", got)
		}
	})

	t.Run("keeps an existing config untouched", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", "")

		path := configPath(home)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		const userConfig = "{\n  \"model\": \"anthropic/claude-sonnet-5-5\"\n}\n"
		if err := os.WriteFile(path, []byte(userConfig), 0o644); err != nil {
			t.Fatalf("write user config: %v", err)
		}

		if err := ensureOpenCodeConfig(); err != nil {
			t.Fatalf("ensureOpenCodeConfig: %v", err)
		}

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read config: %v", err)
		}
		if string(got) != userConfig {
			t.Errorf("existing config was modified: got %q, want %q", got, userConfig)
		}
	})
}

func TestUpsertPwshAlias(t *testing.T) {
	t.Run("appends block when missing", func(t *testing.T) {
		config := "[tools]\nnode = \"lts\"\n"
		want := config + "\n[tool_alias.powershell.versions]\nlts = \"7.6.10\"\n"
		if got := upsertPwshAlias(config, "7.6.10"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("replaces existing block and keeps later sections", func(t *testing.T) {
		config := "[tools]\nnode = \"lts\"\n\n[tool_alias.powershell.versions]\nlts = \"7.4.1\"\n\n[settings]\njson = true\n"
		got := upsertPwshAlias(config, "7.6.10")
		if !strings.Contains(got, "lts = \"7.6.10\"") {
			t.Errorf("new alias missing: %q", got)
		}
		if strings.Contains(got, "7.4.1") {
			t.Errorf("old alias survived: %q", got)
		}
		if !strings.Contains(got, "[settings]\njson = true") {
			t.Errorf("following section damaged: %q", got)
		}
		if !strings.HasPrefix(got, "[tools]\nnode = \"lts\"") {
			t.Errorf("preceding content damaged: %q", got)
		}
	})

	t.Run("replaces block at end of file", func(t *testing.T) {
		config := "[tool_alias.powershell.versions]\nlts = \"7.4.1\"\n"
		want := "[tool_alias.powershell.versions]\nlts = \"7.6.10\"\n"
		if got := upsertPwshAlias(config, "7.6.10"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
