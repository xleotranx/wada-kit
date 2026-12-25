# Changelog

## v0.6.1 — 2026-12-25

### Changed

- Indirect Go dependencies refreshed (`github.com/ProtonMail/go-crypto` v1.5.2,
  `github.com/cloudflare/circl` v1.6.5, `github.com/klauspost/compress` v1.21.0,
  `github.com/ulikunitz/xz` v0.5.18, `golang.org/x/crypto` v0.62.0). MyGo
  (`v0.11.1`), the public Go API, and the settings schema are unchanged.

### Upgrade

Run `go get github.com/xleotranx/wada-kit@v0.6.1` and `go mod tidy`. No code or
settings changes are required.

## v0.6.0 — 2026-12-13

### Frame scheduling

- Added `Scope.PostBackground` for scoped UI updates with no automatic frame or fallback on hosts with an invalidation hook. Visible changes must explicitly request a frame. Use `PostQuiet` when listeners need a fallback.
- Explicit kernel invalidation cancels a pending quiet redraw timer. The default quiet delay remains 250 ms.

### Upgrade

Run `go get github.com/xleotranx/wada-kit@v0.6.0` and `go mod tidy`. Existing callers need no changes. MyGo and the settings schema are unchanged.

## v0.5.2 — 2026-12-12

### Fixed

- Closing the kernel during Setup now unwinds pending activations and prevents further setups. A first Close called from plugin teardown returns an error. Retry after teardown completes.
- A consumer whose required service is replaced during Setup now fails activation instead of retaining a stale service. Enable it again to use the replacement.

### Performance and verification

- Event dispatch avoids repeated listener copies during bulk disposal. Pipelines sort once on first use after registration changes. See [measurements](https://github.com/xleotranx/wada-kit/blob/v0.5.2/PERF.md) for workload-specific results.
- Added fuzz tests, lifecycle regression checks and [invariant models](https://github.com/xleotranx/wada-kit/blob/v0.5.2/docs/invariants.md).

### Upgrade

Run `go get github.com/xleotranx/wada-kit@v0.5.2` and `go mod tidy` in the consuming app. No public Go API, dependency or SQLite schema changes are required.

## v0.5.1 — 2026-12-12

### Fixed

- Plugins enabled during a provider's setup now wait for successful setup before using it as a required dependency. Failed providers leave dependents blocked.
- Services, extension points and pipelines preserve nil interface values.
- The desktop launcher starts with in-memory settings if reading the database fails and leaves unread settings untouched. The shell reports runtime save failures with a toast.

### Performance

- Inspector snapshots group registrations in one pass. Event dispatch avoids per-listener allocations, and scope disposal avoids unnecessary listener copies.
- Notes virtualizes long lists while keeping short lists on the direct rendering path.

### Upgrade

Run `go get github.com/xleotranx/wada-kit@v0.5.1` and `go mod tidy` in the consuming app. No public Go API, dependency or SQLite schema changes are required.

## v0.5.0 — 2026-12-12

### Removed

- Dropped the `github.com/oneo-me/onevra/source` dependency. The kit now depends
  only on `github.com/egoist/mygo` (plus `kernel`'s standard-library core).

### Added

- `native` now provides the warm theme (`LightTheme`, `DarkTheme`, `Theme`,
  `ApplyTheme`) and core UI controls directly on MyGo (`Button`, `ButtonVariant`,
  `ButtonPrimary`, `ButtonSecondary`, `ButtonGhost`, `Checkbox`, `Switch`,
  `SwitchOptions`, `TextBox`, `TextBoxOptions`, `Popover`, `DialogPanel`,
  `DialogOptions`, `Toasts`, `ToastOptions`, `ToastPlacement`, `ToastInfo`,
  `ToastSuccess`, `ToastWarning`, `ToastError`), keeping the settings schema and
  color palette unchanged.
- `THIRD_PARTY_NOTICES.md` documenting the Lucide SVG icons embedded for toast
  and settings icons.

## v0.4.1 — 2026-12-12

### Changed

- MyGo v0.10.0 → v0.11.1. The kit needed no code changes, and its Go API and
  settings schema are unchanged. Apps inherit MyGo 0.11's behavior:
  - Chosen rows in an unfocused `List`, `Table` or `Outline` render in
    `SurfacePressed` gray rather than the accent, so accent-colored row text
    should test `row.Emphasized()` / `ListState.Emphasized(c)` (or set
    `ListState.KeepAccent` for lists whose keys another control takes).
  - Chaining `Element.Key` after state-reading calls (`Local`, `Clicked`,
    `Hovered`, `FocusBind`, `OnUnmount`, `ContextMenu`) or children panics in
    `ui.Tester` and logs in apps.
  - `Element.AutoFocus` takes optional `ui.FocusOptions`; Space activates
    focused buttons on key up; disabled elements show their tooltips.
- Indirect Go dependencies refreshed (`golang.org/x/crypto`, `golang.org/x/image`,
  `golang.org/x/net`, `golang.org/x/sys`, `golang.org/x/text`), and pinned
  `golangci-lint` bumped `v2.15.0` → `v2.16.0` (built with `GOVERSION`).

## v0.4.0 — 2026-11-28

### Added

- `shell.WebView` navigates: `LoadURL`, `GoBack`, `GoForward`, `CanGoBack`,
  `CanGoForward`, `URL`, `Title` and `OnChange`, over MyGo's `Page`. A page can show
  any address as a page of its own instead of inside an iframe of a local file, so
  sites that refuse framing load and the real address and title are known. The
  shell tracks the title (MyGo only reports it) and keeps it off the window's.
  `kittest.WebView` fakes a history (`History`, `At`, `URLs`, `PageTitle`,
  `LoadURLErr`) and `Navigate` for a page that moves itself.

### Upgrading

- Apps with their own `shell.WebView` implementations must add the new methods;
  apps that only use `Host.NewWebView` need no changes.

### Changed

- MyGo v0.7.4 → v0.10.0. The kit needed no code changes, but apps inherit 0.8–0.10's
  behavior: inactive windows fade the accent to gray, `Opacity` fades an element
  and its children as one, and presses and drags follow only the primary button.
  `HandleInput` now receives every key, so handlers that react to any key also
  fire on Shift; check `ev.Key != ui.KeyUnknown`. Handlers should return false
  for keys they don't use, or Alt stops opening the menu bar on Windows and Linux.
- Onevra v0.2026.13 → v0.2026.19. The kit needed no code changes and passes
  `make check` and `go build ./...`.

## v0.3.1 — 2026-11-07

### Added

- Extension guide and runnable headless two-plugin notebook example covering
  services, topics, pipelines and points, with deterministic integration tests
  for preparation, rejection, ordering and plugin disposal/recovery.

### Fixed

- Manifest dependency slices are copied at installation and in status/diagnostic
  snapshots, so changes to caller-owned slices cannot alter the installed graph.
- Events deliver nil interface payloads without incorrectly failing the receiving
  plugin; typed nil pointer payloads retain their dynamic types.
- Manifest `Provides` and `Requires` reject non-service declarations during
  installation instead of accepting invalid dependencies. Non-nil key pointers
  are snapshotted as values; nil key pointers return validation errors. Plugins
  using custom name-only values must declare the corresponding `kernel.Key[T]`
  instead.

## v0.3.0 — 2026-11-07

### Added

- Consumer guide, independent app creation command, and compiled starter with
  async document scopes, retry, saved selection and deterministic lifecycle tests.
- External consumer verification now exercises the generated starter and its gate.

### Changed

- **Breaking behavior:** shell navigation ignores unknown page IDs. Startup and
  page removal select the effective default/fallback and emit PageChanged; an
  empty ID means no page remains. Consumers that used ShowPage for arbitrary
  routing must contribute the page first. Consumers should handle initial and
  fallback events as well as explicit navigation. This release uses a minor
  version bump under the v0 compatibility policy.

## v0.2.0 — 2026-11-05

### Added

- `Manifest.Restart` lets a plugin declare a bounded restart policy or explicitly
  opt out of a kernel-wide policy. Policies are copied at installation; each plugin
  keeps its own restart budget and time window.

### Changed

- **Breaking behavior:** the shell no longer automatically restarts every plugin
  up to three times per minute. Plugins stay failed by default. To restore that
  behavior for a plugin whose Setup and cleanup are safe to repeat, set its
  manifest's `Restart` to `&kernel.Restart{Max: 3, Within: time.Minute}`. Review
  side effects and dependent reactivation before opting in. Direct kernel hosts
  can still explicitly set `Options.Restart`; nil manifest policies inherit it.

### Fixed

- Failed `Kernel.Install` batches now discard all newly added plugin records,
  preserving earlier installations and allowing a corrected retry. Rollback also
  runs before a strict-mode panic propagates.
- In non-strict mode, plugin factory and manifest panics return installation
  errors or fail reactivation instead of escaping the kernel's recovery boundary.
  Reactivation failures retain panic diagnostics, leave dependents blocked, and
  permit an explicit retry without repeatedly restarting failed construction.
- Restart policies with a nonpositive count or time window now disable automatic
  restart, preventing malformed windows from bypassing the restart budget.
- Close prevents new activation and cancels every active plugin lifetime before
  invoking disposers, so cleanup can observe cancellation across dependencies.
  Install and Start now reject a kernel that was closed before startup.
- In non-strict mode, Close returns attributed disposer panics alongside worker
  and settings errors while continuing cleanup. Blocking resource cleanup remains
  supported through tracked Spawn workers; synchronous OnDispose callbacks must
  return promptly and cannot be interrupted by Close's context.
- Disposed contexts can no longer register services or poison a newer activation's
  Setup. A Setup that disposes its own context is rejected rather than marked active.
- Contributions register cleanup before notifying PointChanged listeners, so
  immediate callbacks that dispose their owner cannot leak entries or reserve IDs.
- Disposed callers cannot start events or pipelines; pending pipeline commits also
  expire with the caller's scope. Disposal during a stage aborts the run, and
  disposal during a commit prevents later commits.
- Direct disposal of an active plugin root now stops that activation as failed
  and blocks its required dependents, instead of withdrawing services while
  leaving consumers active. This does not schedule automatic restart; use child
  scopes for local work and Kernel.Enable/Disable for normal plugin management.

Settings formats and dependencies are unchanged. See the
[v0.2 upgrade guide](docs/upgrading-v0.2.md) for consumer changes.

## v0.1.2 — 2026-11-04

### Added

- `Options.Capture` lets a host render the window. The shell implements
  `Capture() ([]byte, error)` as an optional method on its host, so a plugin
  finds it with a type assertion and a kit without it still compiles. Wada
  Terminal uses it for `wada-terminal shot`.

### Changed

- MyGo v0.7.1 → v0.7.4: an idle macOS window wakes far less, terminals draw
  block sextants and themed scrollbars, and `terminal.Options.ScrollMultiplier`
  sets the wheel's distance.

The Go API is otherwise unchanged; the new method is optional.

## v0.1.1 — 2026-10-31

### Added

- MIT license for the kit source and reference app.
- Public module setup instructions requiring no GitHub credentials.

### Fixed

- Pin `golang.org/x/net v0.62.0`, which addresses GO-2026-6860 and GO-2026-6866.
  Its minimum dependency also selects `golang.org/x/term v0.47.0`.

The Go API and runtime behavior are unchanged.

## v0.1.0 — 2026-10-30

### Added

- Independently versioned desktop kit with plugin kernel, native window shell,
  palette, settings, plugin diagnostics, test harnesses and Notes reference app.
- Standalone CI, consumer smoke checks, and documented maintenance and releases.

The API is unchanged by extraction. This v0 release does not yet promise v1
compatibility; breaking changes require a minor bump and consumer upgrade notes.
