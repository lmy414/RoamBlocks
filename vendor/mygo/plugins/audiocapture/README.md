# @mygo-plugins/audiocapture

High-performance, zero-cgo native audio recording and system audio capture for
MyGo applications (desktop, browser, and mobile).

## Go (Native UI & Backend)

No `mygo.Use` is needed when calling from Go:

```go
import "github.com/egoist/mygo/plugins/audiocapture"

// 1-liner: record speech directly to WAV (16 kHz mono, Whisper-ready)
res, err := audiocapture.RecordToWAV(ctx, "voice.wav", audiocapture.Options{
    Format:   audiocapture.PresetSpeech,
    HighPass: true,
})

// 1-liner: record directly into *audio.Sound and play back
sound, err := audiocapture.RecordToSound(ctx, audiocapture.Options{
    Format: audiocapture.PresetStudio,
})
sound.Play()
```

## WebView (`@mygo-plugins/audiocapture`)

Register the Go plugin before `App.Run`:

```go
mygo.Use(audiocapture.Plugin)
```

Then import from TypeScript:

```ts
import { listDevices, startCapture, recordToFile, PRESETS } from "@mygo-plugins/audiocapture";

const devices = await listDevices();
const session = await startCapture({ ...PRESETS.speech, highPass: true });
session.onLevel((lvl) => console.log(lvl.rmsDB));
for await (const chunk of session) {
  // chunk.pcm16 is Int16Array; chunk.float32() returns Float32Array
}
```

See [docs/plugins/audiocapture.md](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/docs/plugins/audiocapture.md) for the full guide.

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>
