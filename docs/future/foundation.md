# dfx2 foundation: remaining integration work

The application/window runtime, synthetic mixer and webview integration arcs are accepted. Built contracts live in [runtime.md](../current/runtime.md), [ui.md](../current/ui.md) and [webview.md](../current/webview.md). The [webview stage 4 record](../../evidence/webview-integration/stage-4.md) preserves validation, accepted limits and deferred findings. The fulfilled integration spec and work order are retired; git history retains them. This document holds the remaining planning questions, not a new implementation order.

## Examples before Sessionmixer

The [first pass](example-ports.md) covered counter, composition, faders and meters. The [second pass](example-ports-extended.md) exercises more of the UI before device integration. [Actions](../../evidence/example-ports/stage-4.md), [dash](../../evidence/example-ports/stage-5.md), [scrolling and the file tree](../../evidence/example-ports/stage-6.md), [combos and named workspace views](../../evidence/example-ports/stage-7.md), [text entry and editing](../../evidence/example-ports/stage-7.md#stage-72-text-entry-and-editing), [horizontal sliders and continuous zoom](../../evidence/example-ports/stage-7.md#stage-73-horizontal-sliders-and-continuous-zoom) and [custom drawing](../../evidence/example-ports/stage-7.md#stage-74-custom-drawing) are accepted with their recorded limits. [Menus](example-ports-extended.md#stage-75-menus) remain in the workspace. [Node canvas](example-ports-extended.md#stage-8-node-canvas) follows workspace.

## Sessionmixer integration plan

After the examples, scope a parallel, read-only frontend inside Sessionmixer before enabling hardware edits. Use the synthetic result to identify one real strip and its data source. The discussion should establish:

- Which real Sessionmixer device/controller path supplies gain, mute and meters for the first strip.
- How to read gain and meter data without startup or interaction writing hardware, including avoiding initialization helpers that perform writes. Hardware acknowledgments, pending commands and rejection belong to the later editable slice.
- What that strip needs from the existing immediate-mode controls, and whether a browser view is useful in the first slice.
- How to test it with and without connected hardware, keeping device failures separate from framework lifetime failures.

Keep the existing application's hardware dependencies separate from dfx2's no-cgo guarantee. Application values and commands remain independent of rendering and HTTP. Shared workers belong to the application, and closing a view does not own or stop the controller. Device-specific units, taper, ganging, production meter ballistics and hardware acknowledgment belong to Sessionmixer. Expand only after this slice feels right; source compatibility with dfx or dfw is not required.

## Deferred capabilities

Native/browser composition within one window, arbitrary JavaScript evaluation or RPC, public readiness callbacks, persistent/shared browser profiles, browser recovery, authentication UI, downloads, permission-granting APIs, service workers, iframe hosting and broad external-site compatibility remain outside the built webview contract. Require an actual consumer and an explicit policy before adding them. External-client tokens, separate cookie sessions or cookie-less loopback access also remain separate access-policy work.

In-process streaming and precise fetch-abandonment cancellation remain unsupported; loopback is the explicit alternative where its contract supplies the needed facilities. WebSocket integration needs a separate ownership contract. Generated TypeScript and tray/discovery conveniences wait for a product need.

GPU rendering, grids, menus/dialogs/docking, the full widget library, persistent window state and macOS remain future work. Begin with the demonstrated Linux/Windows amd64 paths. Additional targets need their own evidence. [Text fields](../current/ui.md#text-fields) support composition, selection and caret movement. Input methods with candidate lists and caret placement at fractional display scales on Windows still need [native validation](../../evidence/example-ports/stage-7.md#known-limits-72). Accessibility integration and mixed DPI remain open.

The example-port draft includes the existing [visual](roadmap/improve-fader-appearance.md) and [input](roadmap/support-mouse-wheel-fader-edits.md) follow-ups for fader appearance and mouse-wheel editing. Native text engines, full color-font coverage and general interpolation helpers wait for demonstrated need; current text behavior and cache-pressure costs are in [ui.md](../current/ui.md).

Known browser risks and accepted defects are recorded in [webview.md](../current/webview.md) and the [roadmap](roadmap/). The Linux signal and child-exit investigations stay monitored compatibility risks, not prerequisites to restart before Sessionmixer planning. A successful audition or a temporary mixed-library comparison is not proof that those risks were fixed.
