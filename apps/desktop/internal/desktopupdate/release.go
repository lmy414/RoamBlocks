// Package desktopupdate implements Mio's signed, local Windows release channel.
package desktopupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	Target       = "windows-amd64"
	ManifestName = "latest.json"
	ArchiveName  = "update.zip"
	MaxManifest  = 1 << 20
	MaxNotes     = 64 << 10
	MaxArchive   = 1 << 30
)

var (
	ErrNotInstalled = errors.New("当前未通过 Mio 安装入口启动")
	ErrBusy         = errors.New("Mio 正在运行或处理另一个版本操作")
	ErrRelease      = errors.New("Mio 稳定版清单无效")
	ErrSignature    = errors.New("Mio 安装包签名无效")
	ErrArchive      = errors.New("Mio 安装包内容不符合要求")
	ErrStale        = errors.New("Mio 版本状态已变化，请重新检查")
	ErrInstall      = errors.New("Mio 安装记录不可用")
	versionPattern  = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
	commitPattern   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digestPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Release contains the signed display and package metadata. There is no URL:
// every release uses the same two filenames under the recorded local source.
type Release struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	SHA256    string `json:"sha256"`
	Notes     string `json:"notes"`
	Target    string `json:"target"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
}

func (r Release) valid() bool {
	return versionPattern.MatchString(r.Version) && commitPattern.MatchString(r.Commit) && digestPattern.MatchString(r.SHA256) && r.Target == Target && r.Size > 0 && r.Size <= MaxArchive && len(r.Notes) <= MaxNotes && utf8.ValidString(r.Notes) && !strings.ContainsRune(r.Notes, 0)
}

func (r Release) statement() []byte {
	r.Signature = ""
	b, _ := json.Marshal(r)
	return append([]byte("Mio Windows stable release v1\n"), b...)
}

func versionParts(v string) (out [3]int) {
	for i, p := range strings.Split(v, ".") {
		out[i], _ = strconv.Atoi(p)
	}
	return
}

func newer(v, floor string) bool {
	if floor == "" {
		return true
	}
	a, b := versionParts(v), versionParts(floor)
	return slices.Compare(a[:], b[:]) > 0
}

func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize || base64.StdEncoding.EncodeToString(b) != s {
		return nil, ErrSignature
	}
	return ed25519.PublicKey(b), nil
}

func VerifyRelease(r Release, key ed25519.PublicKey) error {
	if !r.valid() {
		return ErrRelease
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(r.Signature)
	if err != nil || len(key) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize || base64.StdEncoding.EncodeToString(sig) != r.Signature || !ed25519.Verify(key, r.statement(), sig) {
		return ErrSignature
	}
	return nil
}

// ReadRelease requires each known field exactly once and rejects trailing data.
func ReadRelease(in io.Reader, key ed25519.PublicKey) (Release, error) {
	var r Release
	b, err := io.ReadAll(io.LimitReader(in, MaxManifest+1))
	if err != nil || len(b) > MaxManifest || !utf8.Valid(b) {
		return r, ErrRelease
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return r, ErrRelease
	}
	fields := map[string]any{"version": &r.Version, "commit": &r.Commit, "sha256": &r.SHA256, "notes": &r.Notes, "target": &r.Target, "size": &r.Size, "signature": &r.Signature}
	for d.More() {
		k, e := d.Token()
		if e != nil {
			return r, ErrRelease
		}
		name, ok := k.(string)
		dst := fields[name]
		if !ok || dst == nil {
			return r, ErrRelease
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, dst) != nil {
			return r, ErrRelease
		}
		delete(fields, name)
	}
	if t, e := d.Token(); e != nil || t != json.Delim('}') || len(fields) != 0 {
		return r, ErrRelease
	}
	if _, e := d.Token(); e != io.EOF {
		return r, ErrRelease
	}
	return r, VerifyRelease(r, key)
}

// SignArchive is a build-time operation. It does not publish or install.
func SignArchive(ctx context.Context, f *os.File, version, commit, notes string, key ed25519.PrivateKey) (Release, error) {
	var r Release
	if len(key) != ed25519.PrivateKeySize {
		return r, ErrSignature
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxArchive {
		return r, ErrArchive
	}
	r = Release{Version: version, Commit: commit, Notes: notes, Target: Target, Size: info.Size()}
	if err := verifyContents(ctx, f, r.Size); err != nil {
		return r, err
	}
	r.SHA256, err = archiveDigest(ctx, f, r.Size)
	if err != nil {
		return r, err
	}
	if !r.valid() {
		return r, ErrRelease
	}
	r.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, r.statement()))
	return r, nil
}

func VerifyArchive(ctx context.Context, a io.ReaderAt, r Release, key ed25519.PublicKey) error {
	if err := verifyDigest(ctx, a, r, key); err != nil {
		return err
	}
	return verifyContents(ctx, a, r.Size)
}

func verifyDigest(ctx context.Context, a io.ReaderAt, r Release, key ed25519.PublicKey) error {
	if err := VerifyRelease(r, key); err != nil {
		return err
	}
	digest, err := archiveDigest(ctx, a, r.Size)
	if err != nil {
		return err
	}
	if digest != r.SHA256 {
		return ErrArchive
	}
	return nil
}

func verifyContents(ctx context.Context, a io.ReaderAt, size int64) error {
	files, err := archiveEntries(a, size)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if err = copyEntry(ctx, io.Discard, f); err != nil {
			return err
		}
	}
	return nil
}

func copyEntry(ctx context.Context, out io.Writer, entry *zip.File) error {
	in, err := entry.Open()
	if err != nil {
		return ErrArchive
	}
	defer in.Close()
	size := int64(entry.UncompressedSize64)
	n, err := io.Copy(out, contextReader{ctx, io.LimitReader(in, size+1)})
	if err != nil {
		return err
	}
	if n != size {
		return ErrArchive
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

func archiveDigest(ctx context.Context, a io.ReaderAt, size int64) (string, error) {
	h := sha256.New()
	n, err := io.Copy(h, contextReader{ctx, io.NewSectionReader(a, 0, size+1)})
	if err != nil {
		return "", err
	}
	if n != size {
		return "", ErrArchive
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
