//go:build windows && amd64

package main

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

func TestNativeShortcutOwnership(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Mio.exe")
	if err := os.WriteFile(target, []byte("synthetic target"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "Mio.lnk")
	if err := shortcutLink(link, target, dir); err != nil {
		t.Fatal(err)
	}
	read, err := readLink(link)
	if err != nil || read != target {
		t.Fatalf("读取本机 Shell Link 失败: %v", err)
	}
	if err = shortcutLink(link, filepath.Join(dir, "Different.exe"), dir); err == nil {
		t.Fatal("覆盖已有快捷方式")
	}
	if err = removeOwnedLink(link, filepath.Join(dir, "Different.exe")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(link); err != nil {
		t.Fatal(err)
	}
	if err = removeOwnedLink(link, target); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(link); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("自有入口未移除: %v", err)
	}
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
