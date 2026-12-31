package main

import (
	"errors"
	"flag"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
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
