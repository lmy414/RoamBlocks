package desktopupdate

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxEntries    = 50_000
	maxFile       = 256 << 20
	maxUnpacked   = 2 << 30
	inventoryName = ".mio-version.json"
)

var requiredFiles = []string{"node/node.exe", "scripts/mio-desktop-launcher.mjs"}

// The payload layout is owned by the builder. Keep filenames portable and
// avoid drive syntax, streams, device names and DOS short-name aliases.
func safeName(name string) bool {
	if len(name) == 0 || len(name) > 512 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if len(part) == 0 || len(part) > 128 || part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part || strings.EqualFold(part, inventoryName) {
			return false
		}
		for _, c := range part {
			if c < 32 || c > 126 || strings.ContainsRune(`<>:"\|?*~`, c) {
				return false
			}
		}
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		base = strings.TrimRight(base, " ")
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return false
		}
		if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
			return false
		}
	}
	return true
}

func archiveEntries(a io.ReaderAt, size int64) ([]*zip.File, error) {
	z, err := zip.NewReader(a, size)
	if err != nil || len(z.File) == 0 || len(z.File) > maxEntries {
		return nil, ErrArchive
	}
	type seenPath struct {
		name                string
		directory, explicit bool
	}
	seen := make(map[string]seenPath, len(z.File))
	var total uint64
	for _, f := range z.File {
		dir := strings.HasSuffix(f.Name, "/")
		name := strings.TrimSuffix(f.Name, "/")
		if !safeName(name) || f.NonUTF8 || f.Flags&1 != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) {
			return nil, ErrArchive
		}
		mode := f.Mode()
		if dir {
			if mode.Type() != fs.ModeDir || f.UncompressedSize64 != 0 {
				return nil, ErrArchive
			}
		} else {
			if !mode.IsRegular() || f.UncompressedSize64 > maxFile || f.CompressedSize64 > uint64(size) {
				return nil, ErrArchive
			}
			total += f.UncompressedSize64
			if total > maxUnpacked {
				return nil, ErrArchive
			}
		}
		explicit := true
		for n, d := name, dir; n != "."; n, d = path.Dir(n), true {
			k := strings.ToUpper(n)
			prior, ok := seen[k]
			if ok && (prior.name != n || prior.directory != d || (explicit && prior.explicit)) {
				return nil, ErrArchive
			}
			seen[k] = seenPath{n, d, explicit || prior.explicit}
			explicit = false
			if len(seen) > maxEntries {
				return nil, ErrArchive
			}
		}
	}
	for _, file := range requiredFiles {
		if e := seen[strings.ToUpper(file)]; e.name != file || e.directory {
			return nil, ErrArchive
		}
	}
	return z.File, nil
}

type installedFile struct {
	Name string `json:"name"`
	SHA  string `json:"sha256"`
	Size int64  `json:"size"`
}

type inventory struct {
	Release Release         `json:"release"`
	Files   []installedFile `json:"files"`
}

// Extract only from the privately copied and verified archive. Recheck zip
// sizes while reading to honor the limits even if zipped metadata lies.
func extract(ctx context.Context, a io.ReaderAt, size int64, dest string) ([]installedFile, error) {
	entries, err := archiveEntries(a, size)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files := make([]installedFile, 0, len(entries))
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		name := filepath.FromSlash(strings.TrimSuffix(entry.Name, "/"))
		if entry.FileInfo().IsDir() {
			if err = root.MkdirAll(name, 0700); err != nil {
				return nil, err
			}
			continue
		}
		if err = root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return nil, err
		}
		item, e := extractFile(ctx, root, entry, name)
		if e != nil {
			return nil, e
		}
		files = append(files, item)
	}
	return files, nil
}

func extractFile(ctx context.Context, root *os.Root, entry *zip.File, name string) (installedFile, error) {
	var item installedFile
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return item, err
	}
	h := sha256.New()
	err = copyEntry(ctx, io.MultiWriter(out, h), entry)
	closeErr := out.Close()
	if err != nil {
		return item, err
	}
	if closeErr != nil {
		return item, closeErr
	}
	return installedFile{entry.Name, hex.EncodeToString(h.Sum(nil)), int64(entry.UncompressedSize64)}, nil
}
