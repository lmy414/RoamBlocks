# lottie

[Lottie](https://airbnb.io/lottie/) animations for
[MyGo](https://github.com/egoist/mygo) apps of native UI: a subset of
Lottie JSON whose shape and solid layers and precompositions, with the
null layers and parents that place them, MyGo draws itself, with
`ui.Painter` on ui's public API, and plays. It is all Go, with no
renderer or native library of its own.

```go
import "github.com/egoist/mygo/plugins/lottie"

animation, err := lottie.Load(data)
if err != nil {
	return err
}
player := animation.NewPlayer(lottie.PlayerOptions{Loop: true})
// Keep player in your view's state, then in the view:
lottie.View(player).Label("Saved").Style(s.Width(200), s.Height(200))
```

See [the documentation](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/lottie.md), with the subset
it plays, and `examples/lottie`.

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
