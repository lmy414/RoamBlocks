//go:build windows && amd64

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
	"golang.org/x/sys/windows"
)

func sameLauncherFile(left, right string) bool {
	same, _ := withSameLauncherFile(left, right, nil)
	return same
}

func TestNativeShortcutOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Long Mixed Case Launcher")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "Mio.exe")
	other := filepath.Join(dir, "Different.exe")
	for _, p := range []string{target, other} {
		if err := os.WriteFile(p, []byte("same contents, different file identity"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "Mio.lnk")
	if err := shortcutLink(link, target, dir); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(link)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := readLink(bytes.NewReader(original))
	if err != nil || !sameLauncherFile(raw, target) {
		t.Fatalf("Shell Link 未指向同一文件（读取错误：%v）", err)
	}
	if err = shortcutLink(link, other, dir); err == nil {
		t.Fatal("覆盖已有快捷方式")
	}

	aliases := []struct{ name, path string }{
		{"case", strings.ToLower(filepath.VolumeName(target)) + strings.TrimPrefix(target, filepath.VolumeName(target))},
		{"separators", filepath.ToSlash(target)},
		{"extended", `\\?\` + target},
	}
	// A true distinct path is deterministic even when Windows disables 8.3 names.
	hard := filepath.Join(dir, "Alias.exe")
	if err = os.Link(target, hard); err != nil {
		t.Fatal(err)
	}
	aliases = append(aliases, struct{ name, path string }{"hard link", hard})
	pathPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	short := make([]uint16, 32768)
	if n, e := windows.GetShortPathName(pathPtr, &short[0], uint32(len(short))); e == nil && n > 0 && n < uint32(len(short)) {
		if name := windows.UTF16ToString(short); !strings.EqualFold(name, target) {
			aliases = append(aliases, struct{ name, path string }{"8.3", name})
		}
	}
	for _, a := range aliases {
		t.Run(a.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "Mio.lnk")
			if err := os.WriteFile(p, original, 0600); err != nil {
				t.Fatal(err)
			}
			if !sameLauncherFile(raw, a.path) {
				t.Fatal("等价路径未解析为同一个文件")
			}
			if err := removeOwnedLink(p, a.path); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("自有入口未移除: %v", err)
			}
		})
	}
	for _, wrong := range []string{other, filepath.Join(dir, "Missing.exe"), filepath.Base(target), target + ":stream", dir} {
		if sameLauncherFile(raw, wrong) {
			t.Fatal("将无关文件或不安全路径视为自有")
		}
		if err = removeOwnedLink(link, wrong); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(link); err != nil {
			t.Fatal("误删错误目标的入口", err)
		}
	}
	// Even a matching target and Mio marker cannot authorize an advertised,
	// argument-bearing or RunAs link. Patch only the inert fixture's flags.
	for name, flag := range map[string]uint32{"arguments": slHasArguments, "advertised": slHasDarwinID, "run as": slRunAsUser} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "Mio.lnk")
			data := bytes.Clone(original)
			binary.LittleEndian.PutUint32(data[20:], binary.LittleEndian.Uint32(data[20:])|flag)
			if err := os.WriteFile(p, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := readLink(bytes.NewReader(data)); !errors.Is(err, errLink) {
				t.Fatal("特殊链接未被拒绝")
			}
			if err := removeOwnedLink(p, target); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(data, after) {
				t.Fatal("误删或修改特殊链接", err)
			}
		})
	}
	t.Run("expandable local target", func(t *testing.T) {
		t.Setenv("MIO_SHORTCUT_FIXTURE_DIR", dir)
		p := filepath.Join(t.TempDir(), "Mio.lnk")
		if err := writeLink(p, `%MIO_SHORTCUT_FIXTURE_DIR%\Mio.exe`, dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if binary.LittleEndian.Uint32(data[20:])&slHasExpandableTarget == 0 {
			t.Fatal("Windows 未生成可展开的测试快捷方式")
		}
		if err = removeOwnedLink(p, target); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("未识别可展开的同一文件", err)
		}
	})
}

func TestTrimpathBundleAndKeyAgreement(t *testing.T) {
	dir := t.TempDir()
	pub, secret, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	marker := keyPrefix + base64.StdEncoding.EncodeToString(pub)
	stub := filepath.Join(dir, "stub.exe")
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-H=windowsgui -X main.releasePublicKey="+marker, "-o", stub, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build GUI stub: %v\n%s", err, out)
	}
	s, err := os.Open(stub)
	if err != nil {
		t.Fatal(err)
	}
	if err = verifyStub(s, marker); err != nil {
		t.Fatal(err)
	}
	mismatched, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = verifyStub(s, keyPrefix+base64.StdEncoding.EncodeToString(mismatched)); !errors.Is(err, errStub) {
		t.Fatal("错误的内置公钥未拦截")
	}
	s.Close()
	zpath := filepath.Join(dir, "update.zip")
	a, err := os.Create(zpath)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	z := zip.NewWriter(a)
	for _, p := range []string{"node/node.exe", "scripts/mio-desktop-launcher.mjs"} {
		w, e := z.Create(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, "synthetic fixture"); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	commit := "0000000000000000000000000000000000000000"
	r, err := desktopupdate.SignArchive(t.Context(), a, "1.0.0", commit, "合成说明", secret)
	if err != nil {
		t.Fatal(err)
	}
	man := filepath.Join(dir, "latest.json")
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(man, data, 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "Mio-Setup.exe")
	if err = buildBundle(stub, man, zpath, out, marker, pub); err != nil {
		t.Fatal(err)
	}
	b, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	pkg, err := readBundle(b, pub)
	if err != nil || pkg == nil || pkg.release != r {
		t.Fatalf("read installed bundle: %v", err)
	}
	if err = desktopupdate.VerifyArchive(context.Background(), pkg.zip, pkg.release, pub); err != nil {
		t.Fatal(err)
	}
	if _, err = readBundle(b, mismatched); !errors.Is(err, desktopupdate.ErrSignature) {
		t.Fatalf("错误的签名公钥未拦截：%v", err)
	}
	if _, err = a.WriteAt([]byte{0}, 0); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.exe")
	if err = buildBundle(stub, man, zpath, bad, marker, pub); !errors.Is(err, desktopupdate.ErrArchive) {
		t.Fatalf("篡改 ZIP 打包：%v", err)
	}
	if _, err = os.Stat(bad); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("校验失败留下构建产物：%v", err)
	}
}
