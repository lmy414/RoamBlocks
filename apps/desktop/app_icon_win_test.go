//go:build windows

package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func TestMioDesktopPEIconResources(t *testing.T) {
	exePath := filepath.Join(t.TempDir(), "mio-desktop.exe")
	cmd := exec.Command("go", "build", "-ldflags=-H=windowsgui", "-o", exePath, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	f, err := pe.Open(exePath)
	if err != nil {
		t.Fatalf("pe.Open(%s): %v", exePath, err)
	}
	defer f.Close()

	rsrc := f.Section(".rsrc")
	if rsrc == nil {
		t.Fatal("built executable has no .rsrc section")
	}
	raw, err := rsrc.Data()
	if err != nil {
		t.Fatalf("read .rsrc section: %v", err)
	}

	icoRaw, err := os.ReadFile("assets/mio-app-icon.ico")
	if err != nil {
		t.Fatal(err)
	}
	wantGroup, wantImages, err := splitICOResources(icoRaw)
	if err != nil {
		t.Fatal(err)
	}

	// 解析 PE 资源目录：type -> id -> data。
	resources := parsePEResources(t, raw, rsrc.VirtualAddress)
	const (
		rtIcon      = 3
		rtGroupIcon = 14
		rtVersion   = 16
		rtManifest  = 24
	)

	gotGroup, ok := resources[rtGroupIcon][1]
	if !ok {
		t.Fatal("missing RT_GROUP_ICON id 1 in PE .rsrc")
	}
	if !bytes.Equal(gotGroup, wantGroup) {
		t.Fatal("PE RT_GROUP_ICON(1) does not match mio-app-icon.ico directory")
	}

	for id, wantImg := range wantImages {
		gotImg, ok := resources[rtIcon][id]
		if !ok {
			t.Fatalf("missing RT_ICON id %d in PE .rsrc", id)
		}
		if !bytes.Equal(gotImg, wantImg) {
			t.Fatalf("PE RT_ICON(%d) does not match mio-app-icon.ico image", id)
		}
	}
	if _, ok := resources[rtManifest][1]; !ok {
		t.Fatal("missing RT_MANIFEST id 1 in PE .rsrc")
	}
	if _, ok := resources[rtVersion][1]; !ok {
		t.Fatal("missing RT_VERSION id 1 in PE .rsrc")
	}

	// 用 Win32 API 真实加载已构建 EXE 的资源模块并验证 LoadIconW(1) 与多尺寸 LoadImageW(1)。
	k32 := syscall.NewLazyDLL("kernel32.dll")
	u32 := syscall.NewLazyDLL("user32.dll")
	loadLibraryExW := k32.NewProc("LoadLibraryExW")
	freeLibrary := k32.NewProc("FreeLibrary")
	loadIconW := u32.NewProc("LoadIconW")
	loadImageW := u32.NewProc("LoadImageW")
	destroyIcon := u32.NewProc("DestroyIcon")

	const loadLibraryAsDatafile = 0x00000002
	exeU16, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		t.Fatal(err)
	}
	hMod, _, callErr := loadLibraryExW.Call(uintptr(unsafe.Pointer(exeU16)), 0, loadLibraryAsDatafile)
	if hMod == 0 {
		t.Fatalf("LoadLibraryExW(%s) failed: %v", exePath, callErr)
	}
	defer freeLibrary.Call(hMod)

	hIcon, _, callErr := loadIconW.Call(hMod, 1)
	if hIcon == 0 {
		t.Fatalf("LoadIconW(hMod, 1) failed (registerClasses would lose taskbar/window icon): %v", callErr)
	}

	const imageIcon = 1
	for _, sz := range []int{16, 24, 32, 48, 256} {
		hImg, _, callErr := loadImageW.Call(hMod, 1, imageIcon, uintptr(sz), uintptr(sz), 0)
		if hImg == 0 {
			t.Fatalf("LoadImageW(hMod, 1, %dx%d) failed: %v", sz, sz, callErr)
		}
		destroyIcon.Call(hImg)
	}
}

func parsePEResources(t *testing.T, rsrc []byte, rsrcRVA uint32) map[uint16]map[uint16][]byte {
	t.Helper()
	le := binary.LittleEndian
	out := map[uint16]map[uint16][]byte{}

	readDir := func(off uint32) [][2]uint32 {
		named := int(le.Uint16(rsrc[off+12:]))
		idCount := int(le.Uint16(rsrc[off+14:]))
		total := named + idCount
		entries := make([][2]uint32, total)
		for i := range total {
			base := int(off) + 16 + 8*i
			entries[i] = [2]uint32{le.Uint32(rsrc[base:]), le.Uint32(rsrc[base+4:])}
		}
		return entries
	}

	for _, tEntry := range readDir(0) {
		if tEntry[0]&0x80000000 != 0 || tEntry[1]&0x80000000 == 0 {
			continue
		}
		resType := uint16(tEntry[0])
		out[resType] = map[uint16][]byte{}
		for _, idEntry := range readDir(tEntry[1] & 0x7fffffff) {
			if idEntry[0]&0x80000000 != 0 || idEntry[1]&0x80000000 == 0 {
				continue
			}
			resID := uint16(idEntry[0])
			for _, langEntry := range readDir(idEntry[1] & 0x7fffffff) {
				if langEntry[1]&0x80000000 != 0 {
					continue
				}
				dataEntryOff := langEntry[1]
				dataRVA := le.Uint32(rsrc[dataEntryOff:])
				dataSize := le.Uint32(rsrc[dataEntryOff+4:])
				if dataRVA < rsrcRVA {
					t.Fatalf("resource (%d,%d) RVA %#x < .rsrc RVA %#x", resType, resID, dataRVA, rsrcRVA)
				}
				off := dataRVA - rsrcRVA
				out[resType][resID] = rsrc[off : off+dataSize]
			}
		}
	}
	return out
}
