# permissionflow

The permissions the system keeps for the user to give, such as
Accessibility, Screen Recording and the microphone, for
[MyGo](https://github.com/egoist/mygo) apps: checked, asked for with the
system's prompt, and a guide to System Settings. On macOS 27.3 and later
a panel beside the window shows how to add the app with **+**. On earlier
versions the user drags the app from the panel into the list.
The plugin is all Go.

```go
import "github.com/egoist/mygo/plugins/permissionflow"

st, err := permissionflow.Check(permissionflow.Accessibility)
if err == nil && st != permissionflow.Granted {
	st, err = permissionflow.Guide(ctx, permissionflow.Accessibility, permissionflow.GuideOptions{})
}
```

See [the documentation](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/permissionflow.md), and
`examples/permissionflow`. It follows
[PermissionFlow](https://github.com/jaywcjlove/PermissionFlow)
(MIT, © 小弟调调, see [NOTICE.md](NOTICE.md)).

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
