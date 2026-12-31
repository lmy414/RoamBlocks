package main

// Mio Windows 应用图标与 PE 资源（.syso）生成逻辑。
//
// 图标来源：使用仓库内 Mio v8 头像定稿 design/mio-ui/assets/mio-emblem-v8-1024.png
// （1254x1254，apps/desktop/assets/mio-avatar.jpg 为其 96px 裁剪版）。
// 样式与 art.go 中的 .mio-av 保持一致：透明外边缘、白色圆形徽章、88% 居中的 v8 头像
// 以及细边框环，确保在浅色/深色任务栏、资源管理器与 Alt+Tab 中均清晰可辨。
//
// PE 资源布局参考 vendor/mygo/cmd/mygo/winres.go 与
// vendor/mygo/internal/windows/app.go (registerClasses 调用 LoadIconW(instance(), 1))：
// - RT_ICON (3): ID 1..7 对应 16, 24, 32, 48, 64, 128, 256 px PNG 图标
// - RT_GROUP_ICON (14): ID 1 指向上述 7 个尺寸
// - RT_VERSION (16): ID 1 版本信息
// - RT_MANIFEST (24): ID 1 (PerMonitorV2 DPI + Common-Controls 6 + UTF-8)

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"unicode/utf16"
)

//go:generate go test -run=^$ -gen-winres

// mioWindowsIconSizes 是 Windows 应用图标包含的标准像素尺寸。
var mioWindowsIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

const (
	mioAppVersionMajor = 0
	mioAppVersionMinor = 3
	mioAppVersionPatch = 17
	mioAppVersionBuild = 0
	mioAppVersionStr   = "0.3.17"
	mioAppIdentifier   = "com.roamblocks.mio.desktop"
	mioAppName         = "Mio"
	mioAppPublisher    = "RoamBlocks"
	mioAppExeName      = "mio-desktop.exe"
)

// renderMioAppIconBadge 从源头像渲染带透明边缘的 size×size 圆形应用图标徽章。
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

			// 在外缘绘制细边框环 rgba(9, 9, 11, 0.16)，保证浅色背景下轮廓清晰。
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

// encodeMioICOImages 为每个标准尺寸编码 PNG 载荷。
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

// encodeMultiSizeICO 把多尺寸 PNG 载荷打包为标准 Windows .ico 文件。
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

// buildMioWinResSyso 生成可被普通 `go build` 链接进 Windows PE 的 .syso COFF 对象。
// 资源内容与 vendor/mygo/cmd/mygo/winres.go 一致：RT_ICON、RT_GROUP_ICON(1)、
// RT_VERSION(1) 与 RT_MANIFEST(1)。
func buildMioWinResSyso(icoSrc []byte, goarch string) ([]byte, error) {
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
		rtVersion   = 16
		rtManifest  = 24
		langENUS    = 0x0409
	)

	res := map[uint16]map[uint16][]byte{
		rtIcon:      images,
		rtGroupIcon: {1: group},
		rtVersion:   {1: mioVersionInfo(langENUS)},
		rtManifest:  {1: []byte(mioWindowsManifest())},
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

func mioWindowsManifest() string {
	const commonControlsKey = "6595b64144ccf1df"
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="%s" version="%d.%d.%d.%d" processorArchitecture="*"/>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="%s" language="*"/>
    </dependentAssembly>
  </dependency>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
      <activeCodePage xmlns="http://schemas.microsoft.com/SMI/2019/WindowsSettings">UTF-8</activeCodePage>
    </windowsSettings>
  </application>
</assembly>
`, mioAppIdentifier, mioAppVersionMajor, mioAppVersionMinor, mioAppVersionPatch, mioAppVersionBuild, commonControlsKey)
}

func mioVersionInfo(langID uint16) []byte {
	le := binary.LittleEndian
	fixed := make([]byte, 52)
	le.PutUint32(fixed[0:], 0xFEEF04BD)
	le.PutUint32(fixed[4:], 0x00010000)
	le.PutUint32(fixed[8:], uint32(mioAppVersionMajor)<<16|uint32(mioAppVersionMinor))
	le.PutUint32(fixed[12:], uint32(mioAppVersionPatch)<<16|uint32(mioAppVersionBuild))
	copy(fixed[16:24], fixed[8:16])
	le.PutUint32(fixed[24:], 0x3F)
	le.PutUint32(fixed[32:], 0x00040004)
	le.PutUint32(fixed[36:], 1)

	var table []mioVerNode
	for _, kv := range [][2]string{
		{"CompanyName", mioAppPublisher},
		{"FileDescription", mioAppName},
		{"FileVersion", mioAppVersionStr},
		{"InternalName", mioAppExeName},
		{"OriginalFilename", mioAppExeName},
		{"ProductName", mioAppName},
		{"ProductVersion", mioAppVersionStr},
		{"MyGoIdentifier", mioAppIdentifier},
	} {
		u := utf16.Encode([]rune(kv[1] + "\x00"))
		val := make([]byte, 2*len(u))
		for i, ch := range u {
			le.PutUint16(val[2*i:], ch)
		}
		table = append(table, mioVerNode{key: kv[0], text: true, value: val, valueLen: len(u)})
	}
	langKey := fmt.Sprintf("%04x%04x", langID, 1200)
	translation := []byte{byte(langID), byte(langID >> 8), 0xB0, 0x04}
	root := mioVerNode{
		key:      "VS_VERSION_INFO",
		value:    fixed,
		valueLen: len(fixed),
		children: []mioVerNode{
			{key: "StringFileInfo", text: true, children: []mioVerNode{{key: langKey, text: true, children: table}}},
			{key: "VarFileInfo", text: true, children: []mioVerNode{{key: "Translation", value: translation, valueLen: len(translation)}}},
		},
	}
	return root.encode()
}

type mioVerNode struct {
	key      string
	text     bool
	value    []byte
	valueLen int
	children []mioVerNode
}

func (n mioVerNode) encode() []byte {
	b := make([]byte, 6)
	for _, u := range utf16.Encode([]rune(n.key + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	pad := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	pad()
	b = append(b, n.value...)
	for _, child := range n.children {
		pad()
		b = append(b, child.encode()...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(n.valueLen))
	if n.text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}
	return b
}
