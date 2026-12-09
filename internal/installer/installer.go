package installer

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gitea.ocram85.com/arkanum/arkanum/internal/logger"
	"gitea.ocram85.com/arkanum/arkanum/internal/shell"
)

// DockerCLI installs the latest docker CLI via mise. Before the mise path
// this set up Docker's apt repository (keyring, sources.list, update) just to
// get the client binary; the docker/cli release archive carries the same one.
func DockerCLI(c context.Context) error {
	return miseUse(c, "docker-cli@latest")
}

// DotNet installs the latest LTS .NET SDK via mise. mise only provides the
// binaries; .NET is still dynamically linked against the system ICU, so the
// apt requirement stays.
func DotNet(c context.Context) error {
	if err := aptRequirements(c, "libicu74"); err != nil {
		return fmt.Errorf("dotnet: %w", err)
	}
	if err := miseUse(c, "dotnet@lts"); err != nil {
		return err
	}

	logger.Info("Cleaning up...")
	shell.ExecSudoCommand(c, true, "apt-get", "clean")
	shell.ExecSudoCommand(c, true, "rm", "-rf", "/tmp/*", "/var/lib/apt/lists/*", "/var/tmp/*")

	logger.Info("dotnet done.")
	return nil
}

// GoLang installs the given Go version via mise, or the latest if version is
// empty.
func GoLang(c context.Context, version string) error {
	spec := "go@latest"
	if version != "" {
		spec = "go@" + version
	}
	return miseUse(c, spec)
}

// Bun installs the latest Bun version via mise.
func Bun(c context.Context) error {
	return miseUse(c, "bun@latest")
}

// Mise installs the mise version manager, activates it in the system bash
// profile, and registers its completion script. Every tool installer depends
// on it, and profile edits are idempotent so back-to-back installs (session
// restore) do not spam /etc/bash.bashrc.
func Mise(c context.Context) error {
	if miseReady(c) {
		logger.Info("mise is already installed.")
		return nil
	}

	logger.Info("Installing mise as version manager...")
	// MISE_INSTALL_HELP=0 silences the installer hint, arkanum wires the
	// activation lines into the system profile itself below.
	if err := shell.ExecCommand(c, "bash", "-c",
		"export MISE_INSTALL_HELP=0 && curl -#fSL https://mise.run | bash",
	); err != nil {
		return fmt.Errorf("mise: %w", err)
	}

	logger.Info("Adding mise to profile...")
	if err := appendProfileLine(c, `export PATH="$HOME/.local/bin:$PATH"`); err != nil {
		return fmt.Errorf("mise PATH: %w", err)
	}
	if err := appendProfileLine(c, `eval "$($HOME/.local/bin/mise activate bash)"`); err != nil {
		return fmt.Errorf("mise activate: %w", err)
	}

	logger.Info("Adding mise completion to profile...")
	// The completion script is self-contained, it does not need the
	// bash-completion framework; sourcing it explicitly mirrors how the
	// Dockerfile registers the arkanum completion. The PATH export above
	// matters here, the script looks up `mise` in $PATH when completing.
	if err := shell.ExecCommand(c, "bash", "-c",
		miseBinary()+` completion bash | sudo -E tee /etc/bash_completion.d/mise > /dev/null`,
	); err != nil {
		return fmt.Errorf("mise completion: %w", err)
	}
	if err := appendProfileLine(c, `source /etc/bash_completion.d/mise`); err != nil {
		return fmt.Errorf("mise completion source: %w", err)
	}

	logger.Info("done.")
	logger.Info("Please reload bash profile to finalize.")
	return nil
}

// NodeJS installs the latest Node.js LTS via mise.
func NodeJS(c context.Context) error {
	return miseUse(c, "node@lts")
}

// #region opencode
// OpenCode installs the latest OpenCode CLI via mise and seeds a global config
// that disables OpenCode's self-update. mise owns the binary, so letting
// OpenCode upgrade itself would replace the shim target behind mise's back.
func OpenCode(c context.Context) error {
	if err := miseUse(c, "opencode@latest"); err != nil {
		return err
	}
	if err := ensureOpenCodeConfig(); err != nil {
		return fmt.Errorf("opencode config: %w", err)
	}
	logger.Info("Run 'opencode auth login' (or '/connect' in the TUI) to add a model provider.")
	return nil
}

// openCodeConfig is the minimal global config arkanum seeds on install. An
// existing config is never overwritten, so user edits survive session restore.
//
//go:embed opencode-config.jsonc
var openCodeConfig []byte

// ensureOpenCodeConfig writes the global OpenCode config if it does not exist
// yet. The location follows XDG_CONFIG_HOME when set, like OpenCode itself.
func ensureOpenCodeConfig() error {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(shell.HomeDir(), ".config")
	}
	path := filepath.Join(base, "opencode", "opencode.jsonc")

	if _, err := os.Stat(path); err == nil {
		logger.Info(fmt.Sprintf("Keeping existing OpenCode config (%s).", path))
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if err := os.WriteFile(path, openCodeConfig, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	logger.Info(fmt.Sprintf("Wrote OpenCode config (%s).", path))
	return nil
}

// #endregion opencode

// PowerShell installs the latest PowerShell LTS via mise. Like dotnet it
// links against the system ICU (apt), and the mise powershell backend has no
// built-in `lts` alias, so ensurePwshAlias defines one before installing.
func PowerShell(c context.Context) error {
	if err := aptRequirements(c, "libicu74"); err != nil {
		return fmt.Errorf("powershell: %w", err)
	}
	// Mise first: ensurePwshAlias asks it for the release list.
	if err := Mise(c); err != nil {
		return err
	}
	if err := ensurePwshAlias(c); err != nil {
		return err
	}
	return miseUse(c, "powershell@lts")
}

// GiteaTools installs the Gitea changelog tool and the Gitea CLI (gt).
//
// gt replaces the archived tea CLI and comes from the gitea.com release
// server via the mise forgejo backend: it resolves @latest correctly and
// verifies the release checksums.txt, both of which the old dl.gitea.io
// download lacked (see #323).
//
// The changelog generator is archived upstream as well but has no gt
// equivalent, and its "version stream" is just 1.0.0 and main, so it stays
// a pinned manual download to the system path.
func GiteaTools(c context.Context) error {
	const changelogVersion = "main"

	logger.Info("Installing Gitea changelog tool...")
	changelogURL := fmt.Sprintf("https://dl.gitea.io/changelog-tool/%s/changelog-%s-linux-amd64", changelogVersion, changelogVersion)
	if err := downloadExecutable(c, changelogURL, "/usr/bin/changelog"); err != nil {
		return fmt.Errorf("gitea changelog: %w", err)
	}
	logger.Info("'changelog' command installed.")

	logger.Info("Installing Gitea CLI (gt)...")
	return miseUse(c, "forgejo:gitea/cli[api_url=https://gitea.com/api/v1,bin=gt]@latest")
}

// LazyGit installs the latest lazygit binary via mise.
func LazyGit(c context.Context) error {
	return miseUse(c, "lazygit@latest")
}

// Just installs the latest just version via mise.
func Just(c context.Context) error {
	return miseUse(c, "just@latest")
}

// ── mise helpers ─────────────────────────────────────────────────────────────

// miseUse ensures mise is set up, then resolves the given tool spec via
// `mise use --global`, e.g. "node@lts" or "go@1.23.4".
func miseUse(c context.Context, spec string) error {
	if err := Mise(c); err != nil {
		return err
	}
	logger.Info(fmt.Sprintf("Installing %s via mise...", spec))
	if err := shell.ExecCommand(c, miseBinary(), "use", "--global", spec); err != nil {
		return fmt.Errorf("mise use %s: %w", spec, err)
	}
	logger.Info("done.")
	logger.Info("Please reload bash profile to finalize.")
	return nil
}

// miseBinary returns the path where the official installer places the mise
// binary. Callers use it by absolute path: a fresh install lands in
// ~/.local/bin which is not yet on the current process' PATH.
func miseBinary() string {
	return filepath.Join(shell.HomeDir(), ".local", "bin", "mise")
}

// miseReady reports whether the mise binary exists and its activation line is
// already in the system profile, so repeat Mise() calls are cheap.
func miseReady(c context.Context) bool {
	if _, err := os.Stat(miseBinary()); err != nil {
		return false
	}
	_, err := shell.ExecCommandOutput(c, "grep", "-qxF",
		`eval "$($HOME/.local/bin/mise activate bash)"`, "/etc/bash.bashrc")
	return err == nil
}

// appendProfileLine appends a line to /etc/bash.bashrc unless it is already
// present.
func appendProfileLine(c context.Context, line string) error {
	q := shellQuote(line)
	return shell.ExecCommand(c, "bash", "-c",
		`grep -qxF `+q+` /etc/bash.bashrc || echo `+q+` | sudo -E tee -a /etc/bash.bashrc > /dev/null`)
}

// shellQuote wraps s in single quotes so it survives as one bash word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// pwshLTSFallback is the PowerShell LTS major line arkanum falls back to when
// the release list is unreachable. Microsoft names an LTS every even minor
// (7.4, 7.6, ...), so the major doubles as a resolvable version prefix.
// Renovate: keep in sync with the current LTS, see
// https://learn.microsoft.com/en-us/powershell/scripting/install/powershell-support-lifecycle.
const pwshLTSFallback = "7.6"

const pwshAliasHeader = "[tool_alias.powershell.versions]"

// ensurePwshAlias writes `[tool_alias.powershell.versions] lts = "<version>"`
// into the global mise config so `powershell@lts` resolves. The version is the
// newest even minor from `mise ls-remote powershell`, which matches
// Microsoft's LTS policy.
func ensurePwshAlias(c context.Context) error {
	logger.Info("Determining PowerShell LTS version...")
	version := ""
	if out, err := shell.ExecCommandOutput(c, miseBinary(), "ls-remote", "powershell"); err == nil {
		version = newestEvenMinor(out)
	}
	if version == "" {
		logger.Info(fmt.Sprintf("release list unavailable, falling back to LTS major %s", pwshLTSFallback))
		version = pwshLTSFallback
	}

	path := filepath.Join(shell.HomeDir(), ".config", "mise", "config.toml")
	var current []byte
	if data, err := os.ReadFile(path); err == nil {
		current = data
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("pwsh alias: read %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("pwsh alias: create config dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(upsertPwshAlias(string(current), version)), 0o644); err != nil {
		return fmt.Errorf("pwsh alias: write %s: %w", path, err)
	}
	logger.Info(fmt.Sprintf("Set PowerShell LTS alias to %s.", version))
	return nil
}

// newestEvenMinor picks the highest version with an even minor number from
// mise `ls-remote` output (one version per line, ascending). Empty input or no
// match yields "".
func newestEvenMinor(out []byte) string {
	best, bestMinor := "", -1
	for _, line := range strings.Fields(string(out)) {
		parts := strings.Split(line, ".")
		if len(parts) < 2 {
			continue
		}
		minor, err := strconv.Atoi(parts[1])
		if err != nil || minor%2 != 0 {
			continue
		}
		if minor >= bestMinor {
			best, bestMinor = line, minor
		}
	}
	return best
}

// upsertPwshAlias replaces the pwsh tool_alias block in a mise config, or
// appends it. The rest of the file is kept verbatim. Pure string handling on
// purpose: the CLI stays on its single external dependency, no toml lib.
func upsertPwshAlias(config, version string) string {
	block := fmt.Sprintf("%s\nlts = %q\n", pwshAliasHeader, version)
	if i := strings.Index(config, pwshAliasHeader); i >= 0 {
		end := len(config)
		if j := strings.Index(config[i+len(pwshAliasHeader):], "\n["); j >= 0 {
			end = i + len(pwshAliasHeader) + j + 1
		}
		return config[:i] + block + config[end:]
	}
	if config != "" && !strings.HasSuffix(config, "\n") {
		config += "\n"
	}
	return config + "\n" + block
}

// ── system helpers ──────────────────────────────────────────────────────────

// aptRequirements updates the package index and installs the given system
// packages, needed by mise-installed tools that link against system libs.
func aptRequirements(c context.Context, pkgs ...string) error {
	logger.Info("Getting required packages...")
	if err := shell.ExecSudoCommand(c, true, "apt-get", "update"); err != nil {
		return fmt.Errorf("apt-get update: %w", err)
	}
	args := append([]string{"install", "-y", "--no-install-recommends"}, pkgs...)
	if err := shell.ExecSudoCommand(c, false, "apt-get", args...); err != nil {
		return fmt.Errorf("apt-get install %s: %w", strings.Join(pkgs, " "), err)
	}
	return nil
}

// get performs a GET bound to the caller's context, so a cancellation or a
// deadline aborts the in-flight request instead of hanging until the remote
// end replies.
func get(c context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(c, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

// downloadExecutable fetches url into the temp dir, verifies the response,
// then installs it to dest via `sudo install` so root owns the final binary.
// Nothing is written to dest unless the server answered with 200.
func downloadExecutable(c context.Context, url, dest string) error {
	name := filepath.Base(dest)
	tmpPath := filepath.Join(os.TempDir(), name)

	resp, err := get(c, url)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected http status: %s", resp.Status)
	}

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("create tmp file: %w", err)
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("write tmp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close tmp file: %w", err)
	}

	if err := shell.ExecSudoCommand(c, false, "install", "-m", "0755", tmpPath, dest); err != nil {
		return fmt.Errorf("sudo install to %s: %w", dest, err)
	}
	shell.ExecCommand(c, "rm", "-f", tmpPath)
	return nil
}
