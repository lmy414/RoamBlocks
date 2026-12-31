# render

Videos of [MyGo](https://github.com/egoist/mygo)'s native UI: a
composition is a view of package `ui` that shows the frame it is at,
following it as it follows signals, drawn on the GPU (Metal, Direct3D 11, Vulkan)
or the CPU, and encoded with the system's encoders, with sound, into MP4,
QuickTime or WebM; or into PNGs and JPEGs.

```go
import (
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

comp := render.Composition{
	Width: 1920, Height: 1080, FPS: 30, Frames: 90, Scale: 2,
	View: func(f render.Frame) {
		ui.Text("Hello").Style(s.FontSize(64), s.Opacity(func() float32 {
			return float32(f.Interpolate([]float64{0, 20}, []float64{0, 1}))
		}))
	},
}
err := render.Video(ctx, comp, "hello.mp4", render.Options{})
```

See [the documentation](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/render.md), and
`examples/render`.

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
