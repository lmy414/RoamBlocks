package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

//go:generate go run gen_icon.go

var mioExpectedIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

func splitTestICOResources(src []byte) ([]byte, map[uint16][]byte, error) {
	le := binary.LittleEndian
	if len(src) < 6 || le.Uint16(src) != 0 || le.Uint16(src[2:]) != 1 {
		return nil, nil, fmt.Errorf("invalid ICO header")
	}
	count := int(le.Uint16(src[4:]))
	end := 6 + 16*count
	if count == 0 || end > len(src) {
		return nil, nil, fmt.Errorf("invalid ICO directory")
	}
	group := make([]byte, 6, 6+14*count)
	copy(group, src[:6])
	images := make(map[uint16][]byte, count)
	for i := range count {
		entry := src[6+16*i:]
		size := int64(le.Uint32(entry[8:]))
		off := int64(le.Uint32(entry[12:]))
		if size == 0 || off < int64(end) || off+size > int64(len(src)) {
			return nil, nil, fmt.Errorf("invalid ICO image %d offset or size", i+1)
		}
		id := uint16(i + 1)
		images[id] = src[off : off+size]
		group = append(group, entry[:12]...)
		group = le.AppendUint16(group, id)
	}
	return group, images, nil
}

func TestMioAppIconAssetsMatchSource(t *testing.T) {
	tmpDir := t.TempDir()
	cmd := exec.Command("go", "run", "gen_icon.go", "-dir", tmpDir, "-preview", "")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go run gen_icon.go failed: %v\n%s", err, out)
	}

	for _, rel := range []string{
		filepath.Join("assets", "mio-app-icon.png"),
		filepath.Join("assets", "mio-app-icon.ico"),
		"rsrc_windows_amd64.syso",
		"rsrc_windows_arm64.syso",
	} {
		want, err := os.ReadFile(filepath.Join(tmpDir, rel))
		if err != nil {
			t.Fatalf("read generated %s: %v", rel, err)
		}
		got, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read committed %s: %v", rel, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s does not match deterministic generator output (run `go generate .`)", rel)
		}
	}

	gotICO, err := os.ReadFile(filepath.Join("assets", "mio-app-icon.ico"))
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	count := int(le.Uint16(gotICO[4:6]))
	if count != len(mioExpectedIconSizes) {
		t.Fatalf("ICO image count = %d, want %d", count, len(mioExpectedIconSizes))
	}
	_, split, err := splitTestICOResources(gotICO)
	if err != nil {
		t.Fatal(err)
	}
	for i, sz := range mioExpectedIconSizes {
		decoded, err := png.Decode(bytes.NewReader(split[uint16(i+1)]))
		if err != nil {
			t.Fatalf("decode ICO size %d: %v", sz, err)
		}
		if decoded.Bounds().Dx() != sz || decoded.Bounds().Dy() != sz {
			t.Fatalf("ICO entry %d size = %dx%d, want %dx%d", i+1, decoded.Bounds().Dx(), decoded.Bounds().Dy(), sz, sz)
		}
		for _, pt := range [][2]int{{0, 0}, {sz - 1, 0}, {0, sz - 1}, {sz - 1, sz - 1}} {
			_, _, _, a := decoded.At(pt[0], pt[1]).RGBA()
			if a != 0 {
				t.Errorf("size %d corner (%d,%d) alpha = %d, want 0 (transparent edge)", sz, pt[0], pt[1], a)
			}
		}
		_, _, _, ca := decoded.At(sz/2, sz/2).RGBA()
		if ca != 0xffff {
			t.Errorf("size %d center alpha = %d, want 65535", sz, ca)
		}
	}
}
