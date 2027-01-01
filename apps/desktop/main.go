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
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	// defaultWidth and defaultHeight match the 1440x900 design reference.
	defaultWidth  = 1440
	defaultHeight = 900
)

// desktopOptions are the command line flags of the desktop binary.
type desktopOptions struct {
	page      int
	pageSet   bool
	capture   string
	width     int
	height    int
	widthSet  bool
	heightSet bool
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "mio:", err)
		os.Exit(1)
	}
}

func parseOptions(args []string, stderr io.Writer) (desktopOptions, error) {
	var o desktopOptions
	fs := flag.NewFlagSet("mio-desktop", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.IntVar(&o.page, "page", defaultPage, "initial page, 1..18")
	fs.StringVar(&o.capture, "capture", "", "render one frame headlessly with ui.NewTester and write a PNG here (no window opens)")
	fs.IntVar(&o.width, "width", defaultWidth, "window or capture width in DIPs")
	fs.IntVar(&o.height, "height", defaultHeight, "window or capture height in DIPs")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: mio-desktop [-page 1..18] [-width N] [-height N] [-capture out.png]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if o.page < 1 || o.page > PageCount {
		return o, fmt.Errorf("page %d is outside 1..%d", o.page, PageCount)
	}
	if o.width <= 0 || o.height <= 0 {
		return o, fmt.Errorf("width and height must be positive, got %dx%d", o.width, o.height)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "page":
			o.pageSet = true
		case "width":
			o.widthSet = true
		case "height":
			o.heightSet = true
		}
	})
	return o, nil
}

// run either renders one page to a PNG with ui.NewTester (-capture) or opens
// the real native window. Capture mode never calls mygo.App.Run, never loads or
// writes the workspace file, and production mode never falls back to the
// Tester. Only an ordinary window launch attaches the workspace store (#130).
func run(args []string, stderr io.Writer) error {
	o, err := parseOptions(args, stderr)
	if err != nil {
		return err
	}
	a := NewApp()
	if o.capture != "" {
		applySampleAppearance(a)
		a.startAt(o.page)
		return captureApp(a, o.width, o.height, o.capture)
	}
	if !o.pageSet && !shellIsTestBinary() {
		if cfg, liveEnabled, liveErr := liveModeEnv(); liveEnabled {
			if liveErr != nil {
				return liveErr
			}
			client, err := miosvc.New(cfg.Port, cfg.Token)
			if err != nil {
				return err
			}
			if err := attachClientAppearance(a, cfg.ClientDir); err != nil {
				fmt.Fprintln(stderr, "mio: appearance:", err)
			}
			_ = attachLiveClient(a, client, cfg.ClientDir)
			return runWindow(a, o)
		}
	}
	if clientDir := strings.TrimSpace(os.Getenv("MIO_CLIENT_DIR")); clientDir != "" {
		if err := attachClientAppearance(a, clientDir); err != nil {
			fmt.Fprintln(stderr, "mio: appearance:", err)
		}
	}
	restored := false
	if path := workspaceDataPath(args); path != "" {
		st := attachWorkspaceStore(a, path)
		restored = st.Status().Loaded
		if msg := st.Status().LastError; msg != "" {
			fmt.Fprintln(stderr, "mio: workspace:", msg)
		}
	}
	if !o.pageSet && restored {
		// Ordinary launch: reopen the restored session/tool/task route without
		// calling startAt, so page samples never overwrite restored Demo state.
		// First launch without a file and explicit -page / -capture keep their
		// existing sample page entry.
		openRestoredWorkspacePage(a)
	} else {
		if o.pageSet {
			applySampleAppearance(a)
		}
		a.startAt(o.page)
	}
	return runWindow(a, o)
}

// runWindow opens the production native window with MyGo's own UI engine.
// Saved demo workspace changes are flushed synchronously before the window
// closes, when the app quits (OnQuit is the last synchronous hook when the
// system ends the session), and by the debounced writer during normal use.
func runWindow(a *App, o desktopOptions) error {
	flushed := false
	flush := func() {
		if flushed {
			return
		}
		if lc := liveFor(a); lc != nil {
			_ = lc.Close()
			flushed = true
			return
		}
		if err := flushWorkspaceOnExit(a); err != nil {
			fmt.Fprintln(os.Stderr, "mio: workspace:", err)
			return
		}
		flushed = true
	}
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { flush() })
	mygo.App.OnQuit(flush)
	mygo.App.WhenReady(func() {
		width, height := o.width, o.height
		if runtime.GOOS == "windows" {
			width, height = initialWindowSize(o, mygo.Screen.PrimaryDisplay)
		}
		maxSig := titlebarMaximizedSignal(a)
		liveRefreshed := false
		var w *mygo.Window
		w = mygo.NewWindow(mygo.WindowOptions{
			Title:             "Mio",
			Width:             width,
			Height:            height,
			MinWidth:          390,
			MinHeight:         480,
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    desktopTitleBarHeight,
			HideWindowButtons: true,
			StateKey:          windowStateKey(o),
			Content: ui.View(func() {
				if lc := liveFor(a); lc != nil {
					lc.SetPostMain(ui.Current().Post)
					if !liveRefreshed {
						liveRefreshed = true
						if os.Getenv(desktopupdate.InstallRootEnv) != "" && os.Getenv(desktopupdate.StartIDEnv) != "" {
							bindDesktopReleaseWindow(a, lc, func() { w.Close() })
						}
						lc.Refresh()
					}
				} else if st := workspaceStoreIfPresent(a); st != nil {
					st.setMainPost(ui.Current().Post)
				}
				drawWindowContent(a)
			}),
		})
		maxSig.Set(w.IsMaximized())
		w.OnMaximize(func() { maxSig.Set(true) })
		w.OnUnmaximize(func() { maxSig.Set(false) })
		w.OnClose(func(e *mygo.CloseEvent) {
			if st := desktopReleaseFor(a); st != nil {
				if st.phase == releaseGuarding || st.phase == releaseSwitching {
					e.PreventDefault()
					st.interrupt()
					return
				}
				st.stop()
			}
			flush()
		})
	})
	return mygo.App.Run()
}

// initialWindowSize fits only the ordinary Windows defaults. MyGo centers
// these outer dimensions on the primary work area and lets StateKey override
// them when a saved window exists. Leave positioning and restoration to MyGo.
func initialWindowSize(o desktopOptions, primaryDisplay func() mygo.Display) (width, height int) {
	if o.pageSet || o.capture != "" || o.widthSet || o.heightSet {
		return o.width, o.height
	}
	d := primaryDisplay()
	area := d.WorkArea // Windows already reports DIPs; do not divide by DPI again.
	if area.Width <= 0 || area.Height <= 0 {
		return o.width, o.height
	}
	// WorkArea dimensions are rounded to the nearest DIP. At fractional
	// pixel boundaries, leave one DIP when fitting to avoid rounding past
	// the physical work area when MyGo converts the size back to pixels.
	if d.ScaleFactor > 1 {
		area.Width = max(1, area.Width-1)
		area.Height = max(1, area.Height-1)
	}
	return min(o.width, area.Width), min(o.height, area.Height)
}

// windowStateKey returns StateKey "main" so normal launches remember the
// window's position and size. MyGo restores that saved state over
// WindowOptions.Width/Height, so an explicit -width or -height drops the state
// key and the requested size always takes effect.
func windowStateKey(o desktopOptions) string {
	if o.widthSet || o.heightSet {
		return ""
	}
	return "main"
}

// renderApp renders one frame of a without a window using ui.NewTester. It is
// the shared capture entry for every page branch and for tests.
func renderApp(a *App, width, height int) image.Image {
	tt := ui.NewTester(a.View, float32(width), float32(height))
	defer tt.Close()
	return tt.Image()
}

// captureApp renders a with ui.NewTester and writes it as a PNG. Parent
// directories are created when missing.
func captureApp(a *App, width, height int, path string) error {
	img := renderApp(a, width, height)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create capture directory: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create capture file: %w", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return fmt.Errorf("encode capture: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close capture file: %w", err)
	}
	return nil
}
