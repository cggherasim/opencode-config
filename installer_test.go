package opencodekit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func skipUnsupportedInstallerPlatform(t *testing.T) {
	t.Helper()
	switch runtime.GOOS {
	case "linux", "darwin":
	default:
		t.Skip("install.sh supports Linux and macOS only")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh supports amd64 and arm64 only")
	}
}

func fakeReleaseArchive(t *testing.T, version string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	script := fmt.Sprintf("#!/bin/sh\nif [ \"${1:-}\" = \"--version\" ]; then printf '%s\\n' '%s'; fi\n", version, version)
	header := &tar.Header{Name: "opencode-kit", Mode: 0o755, Size: int64(len(script))}
	if err := tarWriter.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write([]byte(script)); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func releaseTestServer(t *testing.T, version string, archive []byte, checksum string) *httptest.Server {
	t.Helper()
	archiveName := fmt.Sprintf("opencode-kit_%s_%s_%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v"+version, http.StatusFound)
	})
	mux.HandleFunc("/releases/tag/v"+version, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("release"))
	})
	mux.HandleFunc("/download/v"+version+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  %s\n", checksum, archiveName)
	})
	mux.HandleFunc("/download/v"+version+"/"+archiveName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	return httptest.NewServer(mux)
}

func TestInstallScriptDownloadAndVerify(t *testing.T) {
	skipUnsupportedInstallerPlatform(t)
	version := "0.2.0"
	archive := fakeReleaseArchive(t, version)
	sum := sha256.Sum256(archive)
	server := releaseTestServer(t, version, archive, hex.EncodeToString(sum[:]))
	defer server.Close()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("/bin/sh", filepath.Join(wd, "install.sh"), "--version", "v"+version, "--dir", dest)
	cmd.Env = append(os.Environ(), "OPENCODE_KIT_RELEASE_BASE_URL="+server.URL)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	installed := filepath.Join(dest, "opencode-kit")
	info, err := os.Stat(installed)
	if err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("installed binary is not executable: %v", info.Mode())
	}
	versionOutput, err := exec.Command(installed, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(versionOutput)) != version {
		t.Fatalf("installed version = %q, want %q", versionOutput, version)
	}
}

func TestInstallScriptRejectsChecksumMismatch(t *testing.T) {
	skipUnsupportedInstallerPlatform(t)
	version := "0.2.0"
	archive := fakeReleaseArchive(t, version)
	server := releaseTestServer(t, version, archive, strings.Repeat("0", 64))
	defer server.Close()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("/bin/sh", filepath.Join(wd, "install.sh"), "--version", "v"+version, "--dir", dest)
	cmd.Env = append(os.Environ(), "OPENCODE_KIT_RELEASE_BASE_URL="+server.URL)
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("install.sh accepted mismatched checksum:\n%s", output)
	}
	if !strings.Contains(string(output), "checksum verification failed") {
		t.Fatalf("unexpected output:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(dest, "opencode-kit")); !os.IsNotExist(err) {
		t.Fatal("mismatched archive was installed")
	}
}

func TestInstallScriptWgetLatestFallback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("wget fallback test runs on Linux")
	}
	skipUnsupportedInstallerPlatform(t)
	if _, err := exec.LookPath("wget"); err != nil {
		t.Skip("wget is not installed")
	}
	version := "0.2.0"
	archive := fakeReleaseArchive(t, version)
	sum := sha256.Sum256(archive)
	server := releaseTestServer(t, version, archive, hex.EncodeToString(sum[:]))
	defer server.Close()

	restricted := t.TempDir()
	for _, name := range []string{
		"uname", "mktemp", "awk", "sed", "tail", "tr", "wget", "mkdir", "tar", "gzip", "find", "head", "install", "rm", "sha256sum", "shasum",
	} {
		path, err := exec.LookPath(name)
		if err != nil {
			if name == "sha256sum" || name == "shasum" {
				continue
			}
			t.Skipf("required test tool missing: %s", name)
		}
		if err := os.Symlink(path, filepath.Join(restricted, name)); err != nil {
			t.Fatal(err)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("/bin/sh", filepath.Join(wd, "install.sh"), "--dir", dest)
	cmd.Env = []string{
		"PATH=" + restricted,
		"HOME=" + t.TempDir(),
		"TMPDIR=" + t.TempDir(),
		"OPENCODE_KIT_RELEASE_BASE_URL=" + server.URL,
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh with wget failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(dest, "opencode-kit")); err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}
}

func TestInstallScriptRejectsInvalidVersion(t *testing.T) {
	skipUnsupportedInstallerPlatform(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("/bin/sh", filepath.Join(wd, "install.sh"), "--version", "v1.2", "--dir", dest)
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("install.sh accepted invalid version:\n%s", output)
	}
	if !strings.Contains(string(output), "invalid release tag") {
		t.Fatalf("unexpected output:\n%s", output)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("install.sh modified destination for invalid version: %v", err)
	}
}
