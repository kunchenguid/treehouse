package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the installer through sh, stopping at the asset request: no network,
// archive extraction, installation, or sudo is needed to test version resolution.
func TestInstallScriptLatestRedirect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell installer")
	}
	const releaseURL = "https://github.com/kunchenguid/treehouse/releases/"
	for _, tc := range []struct {
		name, effectiveURL, version string
		curlFailure                 bool
	}{
		{name: "versioned tag", effectiveURL: releaseURL + "tag/v3.1.5", version: "v3.1.5"},
		{name: "URL suffixes", effectiveURL: releaseURL + "tag/v3.1.5/?source=latest#asset", version: "v3.1.5"},
		{name: "unprefixed tag", effectiveURL: releaseURL + "tag/3.1.5", version: "3.1.5"},
		{name: "empty result"},
		{name: "empty tag", effectiveURL: releaseURL + "tag/"},
		{name: "no tag redirect", effectiveURL: releaseURL + "latest"},
		{name: "HTTP failure", effectiveURL: releaseURL + "tag/v3.1.5", curlFailure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "curl.log")
			commands := map[string]string{
				"uname": "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo x86_64 ;; *) exit 99 ;; esac\n",
				"curl": `#!/bin/sh
printf '%s\n' "$*" >> "$CURL_LOG"
if [ "$*" = '-fsSLI -o /dev/null -w %{url_effective} https://github.com/kunchenguid/treehouse/releases/latest' ]; then
  [ "$CURL_FAILURE" = false ] || exit 22
  printf '%s' "$EFFECTIVE_URL"
  exit 0
fi
# Refuse every other request, including the asset: never perform a real install.
exit 42
`,
			}
			for name, script := range commands {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("HOME", dir)
			t.Setenv("TMPDIR", dir)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("CURL_LOG", log)
			t.Setenv("EFFECTIVE_URL", tc.effectiveURL)
			failure := "false"
			if tc.curlFailure {
				failure = "true"
			}
			t.Setenv("CURL_FAILURE", failure)
			cmd := exec.Command("sh", filepath.Join("docs", "install.sh"))
			output, err := cmd.CombinedOutput()
			exitErr, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("expected controlled refusal, got %v: %s", err, output)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			requests := strings.Split(strings.TrimSpace(string(data)), "\n")
			if strings.Contains(string(data), "api.github.com") {
				t.Fatalf("must not use the rate-limited API: %s", data)
			}
			if tc.version == "" {
				if len(requests) != 1 || strings.Contains(string(output), "Downloading") {
					t.Fatalf("unresolved version must not request an asset: %s\n%s", data, output)
				}
				wantExit := 1
				if tc.curlFailure {
					wantExit = 22
				} else if !strings.Contains(string(output), "Failed to determine latest version") {
					t.Fatalf("missing empty-version diagnostic: %s", output)
				}
				if exitErr.ExitCode() != wantExit {
					t.Fatalf("exit = %d, want %d: %s", exitErr.ExitCode(), wantExit, output)
				}
				return
			}
			asset := releaseURL + "download/" + tc.version + "/treehouse-v" + strings.TrimPrefix(tc.version, "v") + "-linux-amd64.tar.gz"
			if exitErr.ExitCode() != 42 || len(requests) != 2 || !strings.HasPrefix(requests[1], "-fsSL "+asset+" -o ") {
				t.Fatalf("expected versioned asset request %s, got exit %d:\n%s\n%s", asset, exitErr.ExitCode(), data, output)
			}
		})
	}
}

// The installer must install only an archive that matches the release's
// checksums.txt. curl serves local files and sudo always refuses, so nothing
// outside the temporary HOME is touched.
func TestInstallScriptVerifiesChecksum(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if runtime.GOOS == "windows" {
		// Git for Windows ships a POSIX sh that is usually not on PATH.
		var execPath []byte
		if execPath, err = exec.Command("git", "--exec-path").Output(); err == nil {
			sh = filepath.Join(strings.TrimSpace(string(execPath)), "..", "..", "..", "usr", "bin", "sh.exe")
			_, err = os.Stat(sh)
		}
	}
	if err != nil {
		t.Skipf("POSIX sh not available: %v", err)
	}
	script, err := os.ReadFile(filepath.Join("docs", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}

	const binary = "new treehouse"
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "treehouse", Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(binary)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	const asset = "treehouse-v3.1.8-linux-amd64.tar.gz"
	const otherAsset = "treehouse-v3.1.8-linux-arm64.tar.gz"
	sum := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	otherSum := strings.Repeat("0", 64)
	for _, tc := range []struct {
		name, checksums string // empty checksums: checksums.txt is not published
		installed       bool
	}{
		{name: "match", checksums: otherSum + "  " + otherAsset + "\n" + sum + "  " + asset + "\n", installed: true},
		{name: "mismatch", checksums: sum + "  " + otherAsset + "\n" + otherSum + "  " + asset + "\n"},
		{name: "archive not listed", checksums: sum + "  " + otherAsset + "\n"},
		{name: "checksums.txt missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, "bin")
			release := filepath.Join(home, "release")
			installDir := filepath.Join(home, ".local", "bin")
			installed := filepath.Join(installDir, "treehouse")
			for _, dir := range []string{bin, release, installDir} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			files := map[string]string{
				installed:                     "old treehouse",
				filepath.Join(release, asset): archive.String(),
				filepath.Join(bin, "sudo"):    "#!/bin/sh\nexit 99\n",
				filepath.Join(bin, "uname"):   "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo x86_64 ;; *) exit 99 ;; esac\n",
				filepath.Join(bin, "curl"): `#!/bin/sh
prev= url= out=
for arg; do
  [ "$prev" != -o ] || out="$arg"
  case "$arg" in https://*) url="$arg" ;; esac
  prev="$arg"
done
base=https://github.com/kunchenguid/treehouse/releases
case "$url" in
  "$base/latest") printf '%s' "$base/tag/v3.1.8" ;;
  "$base/download/v3.1.8/"*) cp "$HOME/release/${url##*/}" "$out" 2>/dev/null || exit 22 ;;
  *) exit 99 ;;
esac
`,
			}
			if tc.checksums != "" {
				files[filepath.Join(release, "checksums.txt")] = tc.checksums
			}
			for path, content := range files {
				if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("HOME", home)
			t.Setenv("TMPDIR", home)
			t.Setenv("PATH", strings.Join([]string{bin, installDir, filepath.Dir(sh), os.Getenv("PATH")}, string(os.PathListSeparator)))

			// Pipe the script in, as the documented `curl ... | sh` does.
			cmd := exec.Command(sh)
			cmd.Stdin = strings.NewReader(strings.ReplaceAll(string(script), "\r\n", "\n"))
			output, runErr := cmd.CombinedOutput()
			got, err := os.ReadFile(installed)
			if err != nil {
				t.Fatal(err)
			}
			if tc.installed {
				if runErr != nil || string(got) != binary {
					t.Fatalf("verified archive must install: err = %v, installed %q\n%s", runErr, got, output)
				}
				return
			}
			if runErr == nil || string(got) != "old treehouse" {
				t.Fatalf("unverified archive must not install: err = %v, installed %q\n%s", runErr, got, output)
			}
			if !strings.Contains(strings.ToLower(string(output)), "checksum") {
				t.Fatalf("refusal must name the checksum: %v\n%s", runErr, output)
			}
		})
	}
}
