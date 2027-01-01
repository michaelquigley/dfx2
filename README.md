# dfx2

**Desktop apps in Go. Hold the C.**

dfx2 is a Go framework for desktop applications. It draws native user interfaces itself, with an immediate-mode API, and shows web interfaces in the system webview, all without cgo. It is the successor to [dfx](https://github.com/michaelquigley/dfx) (immediate-mode UI on Dear ImGui) and [dfw](https://github.com/michaelquigley/dfw) (native windows for Go HTTP apps), and builds on [df](https://github.com/michaelquigley/df).

## Status

The root module contains the portable application/window lifecycle core, a controllable fake backend, and Linux/amd64 GTK 3 and Windows/amd64 Win32 backends. Both backends have passed native scripts and manual auditions; the [final validation record](evidence/foundation/stage-4.md) retains commands, host details and limitations. The [lifetime example](examples/lifetime/README.md) opens independent blank windows with worker-updated titles and demonstrates both application modes. Builds use `CGO_ENABLED=0`; platform libraries initialize inside `Run`. Other targets return `ErrUnsupportedPlatform`. Built behavior is in [runtime.md](docs/current/runtime.md).

The `ui` package draws immediate-mode text, measured rows and columns, animated meters, faders, sliders, checkboxes, buttons, combos and text fields on the CPU with pure-Go text. Linux presents through GTK/Cairo; Windows presents through GDI and continues bounded dispatch during size/move loops. The accepted [synthetic mixer](examples/mixer/README.md) demonstrates two windows over an application-owned model with ordered commands and pending-value reconciliation. Both hosts passed automated and manual auditions; the two later input-deferral fixes have portable-test and cross-build coverage. Real Windows DPI transitions remain untested, and the Windows CPU counter did not reliably distinguish drawing from idle in the synthetic mixer run. [ui.md](docs/current/ui.md) describes built behavior; the [stage 4 record](evidence/synthetic-mixer/stage-4.md) carries acceptance, validation revisions and remaining limits.

Run [`dfx2_example_workspace`](examples/dfx2_example_workspace/README.md) to try named views, keyboard shortcuts and menus in one window. Edit text in Editor, zoom and scroll a custom drawing in Viewer, or change the volume in Settings. The [workspace validation record](evidence/example-ports/stage-7.md) covers all five accepted increments on Linux and Windows.

Run [`dfx2_example_nodecanvas`](examples/dfx2_example_nodecanvas/README.md) to navigate, rearrange, adjust and connect a small signal graph. The [stage 8 record](evidence/example-ports/stage-8.md) covers its accepted navigation on Linux and Windows, and the new controls and connections validated on Linux and awaiting Windows validation.

The `webview` package opens browser windows beside native ones, in explicit in-process, owned loopback or attached-URL modes, with the finite in-process HTTP adapter and the owned loopback server ([webview.md](docs/current/webview.md)). Linux/amd64 hosts them in the system WebKitGTK 4.1, loaded only when the first browser window opens; the [webview example](examples/webview/README.md) auditions them. Windows/amd64 hosts them in the system WebView2 Runtime, with the pinned loader embedded in the executable. Stage 3 is accepted, with its coverage limits and deferred findings recorded in the [stage 3 record](evidence/webview-integration/stage-3.md). Stage 4, a native window and a browser view over one model in the [mixer](examples/mixer/README.md#mixed-views--browser), has passed Linux and Windows automated auditions and operator manual checks, and is accepted at `a889a10` with the recorded coverage limits and deferred findings ([stage 4 record](evidence/webview-integration/stage-4.md)). Other targets refuse browser content. The design work lives in [`docs/future/`](docs/future): start with [direction.md](docs/future/direction.md). Experiments live in [`experiments/`](experiments), each its own Go module.


## Build and run

With Go and the platform runtime libraries installed:

```sh
make
mixer -controls
```

`make` installs the root module's examples into `GOBIN` (or `GOPATH/bin` when unset) with `CGO_ENABLED=0`. Put that directory on `PATH`. `make test` runs tests and vet; `make clean` cleans the root packages and removes the installed `mixer`, `lifetime`, `webview`, `dfx2_example_counter`, `dfx2_example_composition`, `dfx2_example_faders`, `dfx2_example_meters`, `dfx2_example_actions`, `dfx2_example_dash`, `dfx2_example_filetree`, `dfx2_example_workspace` and `dfx2_example_nodecanvas` examples. See the [mixer README](examples/mixer/README.md) for platform prerequisites and audition controls.
