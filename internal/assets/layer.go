package assets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// LayeredFS overlays asset roots on top of a base filesystem.
// Later roots take precedence. Profile and component directories are shadowed
// as whole units so a user override cannot inherit stale files from a lower
// layer.
type LayeredFS struct {
	roots []fs.FS
}

// NewLayeredFS builds a filesystem with overlays applied in order over base.
func NewLayeredFS(base fs.FS, overlays ...fs.FS) fs.FS {
	roots := make([]fs.FS, 0, len(overlays)+1)
	for index := len(overlays) - 1; index >= 0; index-- {
		if overlays[index] != nil {
			roots = append(roots, overlays[index])
		}
	}
	if base != nil {
		roots = append(roots, base)
	}
	return &LayeredFS{roots: roots}
}

func (l *LayeredFS) route(name string) (root fs.FS, union bool, found bool) {
	if !fs.ValidPath(name) {
		return nil, false, false
	}
	if name == "." {
		return nil, true, true
	}
	if name == "profiles" || name == "components" {
		for _, candidate := range l.roots {
			if info, err := fs.Stat(candidate, name); err == nil && info.IsDir() {
				return nil, true, true
			}
		}
		return nil, false, false
	}
	parts := strings.Split(name, "/")
	if len(parts) >= 2 && (parts[0] == "profiles" || parts[0] == "components") {
		assetDir := path.Join(parts[0], parts[1])
		for _, candidate := range l.roots {
			if info, err := fs.Stat(candidate, assetDir); err == nil && info.IsDir() {
				return candidate, false, true
			}
		}
		return nil, false, false
	}
	for _, candidate := range l.roots {
		if _, err := fs.Stat(candidate, name); err == nil {
			return candidate, false, true
		}
	}
	return nil, false, false
}

func (l *LayeredFS) ReadDir(name string) ([]fs.DirEntry, error) {
	root, union, found := l.route(name)
	if !found {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	if !union {
		return fs.ReadDir(root, name)
	}
	byName := map[string]fs.DirEntry{}
	for _, candidate := range l.roots {
		entries, err := fs.ReadDir(candidate, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if _, exists := byName[entry.Name()]; !exists {
				byName[entry.Name()] = entry
			}
		}
	}
	entries := make([]fs.DirEntry, 0, len(byName))
	for _, entry := range byName {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})
	return entries, nil
}

func unionInfo(name string) fs.FileInfo {
	display := path.Base(name)
	if name == "." {
		display = "."
	}
	return syntheticInfo{name: display}
}

type syntheticInfo struct {
	name string
}

func (s syntheticInfo) Name() string       { return s.name }
func (s syntheticInfo) Size() int64        { return 0 }
func (s syntheticInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o755 }
func (s syntheticInfo) ModTime() time.Time { return time.Time{} }
func (s syntheticInfo) IsDir() bool        { return true }
func (s syntheticInfo) Sys() any           { return nil }

func (l *LayeredFS) Stat(name string) (fs.FileInfo, error) {
	root, union, found := l.route(name)
	if !found {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	if union {
		return unionInfo(name), nil
	}
	return fs.Stat(root, name)
}

func (l *LayeredFS) ReadFile(name string) ([]byte, error) {
	root, union, found := l.route(name)
	if !found {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	if union {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: errors.New("is a directory")}
	}
	if reader, ok := root.(fs.ReadFileFS); ok {
		return reader.ReadFile(name)
	}
	return fs.ReadFile(root, name)
}

func (l *LayeredFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	root, union, found := l.route(name)
	if !found {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if !union {
		return root.Open(name)
	}
	entries, err := l.ReadDir(name)
	if err != nil {
		return nil, err
	}
	return &unionDir{info: unionInfo(name), entries: entries, path: name}, nil
}

type unionDir struct {
	info    fs.FileInfo
	entries []fs.DirEntry
	path    string
	offset  int
}

func (d *unionDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *unionDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.path, Err: fmt.Errorf("is a directory")}
}
func (d *unionDir) Close() error { return nil }
func (d *unionDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if d.offset >= len(d.entries) {
		if n <= 0 {
			return []fs.DirEntry{}, nil
		}
		return nil, io.EOF
	}
	if n <= 0 {
		remaining := d.entries[d.offset:]
		d.offset = len(d.entries)
		return remaining, nil
	}
	end := d.offset + n
	if end > len(d.entries) {
		end = len(d.entries)
	}
	result := d.entries[d.offset:end]
	d.offset = end
	return result, nil
}
