package main

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Mio's artwork for the native desktop UI: the Kubai Line icons and the
// two real avatars, Mio and RoamBlocks 工程 Bot.
//
// Both helpers add one element to the current parent, as ui.Box does, and
// return nothing:
//
//	icon("search", 14, style.Hex("#8E8E96"))
//	avatar(true, 20)  // Mio
//	avatar(false, 18) // RoamBlocks 工程 Bot
//
// Icon names are the Kubai Line names from the design's
// kubai-line-icons.json in their original kebab-case spelling. An icon
// keeps its box and draws nothing for a name the design does not define.
// Icons are native vector shapes, never font glyphs: the design's paths on
// a 24-unit viewBox, fill none and stroke currentColor at 1.5 units with
// round caps and joins, scaled to size.
//
// Avatars follow the design's .mio-av and #av-eng: Mio is the white
// circular badge with the v8 portrait centered at 88% and the design's
// hairline edge rings; RoamBlocks 工程 Bot is the #av-eng vector symbol.
//
// Provenance and licenses are in assets/: Kubai Line is MIT licensed
// (assets/LICENSE-ICONS) and its Lucide and Feather notices travel with it
// (assets/THIRD-PARTY-NOTICES.txt). Mio's portrait is the design's
// interface avatar, assets/mio-avatar.jpg, a 96 px crop of the v8 emblem.

// icon adds the Kubai Line icon named name to the current parent, size
// DIPs square, in color.
func icon(name string, size float32, color style.Color) {
	if size <= 0 {
		return
	}
	el := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
	svg := iconSVG(name)
	if svg == nil {
		return
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Icon(svg, r, color)
	})
}

// avatar adds an avatar of size DIPs square to the current parent: Mio's
// v8 badge when mio is true, the RoamBlocks 工程 Bot symbol when false.
func avatar(mio bool, size float32) {
	if size <= 0 {
		return
	}
	el := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
	if mio {
		el.Draw(drawMioAvatar)
		return
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(engAvatar, r, ui.Contain)
	})
}

//go:embed assets/mio-avatar.jpg
var mioAvatarJPEG []byte

var (
	iconSVGsOnce sync.Once
	iconSVGs     map[string]*ui.SVG

	mioAvatarOnce sync.Once
	mioAvatar     *ui.Bitmap
)

// engAvatarSource is the design's #av-eng symbol, drawn on its own 32-unit
// canvas. The colors are the design's fixed avatar palette, so the symbol
// draws in its own colors rather than in the text color.
const engAvatarSource = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
	`<rect width="32" height="32" rx="16" fill="#182730"/>` +
	`<rect x="8.5" y="10.5" width="15" height="13.5" rx="6.5" fill="#DCE8EE"/>` +
	`<path d="M12 9.2H20" stroke="#7FA8BA" stroke-width="2" stroke-linecap="round"/>` +
	`<rect x="10.2" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/>` +
	`<rect x="16.6" y="13.3" width="5.2" height="4.4" rx="2.2" fill="#182730"/>` +
	`<path d="M15.4 15.5H16.6" stroke="#182730" stroke-width="1.5"/>` +
	`<circle cx="12.8" cy="15.5" r="1.05" fill="#89C2D9"/>` +
	`<circle cx="19.2" cy="15.5" r="1.05" fill="#89C2D9"/>` +
	`<path d="M14 20.1C15.1 20.9 16.9 20.9 18 20.1" stroke="#315263" stroke-width="1.5" stroke-linecap="round" fill="none"/>` +
	`</svg>`

var engAvatar = ui.MustParseSVG([]byte(engAvatarSource))

// iconSVG returns the parsed SVG of a Kubai Line icon, or nil when the
// design has no such name.
func iconSVG(name string) *ui.SVG {
	iconSVGsOnce.Do(func() {
		iconSVGs = make(map[string]*ui.SVG, len(kubaiLineIcons))
		for name, paths := range kubaiLineIcons {
			var b strings.Builder
			b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">`)
			for _, d := range paths {
				b.WriteString(`<path d="`)
				b.WriteString(d)
				b.WriteString(`"/>`)
			}
			b.WriteString(`</svg>`)
			iconSVGs[name] = ui.MustParseSVG([]byte(b.String()))
		}
	})
	return iconSVGs[name]
}

// mioAvatarBitmap returns the decoded 96 px Mio portrait, once.
func mioAvatarBitmap() *ui.Bitmap {
	mioAvatarOnce.Do(func() {
		if bm, err := ui.DecodeBitmap(mioAvatarJPEG); err == nil {
			mioAvatar = bm
		}
	})
	return mioAvatar
}

// drawMioAvatar paints the design's .mio-av: a white disc, the v8 portrait
// centered over 88% of it, and the design's edge rings. The dark theme has
// a 1 DIP inset ring and a 1 DIP light outer ring; the light theme keeps
// only its 1 DIP inset ring.
func drawMioAvatar(p *ui.Painter, r ui.Rect) {
	d := min(r.W, r.H)
	if d <= 0 {
		return
	}
	dark := p.Theme().Dark
	if dark {
		outer := ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}
		p.Border(outer, style.RGBA(255, 255, 255, 0.18), 1, d/2+1)
	}
	p.Fill(r, style.RGB(255, 255, 255), d/2)
	if bm := mioAvatarBitmap(); bm != nil {
		side := d * 0.88
		box := ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
		p.Clip(r, d/2, func() {
			p.Image(bm, box, ui.Contain)
		})
	}
	if dark {
		p.Border(r, style.RGBA(17, 19, 24, 0.10), 1, d/2)
	} else {
		p.Border(r, style.RGBA(9, 9, 11, 0.12), 1, d/2)
	}
}
