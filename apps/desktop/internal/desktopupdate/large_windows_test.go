//go:build windows && amd64

package desktopupdate

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type zeroPayload struct{}

func (zeroPayload) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// Run explicitly with ample temporary space. Ordinary CI uses small fixtures.
func TestLargeWindowsPackage(t *testing.T) {
	if os.Getenv("MIO_TEST_LARGE_WINDOWS_PACKAGE") != "1" {
		t.Skip("set MIO_TEST_LARGE_WINDOWS_PACKAGE=1 to write a 450 MiB fixture")
	}
	x := newTestInstallation(t)
	f, err := os.Create(filepath.Join(t.TempDir(), ArchiveName))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	const mib = 1 << 20
	files := []struct {
		name   string
		method uint16
		n      int64
	}{{"node/node.exe", zip.Store, 85 * mib}, {"scripts/mio-desktop-launcher.mjs", zip.Store, 16}, {"bin/part.dat", zip.Store, 85 * mib}, {"services/mio/part1.dat", zip.Deflate, 140 * mib}, {"services/mio/part2.dat", zip.Deflate, 140 * mib}}
	for _, file := range files {
		w, e := z.CreateHeader(&zip.FileHeader{Name: file.name, Method: file.method})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.CopyN(w, zeroPayload{}, file.n); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := SignArchive(t.Context(), f, "1.1.0", fixtureCommit, "synthetic package", x.secret)
	if err != nil {
		t.Fatal(err)
	}
	if r.Size < 160*mib {
		t.Fatalf("want a release-size ZIP, got %d bytes", r.Size)
	}
	v, err := x.m.stage(t.Context(), f, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = x.m.verifyVersion(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	inv, err := x.m.inventory(v)
	if err != nil {
		t.Fatal(err)
	}
	var size int64
	for _, file := range inv.Files {
		size += file.Size
	}
	if size != 450*mib+16 {
		t.Fatalf("unexpected extracted size: %d", size)
	}
}

func TestStateReaderDoesNotBlockReplacement(t *testing.T) {
	x := newTestInstallation(t)
	path := filepath.Join(x.root, stateName)
	before, err := openSharedRead(path)
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
	old, err := io.ReadAll(before)
	if err != nil {
		t.Fatal(err)
	}
	if err = x.m.mutate(func(s *installState) error { s.Failed = "1.1.0"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = before.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	again, err := io.ReadAll(before)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(old, again) {
		t.Fatal("existing reader saw a half-written state")
	}
	current, err := x.m.state()
	if err != nil || current.Failed != "1.1.0" {
		t.Fatalf("new reader did not see new state: %v", err)
	}
}
