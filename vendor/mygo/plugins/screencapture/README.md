# screencapture

Screenshots of displays and windows, and recordings of them as frames,
for [MyGo](https://github.com/egoist/mygo) apps: ScreenCaptureKit on
macOS, Windows.Graphics.Capture on Windows, and xdg-desktop-portal with
PipeWire on Linux. It is all Go.

```go
import "github.com/egoist/mygo/plugins/screencapture"

img, err := screencapture.Capture(ctx, screencapture.Source{}, screencapture.Options{})

rec, err := screencapture.Record(ctx, screencapture.DisplaySource(display.ID), screencapture.Options{FrameRate: 30})
for f := range rec.Frames() {
	encode(f.Image, f.Time)
}
```

`go test ./plugins/screencapture` with `MYGO_SCREENCAPTURE=1` captures
the real screen, and writes what it took to `MYGO_SCREENCAPTURE_OUT`.

See [the documentation](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/screencapture.md), and
`examples/screencapture`.

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
