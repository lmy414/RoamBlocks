package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"debug/buildinfo"
	"debug/pe"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

const (
	footerMagic = "MIOSETUP-BUNDLE1"
	footerSize  = len(footerMagic) + 24
	maxStub     = 32 << 20
)

var errStub = errors.New("安装桩不是使用相同公钥构建的 Windows amd64 GUI 版本")
var errBundle = errors.New("Mio 自解压安装包不完整或无效")

type bundle struct {
	stub, zip *io.SectionReader
	release   desktopupdate.Release
}

func readBundle(f *os.File, key ed25519.PublicKey) (*bundle, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size < int64(footerSize) {
		return nil, nil
	}
	b := make([]byte, footerSize)
	if _, err = f.ReadAt(b, size-int64(footerSize)); err != nil {
		return nil, err
	}
	if string(b[:len(footerMagic)]) != footerMagic {
		return nil, nil
	}
	n := b[len(footerMagic):]
	stubSize := binary.LittleEndian.Uint64(n[:8])
	manSize := binary.LittleEndian.Uint64(n[8:16])
	zipSize := binary.LittleEndian.Uint64(n[16:])
	if stubSize == 0 || stubSize > maxStub || manSize == 0 || manSize > desktopupdate.MaxManifest || zipSize == 0 || zipSize > desktopupdate.MaxArchive || stubSize+manSize+zipSize+uint64(footerSize) != uint64(size) {
		return nil, errBundle
	}
	manifest := io.NewSectionReader(f, int64(stubSize), int64(manSize))
	r, err := desktopupdate.ReadRelease(manifest, key)
	if err != nil {
		return nil, err
	}
	if r.Size != int64(zipSize) {
		return nil, errBundle
	}
	return &bundle{io.NewSectionReader(f, 0, int64(stubSize)), io.NewSectionReader(f, int64(stubSize+manSize), int64(zipSize)), r}, nil
}

func verifyStub(f *os.File, keyText string) error {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxStub {
		return errStub
	}
	bin, err := pe.NewFile(f)
	if err != nil {
		return errStub
	}
	defer bin.Close()
	header, ok := bin.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || bin.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || header.Subsystem != 2 {
		return errStub
	}
	bi, err := buildinfo.Read(f)
	if err != nil || bi.Path != "github.com/lmy414/RoamBlocks/apps/desktop/cmd/mio-setup" {
		return errStub
	}
	// -trimpath removes ldflags from Go build information. Linker -X stores
	// the value itself as a NUL-terminated string in the read-only PE data.
	for _, section := range bin.Sections {
		if section.Characteristics&pe.IMAGE_SCN_MEM_READ == 0 || section.Characteristics&(pe.IMAGE_SCN_MEM_WRITE|pe.IMAGE_SCN_MEM_EXECUTE) != 0 {
			continue
		}
		data, err := section.Data()
		if err != nil {
			return errStub
		}
		if bytes.Contains(data, append([]byte(keyText), 0)) {
			return nil
		}
	}
	return errStub
}

func openRelease(path string, key ed25519.PublicKey) (desktopupdate.Release, error) {
	f, err := os.Open(path)
	if err != nil {
		return desktopupdate.Release{}, err
	}
	defer f.Close()
	return desktopupdate.ReadRelease(f, key)
}

// Build with bounded streams. The resulting executable is reread before
// publication so an input changing during copy cannot leave a bad artifact.
func buildBundle(stubPath, manPath, zipPath, outPath, keyText string, key ed25519.PublicKey) error {
	stub, err := os.Open(stubPath)
	if err != nil {
		return err
	}
	defer stub.Close()
	if err = verifyStub(stub, keyText); err != nil {
		return err
	}
	if b, e := readBundle(stub, key); b != nil || e != nil {
		return errStub
	}
	manifest, err := os.Open(manPath)
	if err != nil {
		return err
	}
	defer manifest.Close()
	archive, err := os.Open(zipPath)
	if err != nil {
		return err
	}
	defer archive.Close()
	return output(outPath, func(f *os.File) error {
		var sizes [3]uint64
		for i, in := range []*os.File{stub, manifest, archive} {
			limit := []int64{maxStub, desktopupdate.MaxManifest, desktopupdate.MaxArchive}[i]
			n, err := io.Copy(f, io.LimitReader(in, limit+1))
			if err != nil {
				return err
			}
			if n > limit {
				return errBundle
			}
			sizes[i] = uint64(n)
		}
		var footer [footerSize]byte
		copy(footer[:], footerMagic)
		for i, n := range sizes {
			binary.LittleEndian.PutUint64(footer[len(footerMagic)+8*i:], n)
		}
		if _, err = f.Write(footer[:]); err != nil {
			return err
		}
		b, err := readBundle(f, key)
		if err != nil {
			return err
		}
		if b == nil {
			return errBundle
		}
		return desktopupdate.VerifyArchive(context.Background(), b.zip, b.release, key)
	})
}

func output(dest string, write func(*os.File) error) error {
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("输出已存在或不可用")
	}
	f, err := os.CreateTemp(filepath.Dir(dest), ".mio-builder-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return publishOutput(f.Name(), dest)
}
