package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

var genWinRes = flag.Bool("gen-winres", false, "regenerate Mio Windows icon assets, .syso files, and preview image")

const mioV8EmblemSourcePath = "../../design/mio-ui/assets/mio-emblem-v8-1024.png"

func loadMioV8EmblemSource(t *testing.T) image.Image {
	t.Helper()
	raw, err := os.ReadFile(mioV8EmblemSourcePath)
	if err != nil {
		t.Fatalf("read v8 emblem source %s: %v", mioV8EmblemSourcePath, err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode v8 emblem source: %v", err)
	}
	return img
}

func TestMain(m *testing.M) {
	flag.Parse()
	if *genWinRes {
		if err := regenerateMioWinRes(); err != nil {
			panic(err)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func regenerateMioWinRes() error {
	raw, err := os.ReadFile(mioV8EmblemSourcePath)
	if err != nil {
		return err
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	images, err := encodeMioICOImages(src)
	if err != nil {
		return err
	}
	ico, err := encodeMultiSizeICO(images)
	if err != nil {
		return err
	}
	if err := os.WriteFile("assets/mio-app-icon.png", images[len(images)-1], 0o644); err != nil {
		return err
	}
	if err := os.WriteFile("assets/mio-app-icon.ico", ico, 0o644); err != nil {
		return err
	}
	for _, arch := range []string{"amd64", "arm64"} {
		syso, err := buildMioWinResSyso(ico, arch)
		if err != nil {
			return err
		}
		if err := os.WriteFile("rsrc_windows_"+arch+".syso", syso, 0o644); err != nil {
			return err
		}
	}
	preview := renderMioIconPreviewSheet(images)
	var pbuf bytes.Buffer
	if err := png.Encode(&pbuf, preview); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join("..", "..", "docs", "images", "desktop"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join("..", "..", "docs", "images", "desktop", "issue-214.png"), pbuf.Bytes(), 0o644)
}

// renderMioIconPreviewSheet 把真实生成的 .ico 各尺寸绘制到浅色与深色对比底板上，
// 供 issue-214.png 预览透明边缘与多尺寸清晰度。
func renderMioIconPreviewSheet(images [][]byte) *image.RGBA {
	const w, h = 920, 600
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, image.Rect(0, 0, w, h/2), &image.Uniform{color.RGBA{244, 245, 247, 255}}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, h/2, w, h), &image.Uniform{color.RGBA{24, 26, 32, 255}}, image.Point{}, draw.Src)

	// 在浅色和深色半区分别绘制全部 7 个真实解码后的 ICO 尺寸（256..16）。
	for row := range 2 {
		x := 36
		baseY := row*(h/2) + (h/2)/2
		for i := len(images) - 1; i >= 0; i-- {
			img, err := png.Decode(bytes.NewReader(images[i]))
			if err != nil {
				continue
			}
			sz := img.Bounds().Dx()
			y := baseY - sz/2
			draw.Draw(canvas, image.Rect(x, y, x+sz, y+sz), img, image.Point{}, draw.Over)
			x += sz + 28
		}
	}
	return canvas
}

func TestMioAppIconAssetsMatchSource(t *testing.T) {
	src := loadMioV8EmblemSource(t)
	images, err := encodeMioICOImages(src)
	if err != nil {
		t.Fatal(err)
	}
	wantICO, err := encodeMultiSizeICO(images)
	if err != nil {
		t.Fatal(err)
	}

	gotPNG, err := os.ReadFile("assets/mio-app-icon.png")
	if err != nil {
		t.Fatalf("read assets/mio-app-icon.png: %v", err)
	}
	if !bytes.Equal(gotPNG, images[len(images)-1]) {
		t.Fatal("assets/mio-app-icon.png does not match deterministic v8 badge output (run go generate .)")
	}

	gotICO, err := os.ReadFile("assets/mio-app-icon.ico")
	if err != nil {
		t.Fatalf("read assets/mio-app-icon.ico: %v", err)
	}
	if !bytes.Equal(gotICO, wantICO) {
		t.Fatal("assets/mio-app-icon.ico does not match deterministic v8 ICO output (run go generate .)")
	}

	// 核对 ICO 目录与每个尺寸的透明边缘和中心非空像素。
	le := binary.LittleEndian
	count := int(le.Uint16(gotICO[4:6]))
	if count != len(mioWindowsIconSizes) {
		t.Fatalf("ICO image count = %d, want %d", count, len(mioWindowsIconSizes))
	}
	_, split, err := splitICOResources(gotICO)
	if err != nil {
		t.Fatal(err)
	}
	for i, sz := range mioWindowsIconSizes {
		payload := split[uint16(i+1)]
		decoded, err := png.Decode(bytes.NewReader(payload))
		if err != nil {
			t.Fatalf("decode ICO size %d: %v", sz, err)
		}
		if decoded.Bounds().Dx() != sz || decoded.Bounds().Dy() != sz {
			t.Fatalf("ICO entry %d size = %dx%d, want %dx%d", i+1, decoded.Bounds().Dx(), decoded.Bounds().Dy(), sz, sz)
		}
		// 四个角必须是完全透明（透明边缘）。
		for _, pt := range [][2]int{{0, 0}, {sz - 1, 0}, {0, sz - 1}, {sz - 1, sz - 1}} {
			_, _, _, a := decoded.At(pt[0], pt[1]).RGBA()
			if a != 0 {
				t.Errorf("size %d corner (%d,%d) alpha = %d, want 0 (transparent edge)", sz, pt[0], pt[1], a)
			}
		}
		// 中心徽章必须完全不透明。
		_, _, _, ca := decoded.At(sz/2, sz/2).RGBA()
		if ca != 0xffff {
			t.Errorf("size %d center alpha = %d, want 65535", sz, ca)
		}
	}

	for _, arch := range []string{"amd64", "arm64"} {
		wantSyso, err := buildMioWinResSyso(wantICO, arch)
		if err != nil {
			t.Fatal(err)
		}
		gotSyso, err := os.ReadFile("rsrc_windows_" + arch + ".syso")
		if err != nil {
			t.Fatalf("read rsrc_windows_%s.syso: %v", arch, err)
		}
		if !bytes.Equal(gotSyso, wantSyso) {
			t.Fatalf("rsrc_windows_%s.syso does not match deterministic output (run go generate .)", arch)
		}
	}
}
