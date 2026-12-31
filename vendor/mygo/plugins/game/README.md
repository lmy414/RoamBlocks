# game

What games need beyond what apps do, for [MyGo](https://github.com/egoist/mygo),
opt-in: MyGo is an app framework.

- `game.View` runs a game's loop in a native UI element, in fixed steps
  with the player's input, `game.Camera` looks at its world, and
  `game.IntegerFit` shows a canvas of pixel art pixel-perfect at any size.
- `gamepad` reads game controllers in one standard layout, on macOS
  (GameController.framework), Windows (XInput), Linux (evdev) and in
  browsers (the Gamepad API).

```go
import "github.com/egoist/mygo/plugins/game/gamepad"

for _, pad := range gamepad.Pads() {
	s := pad.State()
	x, y := s.LeftStick()
	move(x, y)
}
```

See [the documentation](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/game.md).

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
