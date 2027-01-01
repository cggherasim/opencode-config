package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	header := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}
	if err := tarWriter.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(content); err != nil {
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

func makeZip(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func checksumHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type releaseFixture struct {
	version    string
	archive    string
	data       []byte
	checksum   string
	checksums  string
	archiveHit *atomic.Int32
}

func newReleaseServer(t *testing.T, fixture releaseFixture) *httptest.Server {
	t.Helper()
	if fixture.checksum == "" {
		fixture.checksum = checksumHex(fixture.data)
	}
	if fixture.checksums == "" {
		fixture.checksums = fmt.Sprintf("%s  %s\n", fixture.checksum, fixture.archive)
	}
	var archiveHits atomic.Int32
	fixture.archiveHit = &archiveHits
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v"+fixture.version, http.StatusFound)
	})
	mux.HandleFunc("/releases/tag/v"+fixture.version, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("release"))
	})
	mux.HandleFunc("/download/v"+fixture.version+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fixture.checksums))
	})
	mux.HandleFunc("/download/v"+fixture.version+"/"+fixture.archive, func(w http.ResponseWriter, r *http.Request) {
		archiveHits.Add(1)
		_, _ = w.Write(fixture.data)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func writeTarget(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode-kit")
	if err := os.WriteFile(path, []byte("old-binary"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunUpdatesExecutable(t *testing.T) {
	version := "0.3.0"
	archiveName := fmt.Sprintf("opencode-kit_%s_linux_amd64.tar.gz", version)
	newBinary := []byte("new-binary-content")
	archiveData := makeTarGz(t, "opencode-kit", newBinary)
	server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: archiveData})
	target := writeTarget(t, 0o750)

	result, err := Run(context.Background(), Options{
		CurrentVersion: "0.2.0",
		ReleasesBase:   server.URL,
		ExecutablePath: target,
		GOOS:           "linux",
		GOARCH:         "amd64",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.UpdateAvailable || !result.Updated || result.TargetVersion != version || result.Archive != archiveName {
		t.Fatalf("unexpected result: %#v", result)
	}
	if result.Checksum != checksumHex(archiveData) {
		t.Fatalf("checksum = %q", result.Checksum)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "Updated opencode-kit from 0.2.0 to 0.3.0") {
		t.Fatalf("unexpected messages: %v", result.Messages)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(newBinary) {
		t.Fatalf("binary = %q", data)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o750 {
		t.Fatalf("mode = %o, want 750", info.Mode().Perm())
	}
}

func TestRunExplicitVersionZip(t *testing.T) {
	version := "0.3.0"
	archiveName := fmt.Sprintf("opencode-kit_%s_windows_arm64.zip", version)
	newBinary := []byte("windows-binary")
	archiveData := makeZip(t, "opencode-kit.exe", newBinary)
	server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: archiveData})
	target := writeTarget(t, 0o755)

	result, err := Run(context.Background(), Options{
		CurrentVersion:   "0.2.0",
		RequestedVersion: version,
		ReleasesBase:     server.URL,
		ExecutablePath:   target,
		GOOS:             "windows",
		GOARCH:           "arm64",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.TargetVersion != version || result.Archive != archiveName || !result.Updated {
		t.Fatalf("unexpected result: %#v", result)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != string(newBinary) {
		t.Fatalf("binary = %q %v", data, err)
	}
}

func TestRunCheckOnlyAndUpToDate(t *testing.T) {
	version := "0.3.0"
	archiveName := fmt.Sprintf("opencode-kit_%s_linux_amd64.tar.gz", version)
	archiveData := makeTarGz(t, "opencode-kit", []byte("new"))
	server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: archiveData})
	target := writeTarget(t, 0o755)

	check, err := Run(context.Background(), Options{
		CurrentVersion:   "0.2.0",
		RequestedVersion: version,
		CheckOnly:        true,
		ReleasesBase:     server.URL,
		ExecutablePath:   target,
		GOOS:             "linux",
		GOARCH:           "amd64",
	})
	if err != nil || !check.UpdateAvailable || check.Updated || len(check.Messages) == 0 {
		t.Fatalf("unexpected check: %#v %v", check, err)
	}
	if data, _ := os.ReadFile(target); string(data) != "old-binary" {
		t.Fatal("check-only modified binary")
	}

	same, err := Run(context.Background(), Options{
		CurrentVersion:   "v0.2.0",
		RequestedVersion: "0.2.0",
		ReleasesBase:     "http://127.0.0.1:1",
		ExecutablePath:   target,
	})
	if err != nil || same.UpdateAvailable || same.Updated {
		t.Fatalf("unexpected up-to-date result: %#v %v", same, err)
	}
}

func TestRunDryRun(t *testing.T) {
	version := "0.3.0"
	archiveName := fmt.Sprintf("opencode-kit_%s_linux_amd64.tar.gz", version)
	archiveData := makeTarGz(t, "opencode-kit", []byte("new"))
	server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: archiveData})
	target := writeTarget(t, 0o755)

	result, err := Run(context.Background(), Options{
		CurrentVersion:   "0.2.0",
		RequestedVersion: version,
		DryRun:           true,
		ReleasesBase:     server.URL,
		ExecutablePath:   target,
		GOOS:             "linux",
		GOARCH:           "amd64",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.DryRun || result.Updated || !result.UpdateAvailable || result.URL == "" || result.Checksum == "" || result.Executable != target {
		t.Fatalf("unexpected dry-run result: %#v", result)
	}
	joined := strings.Join(result.Messages, "\n")
	if !strings.Contains(joined, "Would update") || !strings.Contains(joined, "SHA-256") {
		t.Fatalf("unexpected dry-run messages: %v", result.Messages)
	}
	if data, _ := os.ReadFile(target); string(data) != "old-binary" {
		t.Fatal("dry-run modified binary")
	}
}

func TestRunErrors(t *testing.T) {
	version := "0.3.0"
	archiveName := fmt.Sprintf("opencode-kit_%s_linux_amd64.tar.gz", version)
	validArchive := makeTarGz(t, "opencode-kit", []byte("new"))
	target := writeTarget(t, 0o755)

	t.Run("checksum mismatch", func(t *testing.T) {
		server := newReleaseServer(t, releaseFixture{
			version: version, archive: archiveName, data: validArchive, checksum: strings.Repeat("0", 64),
		})
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", RequestedVersion: version, ReleasesBase: server.URL,
			ExecutablePath: target, GOOS: "linux", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "checksum verification failed") {
			t.Fatalf("unexpected error: %v", err)
		}
		if data, _ := os.ReadFile(target); string(data) != "old-binary" {
			t.Fatal("checksum failure modified binary")
		}
	})

	t.Run("missing checksum entry", func(t *testing.T) {
		server := newReleaseServer(t, releaseFixture{
			version: version, archive: archiveName, data: validArchive, checksums: "abc  other.tar.gz\n",
		})
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", RequestedVersion: version, ReleasesBase: server.URL,
			ExecutablePath: target, GOOS: "linux", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "not found in checksums.txt") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid archive", func(t *testing.T) {
		badData := []byte("not an archive")
		server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: badData})
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", RequestedVersion: version, ReleasesBase: server.URL,
			ExecutablePath: target, GOOS: "linux", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "invalid gzip archive") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("missing binary in archive", func(t *testing.T) {
		noBinary := makeTarGz(t, "README.md", []byte("docs"))
		server := newReleaseServer(t, releaseFixture{version: version, archive: archiveName, data: noBinary})
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", RequestedVersion: version, ReleasesBase: server.URL,
			ExecutablePath: target, GOOS: "linux", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "binary opencode-kit not found") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid version", func(t *testing.T) {
		if _, err := Run(context.Background(), Options{CurrentVersion: "0.2.0", RequestedVersion: "bad"}); err == nil {
			t.Fatal("expected invalid version error")
		}
	})

	t.Run("unsupported platform", func(t *testing.T) {
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", RequestedVersion: version, ReleasesBase: "http://127.0.0.1:1",
			ExecutablePath: target, GOOS: "plan9", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "unsupported operating system") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid latest redirect", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/latest" {
				http.Redirect(w, r, "/releases/tag/latest", http.StatusFound)
				return
			}
			_, _ = w.Write([]byte("release"))
		}))
		defer server.Close()
		_, err := Run(context.Background(), Options{
			CurrentVersion: "0.2.0", ReleasesBase: server.URL, ExecutablePath: target, GOOS: "linux", GOARCH: "amd64",
		})
		if err == nil || !strings.Contains(err.Error(), "could not determine the latest release tag") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestCheckRedirectRejectsHTTPSDowngrade(t *testing.T) {
	httpsURL, err := url.Parse("https://github.com/cggherasim/opencode-kit/releases")
	if err != nil {
		t.Fatal(err)
	}
	httpURL, err := url.Parse("http://example.com/archive.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	via := []*http.Request{{URL: httpsURL}}
	if err := checkRedirect(&http.Request{URL: httpsURL}, via); err != nil {
		t.Fatalf("https redirect rejected: %v", err)
	}
	if err := checkRedirect(&http.Request{URL: httpURL}, via); err == nil || !strings.Contains(err.Error(), "refusing redirect from https") {
		t.Fatalf("expected https downgrade rejection, got %v", err)
	}
	if client := defaultHTTPClient(); client.CheckRedirect == nil {
		t.Fatal("default HTTP client has no redirect policy")
	}
}
