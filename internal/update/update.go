package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	DefaultReleasesBase = "https://github.com/cggherasim/opencode-kit/releases"
	maxChecksumsSize    = 1 << 20
	maxArchiveSize      = 128 << 20
	maxBinarySize       = 256 << 20
)

var releaseTagPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

type Options struct {
	CurrentVersion   string
	RequestedVersion string
	CheckOnly        bool
	DryRun           bool
	ReleasesBase     string
	ExecutablePath   string
	GOOS             string
	GOARCH           string
	Client           *http.Client
}

type Result struct {
	CurrentVersion  string   `json:"currentVersion"`
	TargetVersion   string   `json:"targetVersion"`
	UpdateAvailable bool     `json:"updateAvailable"`
	Updated         bool     `json:"updated"`
	DryRun          bool     `json:"dryRun"`
	Archive         string   `json:"archive,omitempty"`
	URL             string   `json:"url,omitempty"`
	Checksum        string   `json:"checksum,omitempty"`
	Executable      string   `json:"executable,omitempty"`
	Messages        []string `json:"messages,omitempty"`
}

func normalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		return "dev"
	}
	return version
}

func normalizeTag(version string) (string, error) {
	tag := strings.TrimSpace(version)
	if tag == "" {
		return "", fmt.Errorf("version is empty")
	}
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	if !releaseTagPattern.MatchString(tag) {
		return "", fmt.Errorf("invalid version %q: expected vMAJOR.MINOR.PATCH", version)
	}
	return tag, nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	if len(via) > 0 && via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("refusing redirect from https to %s", req.URL.Scheme)
	}
	return nil
}

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: checkRedirect}
}

func request(ctx context.Context, client *http.Client, rawURL, userAgent string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, fmt.Errorf("GET %s: HTTP %d", rawURL, resp.StatusCode)
	}
	return resp, nil
}

func latestTag(ctx context.Context, client *http.Client, releasesBase, userAgent string) (string, error) {
	resp, err := request(ctx, client, releasesBase+"/latest", userAgent)
	if err != nil {
		return "", fmt.Errorf("could not determine the latest release: %w", err)
	}
	defer resp.Body.Close()
	if resp.Request == nil || resp.Request.URL == nil {
		return "", fmt.Errorf("could not determine the latest release tag")
	}
	finalURL, err := url.Parse(resp.Request.URL.String())
	if err != nil {
		return "", fmt.Errorf("could not determine the latest release tag")
	}
	tag := path.Base(finalURL.Path)
	if tag == "" || tag == "latest" || !releaseTagPattern.MatchString(tag) {
		return "", fmt.Errorf("could not determine the latest release tag (resolved to %q)", finalURL.Path)
	}
	return tag, nil
}

func download(ctx context.Context, client *http.Client, rawURL, userAgent string, maxBytes int64) ([]byte, error) {
	resp, err := request(ctx, client, rawURL, userAgent)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("download from %s exceeds size limit", rawURL)
	}
	return data, nil
}

func archiveName(version, goos, goarch string) (string, error) {
	switch goos {
	case "linux", "darwin", "windows":
	default:
		return "", fmt.Errorf("unsupported operating system: %s", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("unsupported architecture: %s", goarch)
	}
	extension := ".tar.gz"
	if goos == "windows" {
		extension = ".zip"
	}
	return fmt.Sprintf("opencode-kit_%s_%s_%s%s", version, goos, goarch, extension), nil
}

func binaryName(goos string) string {
	if goos == "windows" {
		return "opencode-kit.exe"
	}
	return "opencode-kit"
}

func lookupChecksum(data []byte, archive string) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name != archive {
			continue
		}
		checksum := strings.ToLower(fields[0])
		decoded, err := hex.DecodeString(checksum)
		if err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("invalid checksum for %s in checksums.txt", archive)
		}
		return checksum, nil
	}
	return "", fmt.Errorf("checksum for %s not found in checksums.txt", archive)
}

func verifyChecksum(data []byte, expected string) error {
	expectedBytes, err := hex.DecodeString(expected)
	if err != nil || len(expectedBytes) != sha256.Size {
		return fmt.Errorf("invalid expected checksum")
	}
	actual := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(actual[:], expectedBytes) != 1 {
		return fmt.Errorf("checksum verification failed")
	}
	return nil
}

func archiveEntryName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "./")
	return path.Clean(name)
}

func extractBinary(archive string, data []byte, expectedBinary string) ([]byte, error) {
	if strings.HasSuffix(archive, ".zip") {
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("invalid zip archive %s: %w", archive, err)
		}
		for _, file := range reader.File {
			if archiveEntryName(file.Name) != expectedBinary {
				continue
			}
			stream, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer stream.Close()
			binary, err := io.ReadAll(io.LimitReader(stream, maxBinarySize+1))
			if err != nil {
				return nil, err
			}
			if int64(len(binary)) > maxBinarySize {
				return nil, fmt.Errorf("binary %s exceeds size limit", expectedBinary)
			}
			return binary, nil
		}
		return nil, fmt.Errorf("binary %s not found in archive %s", expectedBinary, archive)
	}

	gzipReader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid gzip archive %s: %w", archive, err)
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid tar archive %s: %w", archive, err)
		}
		if archiveEntryName(header.Name) != expectedBinary {
			continue
		}
		binary, err := io.ReadAll(io.LimitReader(tarReader, maxBinarySize+1))
		if err != nil {
			return nil, err
		}
		if int64(len(binary)) > maxBinarySize {
			return nil, fmt.Errorf("binary %s exceeds size limit", expectedBinary)
		}
		return binary, nil
	}
	return nil, fmt.Errorf("binary %s not found in archive %s", expectedBinary, archive)
}

func resolveExecutablePath(path string) (string, error) {
	if path == "" {
		var err error
		path, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("could not determine executable path: %w", err)
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func replaceExecutable(path string, data []byte, mode fs.FileMode) error {
	if mode == 0 {
		mode = 0o755
	}
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".opencode-kit-update-*")
	if err != nil {
		return fmt.Errorf("create temporary binary in %s: %w", dir, err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	if runtime.GOOS == "windows" {
		backup := fmt.Sprintf("%s.old-%d", path, os.Getpid())
		_ = os.Remove(backup)
		if err := os.Rename(path, backup); err != nil {
			return fmt.Errorf("move current binary: %w", err)
		}
		if err := os.Rename(tempName, path); err != nil {
			_ = os.Rename(backup, path)
			return fmt.Errorf("replace binary: %w", err)
		}
		cleanup = false
		_ = os.Remove(backup)
		return nil
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace binary: %w", err)
	}
	cleanup = false
	return nil
}

// Run checks for or installs a release of opencode-kit.
func Run(ctx context.Context, options Options) (Result, error) {
	current := normalizeVersion(options.CurrentVersion)
	releasesBase := strings.TrimRight(strings.TrimSpace(options.ReleasesBase), "/")
	if releasesBase == "" {
		releasesBase = DefaultReleasesBase
	}
	client := options.Client
	if client == nil {
		client = defaultHTTPClient()
	}
	goos := options.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := options.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	userAgent := "opencode-kit/" + current

	tag := ""
	if strings.TrimSpace(options.RequestedVersion) == "" {
		latest, err := latestTag(ctx, client, releasesBase, userAgent)
		if err != nil {
			return Result{}, err
		}
		tag = latest
	} else {
		var err error
		tag, err = normalizeTag(options.RequestedVersion)
		if err != nil {
			return Result{}, err
		}
	}
	target := strings.TrimPrefix(tag, "v")
	result := Result{
		CurrentVersion: current,
		TargetVersion:  target,
		DryRun:         options.DryRun,
	}
	if current == target {
		result.Messages = []string{fmt.Sprintf("opencode-kit %s is already installed.", current)}
		return result, nil
	}
	result.UpdateAvailable = true
	if options.CheckOnly {
		result.Messages = []string{fmt.Sprintf("Update available: %s -> %s", current, target)}
		return result, nil
	}

	archive, err := archiveName(target, goos, goarch)
	if err != nil {
		return Result{}, err
	}
	execPath, err := resolveExecutablePath(options.ExecutablePath)
	if err != nil {
		return Result{}, err
	}
	result.Archive = archive
	result.Executable = execPath
	result.URL = fmt.Sprintf("%s/download/%s/%s", releasesBase, tag, archive)

	checksumsURL := fmt.Sprintf("%s/download/%s/checksums.txt", releasesBase, tag)
	checksumsData, err := download(ctx, client, checksumsURL, userAgent, maxChecksumsSize)
	if err != nil {
		return Result{}, fmt.Errorf("download checksums: %w", err)
	}
	checksum, err := lookupChecksum(checksumsData, archive)
	if err != nil {
		return Result{}, err
	}
	result.Checksum = checksum
	if options.DryRun {
		result.Messages = []string{
			fmt.Sprintf("Would update opencode-kit from %s to %s.", current, target),
			fmt.Sprintf("Archive: %s", result.URL),
			fmt.Sprintf("SHA-256: %s", checksum),
			fmt.Sprintf("Destination: %s", execPath),
		}
		return result, nil
	}

	archiveData, err := download(ctx, client, result.URL, userAgent, maxArchiveSize)
	if err != nil {
		return Result{}, fmt.Errorf("download archive: %w", err)
	}
	if err := verifyChecksum(archiveData, checksum); err != nil {
		return Result{}, err
	}
	binary, err := extractBinary(archive, archiveData, binaryName(goos))
	if err != nil {
		return Result{}, err
	}
	if len(binary) == 0 {
		return Result{}, fmt.Errorf("extracted binary is empty")
	}
	mode := fs.FileMode(0o755)
	if info, err := os.Stat(execPath); err == nil {
		if existing := info.Mode().Perm(); existing != 0 {
			mode = existing
		}
	}
	if err := replaceExecutable(execPath, binary, mode); err != nil {
		return Result{}, err
	}
	result.Updated = true
	result.Messages = []string{fmt.Sprintf("Updated opencode-kit from %s to %s at %s.", current, target, execPath)}
	return result, nil
}
