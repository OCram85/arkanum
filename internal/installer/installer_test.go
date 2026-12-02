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
		dest := filepath.Join(t.TempDir(), "tea")

		err := downloadExecutable(context.Background(), srv.URL, dest)
		if err == nil {
			t.Fatal("expected error for 404 response, got nil")
		}
		if !strings.Contains(err.Error(), "unexpected http status: 404") {
			t.Errorf("error = %q, want it to mention the http status", err)
		}
		// Neither the temp file nor the destination may exist afterwards:
		// the bug in #294 wrote the 404 body to disk as a 0755 binary.
		if _, err := os.Stat(filepath.Join(dir, "tea")); !os.IsNotExist(err) {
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
		dest := filepath.Join(t.TempDir(), "tea")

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
		if _, err := os.Stat(filepath.Join(dir, "tea")); !os.IsNotExist(err) {
			t.Errorf("temp file not cleaned up: %v", err)
		}
	})
}

func TestLatestGoVersion(t *testing.T) {
	t.Run("parses latest release", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`[{"version":"go1.27.4"},{"version":"go1.26.9"}]`))
		}))
		defer srv.Close()

		old := goReleasesURL
		goReleasesURL = srv.URL
		t.Cleanup(func() { goReleasesURL = old })

		v, err := latestGoVersion(context.Background())
		if err != nil {
			t.Fatalf("latestGoVersion: %v", err)
		}
		if v != "1.27.4" {
			t.Errorf("version = %q, want %q", v, "1.27.4")
		}
	})

	t.Run("rejects error status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("<html>oops</html>"))
		}))
		defer srv.Close()

		old := goReleasesURL
		goReleasesURL = srv.URL
		t.Cleanup(func() { goReleasesURL = old })

		_, err := latestGoVersion(context.Background())
		if err == nil || !strings.Contains(err.Error(), "unexpected http status: 500") {
			t.Fatalf("err = %v, want unexpected http status: 500", err)
		}
	})
}

func TestLatestGithubRelease(t *testing.T) {
	t.Run("parses tag name", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if want := "/repos/casey/just/releases/latest"; r.URL.Path != want {
				t.Errorf("path = %q, want %q", r.URL.Path, want)
			}
			_, _ = w.Write([]byte(`{"tag_name":"v1.39.0"}`))
		}))
		defer srv.Close()

		old := githubAPIURL
		githubAPIURL = srv.URL
		t.Cleanup(func() { githubAPIURL = old })

		v, err := latestGithubRelease(context.Background(), "casey/just")
		if err != nil {
			t.Fatalf("latestGithubRelease: %v", err)
		}
		if v != "1.39.0" {
			t.Errorf("version = %q, want %q", v, "1.39.0")
		}
	})

	t.Run("rejects rate limit", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"rate limited"}`))
		}))
		defer srv.Close()

		old := githubAPIURL
		githubAPIURL = srv.URL
		t.Cleanup(func() { githubAPIURL = old })

		_, err := latestGithubRelease(context.Background(), "casey/just")
		if err == nil || !strings.Contains(err.Error(), "unexpected http status: 403") {
			t.Fatalf("err = %v, want unexpected http status: 403", err)
		}
	})
}
