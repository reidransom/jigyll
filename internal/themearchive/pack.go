package themearchive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PackOptions configures hosted theme packaging.
type PackOptions struct {
	Source      string
	Destination string
	LocalAssets []string
	Checksums   string
	Limits      Limits
}

// PackResult reports the hosted assets and release checksums written by Pack.
type PackResult struct {
	HostedAssets []string
	Checksums    map[string]string
}

type themeManifest struct {
	Assets []string `json:"assets"`
}

// Pack builds a deterministic hosted theme directory containing theme.tar.gz
// and sibling hosted assets. Destination must not exist.
func Pack(opts PackOptions) (result PackResult, err error) {
	if opts.Source == "" {
		return PackResult{}, fmt.Errorf("theme source directory is required")
	}
	if opts.Destination == "" {
		return PackResult{}, fmt.Errorf("theme destination directory is required")
	}
	limits := effectiveLimits(opts.Limits)

	absSource, err := filepath.Abs(opts.Source)
	if err != nil {
		return PackResult{}, fmt.Errorf("resolve source: %w", err)
	}
	srcInfo, err := os.Lstat(absSource)
	if err != nil {
		return PackResult{}, fmt.Errorf("stat source: %w", err)
	}
	if !srcInfo.IsDir() {
		return PackResult{}, fmt.Errorf("theme source %q must be a directory", opts.Source)
	}

	absDest, err := filepath.Abs(opts.Destination)
	if err != nil {
		return PackResult{}, fmt.Errorf("resolve destination: %w", err)
	}
	if _, err := os.Lstat(absDest); err == nil {
		return PackResult{}, fmt.Errorf("destination %q already exists", opts.Destination)
	} else if !os.IsNotExist(err) {
		return PackResult{}, fmt.Errorf("stat destination: %w", err)
	}

	var absChecksums string
	if opts.Checksums != "" {
		absChecksums, err = filepath.Abs(opts.Checksums)
		if err != nil {
			return PackResult{}, fmt.Errorf("resolve checksums path: %w", err)
		}
		if pathWithin(absChecksums, absDest) {
			return PackResult{}, fmt.Errorf("checksums file %q must stay outside destination directory", opts.Checksums)
		}
	}

	localSet, err := parseLocalAssets(opts.LocalAssets)
	if err != nil {
		return PackResult{}, err
	}

	files, err := collectThemeFiles(absSource, limits)
	if err != nil {
		return PackResult{}, err
	}
	if _, ok := files["_layouts/default.html"]; !ok {
		return PackResult{}, fmt.Errorf("theme is missing _layouts/default.html")
	}
	for local := range localSet {
		if _, ok := files[local]; !ok {
			return PackResult{}, fmt.Errorf("missing local asset %q", local)
		}
	}

	hostedNames := make([]string, 0)
	archiveFiles := make(map[string][]byte)
	var archiveTotal int64
	for name, data := range files {
		if strings.HasPrefix(name, "assets/") && !localSet[name] {
			hostedNames = append(hostedNames, name)
			continue
		}
		archiveFiles[name] = data
		archiveTotal += int64(len(data))
	}
	sort.Strings(hostedNames)

	manifestBytes, err := json.MarshalIndent(themeManifest{Assets: hostedNames}, "", "  ")
	if err != nil {
		return PackResult{}, fmt.Errorf("marshal theme.json: %w", err)
	}
	if int64(len(manifestBytes)) > limits.FileBytes {
		return PackResult{}, fmt.Errorf("theme.json exceeds %d bytes", limits.FileBytes)
	}
	archiveFiles["theme.json"] = manifestBytes
	archiveTotal += int64(len(manifestBytes))

	if int64(len(archiveFiles)) > limits.Entries {
		return PackResult{}, fmt.Errorf("archive exceeds %d entries", limits.Entries)
	}
	if archiveTotal > limits.ExtractedBytes {
		return PackResult{}, fmt.Errorf("archive exceeds %d extracted bytes", limits.ExtractedBytes)
	}

	if err := os.MkdirAll(filepath.Dir(absDest), 0o755); err != nil {
		return PackResult{}, fmt.Errorf("create destination parent: %w", err)
	}
	stageDir, err := os.MkdirTemp(filepath.Dir(absDest), ".jigyll-theme-pack-*")
	if err != nil {
		return PackResult{}, fmt.Errorf("create staging directory: %w", err)
	}
	defer func() {
		if stageDir != "" {
			_ = os.RemoveAll(stageDir)
		}
	}()

	checksums := make(map[string]string, len(hostedNames)+1)
	for _, name := range hostedNames {
		data := files[name]
		target := filepath.Join(stageDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return PackResult{}, fmt.Errorf("create hosted asset directory %q: %w", name, err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return PackResult{}, fmt.Errorf("write hosted asset %q: %w", name, err)
		}
		checksums[name] = sha256Hex(data)
	}

	archiveBytes, err := buildDeterministicArchive(archiveFiles)
	if err != nil {
		return PackResult{}, err
	}
	if int64(len(archiveBytes)) > limits.CompressedBytes {
		return PackResult{}, fmt.Errorf("compressed archive exceeds %d bytes", limits.CompressedBytes)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "theme.tar.gz"), archiveBytes, 0o644); err != nil {
		return PackResult{}, fmt.Errorf("write theme.tar.gz: %w", err)
	}
	checksums["theme.tar.gz"] = sha256Hex(archiveBytes)

	if err := os.Rename(stageDir, absDest); err != nil {
		return PackResult{}, fmt.Errorf("publish staged destination: %w", err)
	}
	stageDir = ""

	if absChecksums != "" {
		if err := writeChecksumsFile(absChecksums, checksums); err != nil {
			return PackResult{}, err
		}
	}

	return PackResult{
		HostedAssets: hostedNames,
		Checksums:    checksums,
	}, nil
}

func effectiveLimits(limits Limits) Limits {
	defaults := DefaultLimits()
	if limits.CompressedBytes <= 0 {
		limits.CompressedBytes = defaults.CompressedBytes
	}
	if limits.ExtractedBytes <= 0 {
		limits.ExtractedBytes = defaults.ExtractedBytes
	}
	if limits.FileBytes <= 0 {
		limits.FileBytes = defaults.FileBytes
	}
	if limits.Entries <= 0 {
		limits.Entries = defaults.Entries
	}
	return limits
}

func parseLocalAssets(items []string) (map[string]bool, error) {
	local := make(map[string]bool, len(items))
	for _, raw := range items {
		name, err := validatePackPath(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid local asset %q: %w", raw, err)
		}
		if !strings.HasPrefix(name, "assets/") {
			return nil, fmt.Errorf("local asset %q must stay under assets/", raw)
		}
		if local[name] {
			return nil, fmt.Errorf("duplicate local asset %q", name)
		}
		local[name] = true
	}
	return local, nil
}

func collectThemeFiles(root string, limits Limits) (map[string][]byte, error) {
	files := make(map[string][]byte)
	var walk func(relDir string) error
	walk = func(relDir string) error {
		absDir := root
		if relDir != "" {
			absDir = filepath.Join(root, filepath.FromSlash(relDir))
		}
		entries, err := os.ReadDir(absDir)
		if err != nil {
			return fmt.Errorf("read directory %q: %w", relDir, err)
		}
		for _, entry := range entries {
			entryName := entry.Name()
			rel := entryName
			if relDir != "" {
				rel = relDir + "/" + entryName
			}
			absPath := filepath.Join(absDir, entryName)
			info, err := os.Lstat(absPath)
			if err != nil {
				return fmt.Errorf("stat %q: %w", rel, err)
			}
			mode := info.Mode()
			if mode&os.ModeSymlink != 0 {
				return fmt.Errorf("unexpected symlink %q", rel)
			}
			clean, err := validatePackPath(rel)
			if err != nil {
				return err
			}
			if mode.IsDir() {
				if err := walk(clean); err != nil {
					return err
				}
				continue
			}
			if !mode.IsRegular() {
				return fmt.Errorf("unexpected non-regular file %q", rel)
			}
			if clean == "theme.json" || clean == "theme.tar.gz" {
				return fmt.Errorf("reserved package path %q must not exist in source", clean)
			}
			if info.Size() > limits.FileBytes {
				return fmt.Errorf("file %q exceeds %d bytes", clean, limits.FileBytes)
			}
			if _, exists := files[clean]; exists {
				return fmt.Errorf("duplicate destination path %q", clean)
			}
			data, err := readRegularFile(absPath, limits.FileBytes)
			if err != nil {
				return fmt.Errorf("read %q: %w", clean, err)
			}
			files[clean] = data
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	return files, nil
}

func readRegularFile(filePath string, limit int64) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("exceeds %d bytes", limit)
	}
	return data, nil
}

func validatePackPath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\?#%\x00\r\n") || path.IsAbs(name) {
		return "", fmt.Errorf("unsafe path %q", name)
	}
	if !fs.ValidPath(name) {
		return "", fmt.Errorf("unsafe path %q", name)
	}
	for _, component := range strings.Split(name, "/") {
		if component == "" || component == "." || component == ".." ||
			strings.HasPrefix(component, ".") || isWindowsDrive(component) {
			return "", fmt.Errorf("unsafe or hidden path %q", name)
		}
		decoded, err := url.PathUnescape(component)
		if err != nil || decoded != component {
			return "", fmt.Errorf("unsafe path %q", name)
		}
	}
	return validArchivePath(name)
}

func buildDeterministicArchive(files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return nil, fmt.Errorf("create gzip writer: %w", err)
	}
	gz.ModTime = time.Unix(0, 0).UTC()
	gz.OS = 255
	tw := tar.NewWriter(gz)
	zeroTime := time.Unix(0, 0).UTC()
	for _, name := range names {
		data := files[name]
		header := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     "theme/" + name,
			Size:     int64(len(data)),
			Mode:     0o644,
			ModTime:  zeroTime,
			Uid:      0,
			Gid:      0,
			Uname:    "",
			Gname:    "",
		}
		if err := tw.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("write tar header %q: %w", name, err)
		}
		if _, err := tw.Write(data); err != nil {
			return nil, fmt.Errorf("write tar entry %q: %w", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("close tar archive: %w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("close gzip stream: %w", err)
	}
	return buf.Bytes(), nil
}

func writeChecksumsFile(dest string, checksums map[string]string) error {
	keys := make([]string, 0, len(checksums))
	for name := range checksums {
		keys = append(keys, name)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	for _, name := range keys {
		fmt.Fprintf(&buf, "%s  %s\n", checksums[name], name)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create checksums parent: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".jigyll-checksums-*")
	if err != nil {
		return fmt.Errorf("create temp checksums file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write checksums: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod checksums: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close checksums: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return fmt.Errorf("publish checksums: %w", err)
	}
	tmpPath = ""
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func pathWithin(candidate, dir string) bool {
	rel, err := filepath.Rel(dir, candidate)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
