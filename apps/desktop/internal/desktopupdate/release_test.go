package desktopupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureCommit = "0000000000000000000000000000000000000000"

type archiveFixture struct {
	name, body string
	mode       os.FileMode
}

func fixtureArchive(t *testing.T, version string, extra ...archiveFixture) *os.File {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), ArchiveName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	z := zip.NewWriter(f)
	list := append([]archiveFixture{{requiredFiles[0], "node fixture " + version, 0}, {requiredFiles[1], "mjs fixture " + version, 0}}, extra...)
	for _, item := range list {
		h := &zip.FileHeader{Name: item.name, Method: zip.Deflate}
		h.SetMode(item.mode | 0600)
		w, e := z.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(item.body)); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return f
}

func fixtureKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func fixtureRelease(t *testing.T, version string, secret ed25519.PrivateKey) (Release, *os.File) {
	t.Helper()
	f := fixtureArchive(t, version)
	r, err := SignArchive(t.Context(), f, version, fixtureCommit, "合成版本说明", secret)
	if err != nil {
		t.Fatal(err)
	}
	return r, f
}

func TestSignedStableRelease(t *testing.T) {
	pub, secret := fixtureKey(t)
	r, f := fixtureRelease(t, "1.10.0", secret)
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadRelease(bytes.NewReader(b), pub)
	if err != nil || got != r || !newer("1.10.0", "1.9.9") {
		t.Fatalf("release round trip: %v", err)
	}
	if err = VerifyArchive(t.Context(), f, r, pub); err != nil {
		t.Fatal(err)
	}
	for _, modify := range []func(*Release){
		func(r *Release) { r.Version = "1.10.1" }, func(r *Release) { r.Commit = strings.Repeat("a", 40) }, func(r *Release) { r.SHA256 = strings.Repeat("a", 64) },
		func(r *Release) { r.Notes += "edits" }, func(r *Release) { r.Size++ }, func(r *Release) { r.Signature = "invalid" },
	} {
		copy := r
		modify(&copy)
		if err = VerifyRelease(copy, pub); !errors.Is(err, ErrSignature) {
			t.Fatalf("signed field edit accepted: %v", err)
		}
	}
	for _, version := range []string{"v1.2.3", "1.2.3-beta.1", "1.2.3+dev", "1.02.3", "1.2", "1000000000.1.2"} {
		if _, err = SignArchive(t.Context(), f, version, fixtureCommit, "", secret); !errors.Is(err, ErrRelease) {
			t.Fatalf("nonstable version accepted %q: %v", version, err)
		}
	}
	invalid := []string{`{"version":"1.10.0",` + string(b[1:]), string(b) + ` {}`, strings.Replace(string(b), `"size":`, `"other":`, 1), strings.Replace(string(b), `"notes":"合成版本说明"`, `"notes":null`, 1)}
	for _, m := range invalid {
		if _, err = ReadRelease(strings.NewReader(m), pub); !errors.Is(err, ErrRelease) {
			t.Fatalf("nonstrict JSON accepted: %v", err)
		}
	}
	if _, err = f.WriteAt([]byte{0}, 0); err != nil {
		t.Fatal(err)
	}
	if err = VerifyArchive(t.Context(), f, r, pub); !errors.Is(err, ErrArchive) {
		t.Fatalf("package bytes edit accepted: %v", err)
	}
}

func TestRejectUnsafeArchiveNames(t *testing.T) {
	_, secret := fixtureKey(t)
	for _, item := range []archiveFixture{
		{"../escape", "x", 0}, {"/absolute", "x", 0}, {`folder\escape`, "x", 0}, {"a/aux.txt", "x", 0}, {"a/com1 .txt", "x", 0},
		{"a/stream:ads", "x", 0}, {"a/trailing.", "x", 0}, {"a /nested", "x", 0}, {"NODE/other", "x", 0}, {"node/NODE.EXE", "x", 0},
		{"node/node.exe/file", "x", 0}, {"symlink", "outside", os.ModeSymlink}, {"name~1.txt", "x", 0}, {inventoryName, "x", 0},
	} {
		t.Run(item.name, func(t *testing.T) {
			a := fixtureArchive(t, "1.0.0", item)
			if _, err := SignArchive(context.Background(), a, "1.0.0", fixtureCommit, "", secret); !errors.Is(err, ErrArchive) {
				t.Fatalf("unsafe zip accepted: %v", err)
			}
		})
	}
}
