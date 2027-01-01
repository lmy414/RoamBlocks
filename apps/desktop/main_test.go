package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestParseOptions(t *testing.T) {
	o, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if o.page != 1 || o.width != defaultWidth || o.height != defaultHeight || o.capture != "" {
		t.Errorf("defaults = %+v", o)
	}
	if o.widthSet || o.heightSet {
		t.Errorf("defaults marked size flags explicit: %+v", o)
	}

	o, err = parseOptions([]string{"-page", "18", "-width", "390", "-height", "844", "-capture", "shot.png"}, io.Discard)
	if err != nil {
		t.Fatalf("explicit flags: %v", err)
	}
	if o.page != 18 || o.width != 390 || o.height != 844 || o.capture != "shot.png" {
		t.Errorf("explicit = %+v", o)
	}
	if !o.widthSet || !o.heightSet {
		t.Errorf("explicit width/height not recorded: %+v", o)
	}

	o, err = parseOptions([]string{"-width", "1280"}, io.Discard)
	if err != nil {
		t.Fatalf("width only: %v", err)
	}
	if !o.widthSet || o.heightSet {
		t.Errorf("widthOnly = %+v", o)
	}

	for _, args := range [][]string{
		{"-page", "0"},
		{"-page", "19"},
		{"-width", "0"},
		{"-height", "-1"},
		{"-nope"},
		{"extra"},
	} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Errorf("parseOptions(%v) succeeded, want error", args)
		}
	}
	_, err = parseOptions([]string{"-h"}, io.Discard)
	if !errors.Is(err, flag.ErrHelp) {
		t.Errorf("parseOptions(-h) = %v, want flag.ErrHelp", err)
	}
}

func TestWindowStateKey(t *testing.T) {
	if got := windowStateKey(desktopOptions{}); got != "main" {
		t.Errorf("default state key = %q, want main", got)
	}
	if got := windowStateKey(desktopOptions{width: 1024, widthSet: true}); got != "" {
		t.Errorf("explicit width state key = %q, want empty", got)
	}
	if got := windowStateKey(desktopOptions{height: 700, heightSet: true}); got != "" {
		t.Errorf("explicit height state key = %q, want empty", got)
	}
	o, err := parseOptions([]string{"-page", "3"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := windowStateKey(o); got != "main" {
		t.Errorf("parse without size flags state key = %q", got)
	}
	o, err = parseOptions([]string{"-page", "3", "-width", "1280", "-height", "800"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := windowStateKey(o); got != "" {
		t.Errorf("parse with size flags state key = %q, want empty", got)
	}
}

func TestInitialWindowSizeWorkArea(t *testing.T) {
	o, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		display mygo.Display
		want    mygo.Size
	}{
		{"100% fits", mygo.Display{WorkArea: mygo.Rectangle{Width: 1920, Height: 1040}, ScaleFactor: 1}, mygo.Size{Width: 1440, Height: 900}},
		{"100% narrower display", mygo.Display{WorkArea: mygo.Rectangle{Width: 1366, Height: 980}, ScaleFactor: 1}, mygo.Size{Width: 1366, Height: 900}},
		{"125% clamps height only", mygo.Display{WorkArea: mygo.Rectangle{Width: 1536, Height: 864}, ScaleFactor: 1.25}, mygo.Size{Width: 1440, Height: 863}},
		{"150% with taskbar and nonzero origin", mygo.Display{WorkArea: mygo.Rectangle{X: -1250, Y: 28, Width: 1240, Height: 692}, ScaleFactor: 1.5}, mygo.Size{Width: 1239, Height: 691}},
		{"200% clamps both axes", mygo.Display{WorkArea: mygo.Rectangle{Width: 960, Height: 520}, ScaleFactor: 2}, mygo.Size{Width: 959, Height: 519}},
		{"200% rounded work height equal to default", mygo.Display{WorkArea: mygo.Rectangle{Width: 1920, Height: 900}, ScaleFactor: 2}, mygo.Size{Width: 1440, Height: 899}},
		{"no display", mygo.Display{}, mygo.Size{Width: 1440, Height: 900}},
		{"incomplete work area", mygo.Display{WorkArea: mygo.Rectangle{Width: 800}, ScaleFactor: 1.25}, mygo.Size{Width: 1440, Height: 900}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, h := initialWindowSize(o, func() mygo.Display { return test.display })
			if got := (mygo.Size{Width: w, Height: h}); got != test.want {
				t.Fatalf("initial size = %+v, want %+v", got, test.want)
			}
			if key := windowStateKey(o); key != "main" {
				t.Fatalf("default sizing changed restoration key: %q", key)
			}
		})
	}
}

func TestInitialWindowSizeOverrides(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want mygo.Size
		key  string
	}{
		{"width only", []string{"-width", "1600"}, mygo.Size{Width: 1600, Height: 900}, ""},
		{"height only", []string{"-height", "1000"}, mygo.Size{Width: 1440, Height: 1000}, ""},
		{"explicit default width", []string{"-width", "1440"}, mygo.Size{Width: 1440, Height: 900}, ""},
		{"both sizes", []string{"-width", "390", "-height", "796"}, mygo.Size{Width: 390, Height: 796}, ""},
		{"capture", []string{"-capture", "shot.png"}, mygo.Size{Width: 1440, Height: 900}, "main"},
	} {
		t.Run(test.name, func(t *testing.T) {
			o, err := parseOptions(test.args, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			w, h := initialWindowSize(o, noWindowSizingDisplay(t))
			if got := (mygo.Size{Width: w, Height: h}); got != test.want || windowStateKey(o) != test.key {
				t.Fatalf("initial size/key = %+v/%q, want %+v/%q", got, windowStateKey(o), test.want, test.key)
			}
		})
	}
}

func TestInitialWindowSizeSamplePages(t *testing.T) {
	for page := 1; page <= PageCount; page++ {
		t.Run(fmt.Sprint(page), func(t *testing.T) {
			o, err := parseOptions([]string{"-page", fmt.Sprint(page)}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			w, h := initialWindowSize(o, noWindowSizingDisplay(t))
			if w != defaultWidth || h != defaultHeight || windowStateKey(o) != "main" {
				t.Fatalf("page %d changed native launch geometry or state key: %dx%d/%q", page, w, h, windowStateKey(o))
			}
			path := filepath.Join(t.TempDir(), "shot.png")
			args := []string{"-page", fmt.Sprint(page), "-capture", path, "-width", "390", "-height", "796"}
			if err := run(args, io.Discard); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			cfg, err := png.DecodeConfig(f)
			if err != nil || cfg.Width != 390 || cfg.Height != 796 {
				t.Fatalf("page %d capture = %dx%d, err=%v", page, cfg.Width, cfg.Height, err)
			}
		})
	}
}

func TestInitialWindowControls(t *testing.T) {
	o, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []mygo.Display{
		{WorkArea: mygo.Rectangle{Width: 1536, Height: 864}, ScaleFactor: 1.25},
		{WorkArea: mygo.Rectangle{Width: 960, Height: 520}, ScaleFactor: 2},
	} {
		t.Run(fmt.Sprintf("%.0f%%", d.ScaleFactor*100), func(t *testing.T) {
			w, h := initialWindowSize(o, func() mygo.Display { return d })
			a := appearanceTestApp(t)
			applySampleAppearance(a)
			a.startAt(defaultPage)
			tt := titlebarTester(t, a, nil, float32(w), float32(h))
			for _, name := range []string{"最小化", "最大化", "关闭", "发送"} {
				info, ok := tt.AccessNamed(name)
				b := info.Bounds
				if !ok || b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > float32(w) || b.Y+b.H > float32(h) {
					t.Errorf("%s outside %dx%d: found=%v bounds=%+v", name, w, h, ok, b)
				}
			}
			if out := os.Getenv("MIO_CAPTURE_286"); out != "" && d.ScaleFactor == 1.25 {
				f, err := os.Create(out)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				if closeErr := f.Close(); err != nil || closeErr != nil {
					t.Fatalf("write screenshot: %v / %v", err, closeErr)
				}
			}
		})
	}
}

func noWindowSizingDisplay(t *testing.T) func() mygo.Display {
	t.Helper()
	return func() mygo.Display {
		t.Fatal("a sample or explicit size must not query the display")
		return mygo.Display{}
	}
}

func TestCaptureApp(t *testing.T) {
	a := newApp(newRouteTable())
	path := filepath.Join(t.TempDir(), "nested", "issue.png")
	if err := captureApp(a, 800, 600, path); err != nil {
		t.Fatalf("captureApp: %v", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if got, want := img.Bounds().Size(), (image.Point{800, 600}); got != want {
		t.Errorf("captured size = %v, want %v", got, want)
	}
	// The scaffold theme fills the window with its #0A0A0B ground, and the
	// card and text draw over it.
	r, g, b, alpha := img.At(1, 1).RGBA()
	if r>>8 != 0x0A || g>>8 != 0x0A || b>>8 != 0x0B || alpha>>8 != 0xFF {
		t.Errorf("corner pixel = %#04x %#04x %#04x %#04x, want #0A0A0BFF", r>>8, g>>8, b>>8, alpha>>8)
	}
	background := [4]uint32{r, g, b, alpha}
	other := false
	for y := 0; y < img.Bounds().Dy() && !other; y += 7 {
		for x := 0; x < img.Bounds().Dx(); x += 7 {
			pr, pg, pb, pa := img.At(x, y).RGBA()
			if [4]uint32{pr, pg, pb, pa} != background {
				other = true
				break
			}
		}
	}
	if !other {
		t.Errorf("captured image has only the background color")
	}
}

func TestCaptureDoesNotOpenWindow(t *testing.T) {
	// Capture mode returns without calling runWindow; if it tried to open a
	// window in a test this would block or panic instead of writing a file.
	a := newApp(newRouteTable())
	path := filepath.Join(t.TempDir(), "shot.png")
	if err := captureApp(a, 390, 844, path); err != nil {
		t.Fatalf("captureApp: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("capture file missing: %v", err)
	}
}
