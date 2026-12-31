package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// iconNames returns the Kubai Line names in a fixed order.
func iconNames() []string {
	names := make([]string, 0, len(kubaiLineIcons))
	for name := range kubaiLineIcons {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestKubaiLineIconsMatchSource checks that every path in art_icons.go is
// the design's path, verbatim, under the design's original kebab-case name.
func TestKubaiLineIconsMatchSource(t *testing.T) {
	raw, err := os.ReadFile("assets/kubai-line-icons.json")
	if err != nil {
		t.Fatal(err)
	}
	var source map[string][]struct {
		D string `json:"d"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if len(source) != 46 {
		t.Fatalf("design defines %d icons, want 46", len(source))
	}
	if len(kubaiLineIcons) != len(source) {
		t.Fatalf("kubaiLineIcons has %d icons, design has %d", len(kubaiLineIcons), len(source))
	}
	for name, paths := range source {
		got, ok := kubaiLineIcons[name]
		if !ok {
			t.Errorf("missing icon %q", name)
			continue
		}
		if len(got) != len(paths) {
			t.Errorf("%s: %d paths, want %d", name, len(got), len(paths))
			continue
		}
		for i, p := range paths {
			if got[i] != p.D {
				t.Errorf("%s path %d changed:\n got %s\nwant %s", name, i, got[i], p.D)
			}
		}
	}
}

// TestIconSVGsParse checks that every icon parses as an SVG MyGo renders
// completely, with nothing unsupported.
func TestIconSVGsParse(t *testing.T) {
	for _, name := range iconNames() {
		svg := iconSVG(name)
		if svg == nil {
			t.Fatalf("icon %q: nil SVG", name)
		}
		if w, h := svg.Size(); w != 24 || h != 24 {
			t.Errorf("icon %q: size %gx%g, want 24x24", name, w, h)
		}
		if unsupported := svg.Unsupported(); len(unsupported) != 0 {
			t.Errorf("icon %q: unsupported %v", name, unsupported)
		}
	}
	if got := iconSVG("no-such-icon"); got != nil {
		t.Errorf("unknown icon parsed as %v", got)
	}
	if unsupported := engAvatar.Unsupported(); len(unsupported) != 0 {
		t.Errorf("engineering Bot avatar: unsupported %v", unsupported)
	}
	if w, h := engAvatar.Size(); w != 32 || h != 32 {
		t.Errorf("engineering Bot avatar: size %gx%g, want 32x32", w, h)
	}
}

// nonBackground reports how many pixels in img's rect differ from c, and
// the bounding box of what differs.
func nonBackground(img *image.RGBA, r image.Rectangle, bg style.Color) (int, image.Rectangle) {
	count := 0
	box := image.Rectangle{}
	bounds := img.Bounds().Intersect(r)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if diffFrom(img, x, y, bg) > 25 {
				count++
				if box.Empty() {
					box = image.Rect(x, y, x+1, y+1)
				} else {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
	}
	return count, box
}

// diffFrom is the squared RGB distance between a pixel and c.
func diffFrom(img *image.RGBA, x, y int, c style.Color) int {
	i := img.PixOffset(x, y)
	dr := int(img.Pix[i]) - int(c.R)
	dg := int(img.Pix[i+1]) - int(c.G)
	db := int(img.Pix[i+2]) - int(c.B)
	return dr*dr + dg*dg + db*db
}

// TestIconsRenderAtDesignSizes paints every Kubai Line icon at the design's
// sizes (11-24 px, in particular 14-18) in both themes: every icon paints
// inside its box only, and its painted bounds stay within the box (no
// stroke spills over).
func TestIconsRenderAtDesignSizes(t *testing.T) {
	names := iconNames()
	themes := []struct {
		name string
		dark bool
		bg   style.Color
		ink  style.Color
	}{
		{"dark", true, style.Hex("#141416"), style.Hex("#F4F4F5")},
		{"light", false, style.Hex("#FFFFFF"), style.Hex("#09090B")},
	}
	for _, theme := range themes {
		t.Run(theme.name, func(t *testing.T) {
			for _, size := range []float32{11, 12, 13, 14, 15, 16, 18, 24} {
				t.Run(fmt.Sprintf("%gpx", size), func(t *testing.T) {
					cell := int(size) + 12
					cols := 6
					rows := (len(names) + cols - 1) / cols
					w, h := float32(cols*cell), float32(rows*cell)
					view := func() {
						ui.Box().Style(style.Width(w), style.Height(h), style.Background(theme.bg)).Children(func() {
							for row := 0; row < rows; row++ {
								ui.Row().Style(style.Direction(style.Horizontal)).Children(func() {
									for col := 0; col < cols; col++ {
										i := row*cols + col
										if i >= len(names) {
											break
										}
										ui.Box().Style(style.Width(float32(cell)), style.Height(float32(cell)),
											style.Align(style.Center), style.Justify(style.Center)).Children(func() {
											icon(names[i], size, theme.ink)
										})
									}
								})
							}
						})
					}
					tt := ui.NewTesterWith(view, w, h, ui.TesterOptions{Dark: theme.dark})
					img := tt.Image()
					if got := tt.Texts(); len(got) != 0 {
						t.Errorf("icons drew text %q", got)
					}
					pad := (cell - int(size)) / 2
					for i, name := range names {
						col, row := i%cols, i/cols
						cx, cy := col*cell, row*cell
						box := image.Rect(cx+pad, cy+pad, cx+pad+int(size), cy+pad+int(size))
						count, painted := nonBackground(img, box, theme.bg)
						if count == 0 {
							t.Errorf("%s at %gpx painted nothing", name, size)
							continue
						}
						// Nothing may spill outside the icon's own box.
						around := image.Rect(cx, cy, cx+cell, cy+cell)
						if out := countOutside(img, around, box, theme.bg); out != 0 {
							t.Errorf("%s at %gpx painted %d pixels outside its %dx%d box", name, size, out, int(size), int(size))
						}
						if painted.Dx() > int(size)+1 || painted.Dy() > int(size)+1 {
							t.Errorf("%s at %gpx painted %dx%d, larger than its box", name, size, painted.Dx(), painted.Dy())
						}
					}
				})
			}
		})
	}
}

// countOutside counts non-background pixels inside outer but outside inner.
func countOutside(img *image.RGBA, outer, inner image.Rectangle, bg style.Color) int {
	n := 0
	for y := outer.Min.Y; y < outer.Max.Y; y++ {
		for x := outer.Min.X; x < outer.Max.X; x++ {
			p := image.Pt(x, y)
			if p.In(inner) {
				continue
			}
			if diffFrom(img, x, y, bg) > 25 {
				n++
			}
		}
	}
	return n
}

// TestIconColorAndUnknownName checks that the color passed colors the icon,
// and that an unknown name draws nothing and does not panic.
func TestIconColorAndUnknownName(t *testing.T) {
	bg := style.Hex("#141416")
	red := style.RGB(235, 70, 70)
	view := func() {
		ui.Box().Style(style.Width(64), style.Height(32), style.Background(bg)).Children(func() {
			ui.Row().Style(style.Direction(style.Horizontal), style.Padding(4), style.Gap(8)).Children(func() {
				icon("search", 18, red)
				icon("no-such-icon", 18, red)
			})
		})
	}
	tt := ui.NewTesterWith(view, 64, 32, ui.TesterOptions{Dark: true})
	img := tt.Image()
	first := image.Rect(4, 4, 22, 22)
	count, _ := nonBackground(img, first, bg)
	if count == 0 {
		t.Fatal("search drew nothing")
	}
	sawRed := false
	for y := first.Min.Y; y < first.Max.Y && !sawRed; y++ {
		for x := first.Min.X; x < first.Max.X; x++ {
			i := img.PixOffset(x, y)
			if img.Pix[i] > 150 && img.Pix[i+1] < 140 && img.Pix[i+2] < 140 {
				sawRed = true
				break
			}
		}
	}
	if !sawRed {
		t.Error("search did not draw in the color passed")
	}
	second := image.Rect(30, 4, 48, 22)
	if n, _ := nonBackground(img, second, bg); n != 0 {
		t.Errorf("unknown icon painted %d pixels", n)
	}
}

// TestAvatarsRender checks the two avatars at the design's sizes in both
// themes: Mio's badge is a white disc with the portrait inside, the
// engineering Bot has its fixed palette, and nothing paints outside an
// avatar's circle except the dark theme's outer ring.
func TestAvatarsRender(t *testing.T) {
	sizes := []float32{14, 16, 18, 20, 22, 24, 28, 32}
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			ground := style.Hex("#808080")
			view := func() {
				ui.Box().Style(style.Width(600), style.Height(64), style.Background(ground), style.Padding(8)).Children(func() {
					ui.Row().Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center)).Children(func() {
						for _, size := range sizes {
							avatar(true, size)
						}
						for _, size := range sizes {
							avatar(false, size)
						}
					})
				})
			}
			opts := ui.TesterOptions{Dark: dark}
			tt := ui.NewTesterWith(view, 600, 64, opts)
			img := tt.Image()
			if got := tt.Texts(); len(got) != 0 {
				t.Errorf("avatars drew text %q", got)
			}

			xs := 8
			for _, size := range sizes {
				// Mio avatar.
				x, y := xs, 8+(32-int(size))/2
				rect := image.Rect(x, y, x+int(size), y+int(size))
				mid := size / 2
				count, _ := nonBackground(img, rect, ground)
				if count == 0 {
					t.Errorf("Mio avatar at %g painted nothing", size)
				}
				if diffFrom(img, rect.Min.X, rect.Min.Y, ground) > 25 {
					t.Errorf("Mio avatar at %g painted its corner, not a disc", size)
				}
				// The portrait gives white background and dark art inside the disc.
				white, darkArt := false, false
				for py := rect.Min.Y; py < rect.Max.Y; py++ {
					for px := rect.Min.X; px < rect.Max.X; px++ {
						i := img.PixOffset(px, py)
						r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
						if r > 240 && g > 240 && b > 240 {
							white = true
						}
						if r < 180 && g < 180 && b < 180 {
							darkArt = true
						}
					}
				}
				if !white {
					t.Errorf("Mio avatar at %g has no white disc", size)
				}
				if !darkArt {
					t.Errorf("Mio avatar at %g shows no portrait", size)
				}
				// The 1 DIP inset ring sits on the disc's edge in both themes.
				inside := image.Pt(x, y+int(mid))
				if d := diffFrom(img, inside.X, inside.Y, style.RGB(255, 255, 255)); d <= 25 {
					t.Errorf("Mio avatar at %g: inset ring missing at %v", size, inside)
				}
				// The dark theme's 1 DIP light outer ring shows just outside the
				// disc; the light theme keeps only its inset ring.
				leftOut := image.Pt(x-1, y+int(mid))
				if dark {
					if diffFrom(img, leftOut.X, leftOut.Y, ground) <= 25 {
						t.Errorf("Mio avatar at %g: dark outer ring missing at %v", size, leftOut)
					}
				} else {
					if diffFrom(img, leftOut.X, leftOut.Y, ground) > 25 {
						t.Errorf("Mio avatar at %g: light theme drew an outer ring", size)
					}
				}
				xs += int(size) + 8
			}
			// Engineering Bot avatars start after the Mio avatars; the Mio
			// loop already moved xs past the gap after the last one.
			for _, size := range sizes {
				x, y := xs, 8+(32-int(size))/2
				rect := image.Rect(x, y, x+int(size), y+int(size))
				count, _ := nonBackground(img, rect, ground)
				if count == 0 {
					t.Errorf("engineering Bot avatar at %g painted nothing", size)
					xs += int(size) + 8
					continue
				}
				if diffFrom(img, rect.Min.X, rect.Min.Y, ground) > 25 {
					t.Errorf("engineering Bot avatar at %g painted its corner, not a disc", size)
				}
				if size == 32 {
					// Face color between the antenna and the eyes, from #av-eng.
					i := img.PixOffset(x+16, y+12)
					r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
					if r < 200 || g < 215 || b < 220 || r > 235 || g > 245 || b > 250 {
						t.Errorf("engineering Bot face pixel = #%02X%02X%02X, want #DCE8EE", r, g, b)
					}
					// Top of the disc is the #182730 background.
					i = img.PixOffset(x+16, y+3)
					r, g, b = img.Pix[i], img.Pix[i+1], img.Pix[i+2]
					if r < 15 || r > 35 || g < 30 || g > 50 || b < 38 || b > 58 {
						t.Errorf("engineering Bot rim pixel = #%02X%02X%02X, want #182730", r, g, b)
					}
					// An eye ring pixel is the #89C2D9 highlight.
					found := false
					for py := y + 13; py <= y+18 && !found; py++ {
						for px := x + 11; px <= x+14; px++ {
							i := img.PixOffset(px, py)
							r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
							if absInt(int(r)-0x89) < 40 && absInt(int(g)-0xC2) < 40 && absInt(int(b)-0xD9) < 40 {
								found = true
								break
							}
						}
					}
					if !found {
						t.Error("engineering Bot has no #89C2D9 eye highlight")
					}
				}
				xs += int(size) + 8
			}
		})
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestArtRendersAtScales checks that the icons and avatars draw at fractional
// display scales and window zoom, as a 150% Windows display or zoomed window
// shows them.
func TestArtRendersAtScales(t *testing.T) {
	bg := style.Hex("#141416")
	ink := style.Hex("#F4F4F5")
	view := func() {
		ui.Box().Style(style.Width(320), style.Height(96), style.Background(bg), style.Padding(8)).Children(func() {
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Row().Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center)).Children(func() {
					icon("search", 14, ink)
					icon("settings", 16, ink)
					icon("kanban", 18, ink)
					avatar(true, 18)
					avatar(false, 18)
				})
				ui.Row().Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center)).Children(func() {
					avatar(true, 24)
					avatar(false, 24)
					icon("terminal", 15, ink)
				})
			})
		})
	}
	for _, scale := range []float32{1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			tt := ui.NewTesterWith(view, 320, 96, ui.TesterOptions{Dark: true})
			tt.SetScale(scale)
			tt.Frame()
			img := tt.Image()
			wantW, wantH := int(320*scale), int(96*scale)
			if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
				t.Fatalf("image %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), wantW, wantH)
			}
			count, _ := nonBackground(img, img.Bounds(), bg)
			if count < 200 {
				t.Errorf("scale %g painted only %d pixels", scale, count)
			}
		})
	}
	t.Run("zoom-1.5", func(t *testing.T) {
		tt := ui.NewTesterWith(view, 320, 96, ui.TesterOptions{Dark: true})
		tt.SetZoom(1.5)
		tt.Frame()
		img := tt.Image()
		count, _ := nonBackground(img, img.Bounds(), bg)
		if count < 200 {
			t.Errorf("zoom 1.5 painted only %d pixels", count)
		}
	})
}

// TestArtIgnoresEmptySizes checks that a zero or negative size adds nothing
// and paints nothing.
func TestArtIgnoresEmptySizes(t *testing.T) {
	bg := style.Hex("#141416")
	for _, size := range []float32{0, -4} {
		view := func() {
			ui.Box().Style(style.Width(64), style.Height(64), style.Background(bg)).Children(func() {
				ui.Row().Style(style.Padding(8)).Children(func() {
					icon("search", size, style.Hex("#F4F4F5"))
					avatar(true, size)
					avatar(false, size)
				})
			})
		}
		tt := ui.NewTesterWith(view, 64, 64, ui.TesterOptions{Dark: true})
		if n, _ := nonBackground(tt.Image(), image.Rect(0, 0, 64, 64), bg); n != 0 {
			t.Errorf("size %g painted %d pixels", size, n)
		}
	}
}

// TestArtSheetWritesWhenAsked renders the sanitized art sheet used for
// docs/images/desktop/issue-59.png when MIO_ART_PNG names an output file.
func TestArtSheetWritesWhenAsked(t *testing.T) {
	out := os.Getenv("MIO_ART_PNG")
	if out == "" {
		t.Skip("set MIO_ART_PNG to write the art sheet")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	img := renderArtSheet(t)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// artTheme is one theme's colors for the art sheet.
type artTheme struct {
	dark            bool
	caption         string
	ground, card    style.Color
	ink, ink2, ink3 style.Color
}

// renderArtSheet draws the sanitized sheet in one native window: the dark
// and light themes side by side with only Mio, RoamBlocks 工程 Bot, and the
// icons' own names and sizes. It is generated from tests, never from real
// data.
func renderArtSheet(t *testing.T) *image.RGBA {
	t.Helper()
	dark := artTheme{true, "深色 · dark", style.Hex("#0A0A0B"), style.Hex("#141416"),
		style.Hex("#F4F4F5"), style.Hex("#B4B4BC"), style.Hex("#8E8E96")}
	light := artTheme{false, "浅色 · light", style.Hex("#F3F3F7"), style.Hex("#FFFFFF"),
		style.Hex("#09090B"), style.Hex("#52525B"), style.Hex("#63636D")}
	const (
		panelW, panelH = 596, 806
		frame          = 16
	)
	const width, height = 2*panelW + 3*frame, panelH + 2*frame
	names := iconNames()
	cols := 5
	cellW, cellH := 100, 38
	sizeRowIcons := []string{"search", "settings", "chevron-right", "terminal", "folder", "git-branch", "kanban", "brain", "clock", "check"}
	panel := func(th artTheme) {
		ui.Column().Style(style.Width(float32(panelW)), style.Height(float32(panelH)),
			style.Background(th.ground), style.Radius(24), style.Padding(20), style.Gap(12)).Children(func() {
			ui.Row().Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Row().Style(style.Direction(style.Horizontal), style.Gap(10), style.Align(style.Center)).Children(func() {
					avatar(true, 32)
					ui.Text("Mio").Style(style.FontSize(16), style.FontWeight(style.Semibold), style.TextColor(th.ink))
					ui.Box().Style(style.Width(8), style.Height(1))
					avatar(false, 32)
					ui.Text("RoamBlocks 工程 Bot").Style(style.FontSize(16), style.FontWeight(style.Semibold), style.TextColor(th.ink))
				})
				ui.Text(th.caption).Style(style.FontSize(12), style.TextColor(th.ink3))
			})
			ui.Row().Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center)).Children(func() {
				for _, size := range []float32{14, 16, 18, 20, 22, 24, 28} {
					avatar(true, size)
				}
				ui.Box().Style(style.Width(8), style.Height(1))
				for _, size := range []float32{14, 16, 18, 20, 22, 24, 28} {
					avatar(false, size)
				}
			})
			ui.Box().Style(style.Width(style.Fill), style.Background(th.card), style.Radius(20), style.Padding(14)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					ui.Text("Kubai Line · 46 · 18px").Style(style.FontSize(12), style.FontWeight(style.Medium), style.TextColor(th.ink3))
					for row := 0; row < (len(names)+cols-1)/cols; row++ {
						ui.Row().Style(style.Direction(style.Horizontal), style.Gap(6)).Children(func() {
							for col := 0; col < cols; col++ {
								i := row*cols + col
								if i >= len(names) {
									break
								}
								name := names[i]
								ui.Column().Style(style.Width(float32(cellW)), style.Height(float32(cellH)), style.Gap(4),
									style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									icon(name, 18, th.ink2)
									ui.Text(name).Style(style.FontSize(11), style.TextColor(th.ink3), style.MaxLines(1), style.NoWrap(true))
								})
							}
						})
					}
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Background(th.card), style.Radius(20), style.Padding(14)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					ui.Text("14–18 px").Style(style.FontSize(12), style.FontWeight(style.Medium), style.TextColor(th.ink3))
					for _, size := range []float32{14, 15, 16, 17, 18} {
						ui.Row().Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center)).Children(func() {
							ui.Text(fmt.Sprintf("%gpx", size)).Style(style.Width(36), style.FontSize(11), style.TextColor(th.ink3))
							for _, name := range sizeRowIcons {
								icon(name, size, th.ink2)
							}
						})
					}
				})
			})
		})
	}
	view := func() {
		ui.Box().Style(style.Width(width), style.Height(height), style.Background(style.Hex("#26262B")), style.Padding(frame)).Children(func() {
			ui.Row().Style(style.Direction(style.Horizontal), style.Gap(frame), style.Height(float32(panelH))).Children(func() {
				panel(dark)
				panel(light)
			})
		})
	}
	tt := ui.NewTesterWith(view, width, height, ui.TesterOptions{Dark: true})
	return tt.Image()
}
