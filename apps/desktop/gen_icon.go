//go:build ignore

// 离线生成 Mio Windows 应用图标（PNG/ICO）、PE 资源对象（.syso）与预览图。
// 用法：在 apps/desktop 目录执行 `go generate .`（即 `go run gen_icon.go`）。
//
// 图标来源：../../design/mio-ui/assets/mio-emblem-v8-1024.png（1254x1254）。
// PE 资源仅包含应用图标所需的 RT_ICON (3) 与 RT_GROUP_ICON (14, ID 1)，
// 不附带虚构版本号或多余的 Manifest/Version 资源。

package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
)

var mioWindowsIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

const mioV8EmblemSourcePath = "../../design/mio-ui/assets/mio-emblem-v8-1024.png"

func main() {
	outDir := flag.String("dir", ".", "output directory for assets and .syso files")
	previewPath := flag.String("preview", "../../docs/images/desktop/issue-214.png", "optional preview PNG output path (empty to skip)")
	flag.Parse()

	if err := generate(*outDir, *previewPath); err != nil {
		fmt.Fprintf(os.Stderr, "gen_icon: %v\n", err)
		os.Exit(1)
	}
}

func generate(outDir, previewPath string) error {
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

	assetsDir := filepath.Join(outDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "mio-app-icon.png"), images[len(images)-1], 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "mio-app-icon.ico"), ico, 0o644); err != nil {
		return err
	}
	for _, arch := range []string{"amd64", "arm64"} {
		syso, err := buildMioIconSyso(ico, arch)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, "rsrc_windows_"+arch+".syso"), syso, 0o644); err != nil {
			return err
		}
	}
	if previewPath != "" {
		preview := renderMioIconPreviewSheet(images)
		var pbuf bytes.Buffer
		if err := png.Encode(&pbuf, preview); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(previewPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(previewPath, pbuf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func renderMioAppIconBadge(src image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if size <= 0 || sw == 0 || sh == 0 {
		return dst
	}

	cx := float64(size) / 2
	cy := float64(size) / 2
	radius := float64(size) * 0.47
	ringWidth := max(1.0, float64(size)/96.0)
	portraitSide := 2 * radius * 0.88
	px0 := cx - portraitSide/2
	py0 := cy - portraitSide/2
	scaleX := float64(sw) / portraitSide
	scaleY := float64(sh) / portraitSide

	sample := func(fx, fy float64) (float64, float64, float64) {
		sx0 := (fx - px0) * scaleX
		sy0 := (fy - py0) * scaleY
		sx1 := (fx + 1 - px0) * scaleX
		sy1 := (fy + 1 - py0) * scaleY
		if sx1 <= 0 || sy1 <= 0 || sx0 >= float64(sw) || sy0 >= float64(sh) {
			return 255, 255, 255
		}
		ix0 := max(0, int(math.Floor(sx0)))
		iy0 := max(0, int(math.Floor(sy0)))
		ix1 := min(sw, max(ix0+1, int(math.Ceil(sx1))))
		iy1 := min(sh, max(iy0+1, int(math.Ceil(sy1))))
		var rSum, gSum, bSum, count float64
		for yy := iy0; yy < iy1; yy++ {
			for xx := ix0; xx < ix1; xx++ {
				c := color.NRGBAModel.Convert(src.At(b.Min.X+xx, b.Min.Y+yy)).(color.NRGBA)
				rSum += float64(c.R)
				gSum += float64(c.G)
				bSum += float64(c.B)
				count++
			}
		}
		if count == 0 {
			return 255, 255, 255
		}
		return rSum / count, gSum / count, bSum / count
	}

	for y := range size {
		for x := range size {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			dist := math.Hypot(dx, dy)
			outerAlpha := clamp01(radius + 0.5 - dist)
			if outerAlpha <= 0 {
				continue
			}
			r, g, bl := sample(float64(x), float64(y))
			innerEdge := radius - ringWidth
			ringCov := clamp01(dist-(innerEdge-0.5)) * outerAlpha
			if dist < innerEdge-0.5 {
				ringCov = 0
			}
			const ringAlpha = 0.16
			blend := ringCov / outerAlpha * ringAlpha
			r = r*(1-blend) + 9*blend
			g = g*(1-blend) + 9*blend
			bl = bl*(1-blend) + 11*blend
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r)),
				G: uint8(math.Round(g)),
				B: uint8(math.Round(bl)),
				A: uint8(math.Round(outerAlpha * 255)),
			})
		}
	}
	return dst
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func encodeMioICOImages(src image.Image) ([][]byte, error) {
	images := make([][]byte, len(mioWindowsIconSizes))
	for i, sz := range mioWindowsIconSizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, renderMioAppIconBadge(src, sz)); err != nil {
			return nil, fmt.Errorf("encode %dx%d icon: %w", sz, sz, err)
		}
		images[i] = buf.Bytes()
	}
	return images, nil
}

func encodeMultiSizeICO(images [][]byte) ([]byte, error) {
	if len(images) != len(mioWindowsIconSizes) {
		return nil, fmt.Errorf("got %d icon images, want %d", len(images), len(mioWindowsIconSizes))
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(images))})
	offset := 6 + 16*len(images)
	for i, sz := range mioWindowsIconSizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(images[i])), uint32(offset)})
		offset += len(images[i])
	}
	for _, p := range images {
		out.Write(p)
	}
	return out.Bytes(), nil
}

// buildMioIconSyso 生成仅含 RT_ICON 与 RT_GROUP_ICON(1) 的 COFF .syso 资源对象。
func buildMioIconSyso(icoSrc []byte, goarch string) ([]byte, error) {
	arch, ok := map[string]struct{ machine, relocation uint16 }{
		"amd64": {0x8664, 0x0003}, // IMAGE_REL_AMD64_ADDR32NB
		"arm64": {0xAA64, 0x0002}, // IMAGE_REL_ARM64_ADDR32NB
	}[goarch]
	if !ok {
		return nil, fmt.Errorf("unsupported Windows arch %q", goarch)
	}

	group, images, err := splitICOResources(icoSrc)
	if err != nil {
		return nil, err
	}

	const (
		rtIcon      = 3
		rtGroupIcon = 14
		langENUS    = 0x0409
	)
	res := map[uint16]map[uint16][]byte{
		rtIcon:      images,
		rtGroupIcon: {1: group},
	}

	types := make([]uint16, 0, len(res))
	for t := range res {
		types = append(types, t)
	}
	slices.Sort(types)

	dirSize := func(n int) int { return 16 + 8*n }
	size := dirSize(len(types))
	count := 0
	for _, t := range types {
		size += dirSize(len(res[t])) + len(res[t])*dirSize(1)
		count += len(res[t])
	}
	entriesAt := size
	dataAt := entriesAt + 16*count

	raw := make([]byte, dataAt)
	le := binary.LittleEndian
	setDirCount := func(at, n int) {
		le.PutUint16(raw[at+14:], uint16(n))
	}
	var relocs []uint32
	var data bytes.Buffer
	setDirCount(0, len(types))
	next := dirSize(len(types))
	entry := entriesAt
	for i, t := range types {
		le.PutUint32(raw[16+8*i:], uint32(t))
		le.PutUint32(raw[16+8*i+4:], uint32(next)|0x80000000)

		ids := make([]uint16, 0, len(res[t]))
		for id := range res[t] {
			ids = append(ids, id)
		}
		slices.Sort(ids)

		idDir := next
		setDirCount(idDir, len(ids))
		next += dirSize(len(ids))
		for j, id := range ids {
			le.PutUint32(raw[idDir+16+8*j:], uint32(id))
			le.PutUint32(raw[idDir+16+8*j+4:], uint32(next)|0x80000000)
			setDirCount(next, 1)
			le.PutUint32(raw[next+16:], uint32(langENUS))
			le.PutUint32(raw[next+20:], uint32(entry))
			next += dirSize(1)

			for data.Len()%8 != 0 {
				data.WriteByte(0)
			}
			le.PutUint32(raw[entry:], uint32(dataAt+data.Len()))
			le.PutUint32(raw[entry+4:], uint32(len(res[t][id])))
			relocs = append(relocs, uint32(entry))
			entry += 16
			data.Write(res[t][id])
		}
	}
	raw = append(raw, data.Bytes()...)
	for len(raw)%4 != 0 {
		raw = append(raw, 0)
	}

	var out bytes.Buffer
	const headerSize, sectionHeaderSize = 20, 40
	rawAt := headerSize + sectionHeaderSize
	relocAt := rawAt + len(raw)
	symbolsAt := relocAt + 10*len(relocs)
	_ = binary.Write(&out, le, struct {
		Machine, Sections                   uint16
		Time, Symbols, SymbolCount          uint32
		OptionalHeaderSize, Characteristics uint16
	}{arch.machine, 1, 0, uint32(symbolsAt), 1, 0, 0})
	_ = binary.Write(&out, le, struct {
		Name                                        [8]byte
		VirtualSize, VirtualAddress, RawSize, RawAt uint32
		RelocAt, LineNumbersAt                      uint32
		Relocs, LineNumbers                         uint16
		Characteristics                             uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(raw)), uint32(rawAt), uint32(relocAt), 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(raw)
	for _, r := range relocs {
		_ = binary.Write(&out, le, r)
		_ = binary.Write(&out, le, uint32(0))
		_ = binary.Write(&out, le, arch.relocation)
	}
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, le, uint32(0))
	_ = binary.Write(&out, le, uint16(1))
	_ = binary.Write(&out, le, uint16(0))
	out.Write([]byte{3, 0})
	_ = binary.Write(&out, le, uint32(4))
	return out.Bytes(), nil
}

func splitICOResources(src []byte) ([]byte, map[uint16][]byte, error) {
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

func renderMioIconPreviewSheet(images [][]byte) *image.RGBA {
	const w, h = 920, 600
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, image.Rect(0, 0, w, h/2), &image.Uniform{color.RGBA{244, 245, 247, 255}}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, h/2, w, h), &image.Uniform{color.RGBA{24, 26, 32, 255}}, image.Point{}, draw.Src)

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
