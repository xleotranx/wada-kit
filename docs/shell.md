# Shell and the kit's plugins

Declared in `contract/shell` and `contract/settings`; implemented by `shell`, and by
the `settings` and `inspector` plugins. The model and rules of plugins are in the
[kernel note](kernel-api.md).

## Running an app

An app's main calls `shell.Run` with its `shell.App` and its plugins:

```go
shell.Run(shell.App{
	Name: "Notes", Folder: "wada-kit-notes", Env: "NOTES",
	Width: 900, Height: 640, MinWidth: 600, MinHeight: 400,
}, newNotes, inspector.New, settings.New)
```

- `Name` ends the window title, as "Page — Name".
- `Folder` names the data folder in the user's config directory
  (`~/Library/Application Support/<Folder>/`); a development run (`go run`,
  `mygo dev`) keeps its data in `<Folder>-dev/`. Run refuses an App without a Name,
  or whose Folder is not one plain folder name (no separators, `.` or `..`).
- `Env`, when set, prefixes the environment variables Run reads:
  `<Env>_DATA_DIR` overrides the data folder; `<Env>_STRICT=1` re-panics plugin
  failures; `<Env>_CAPTURE=/path.png` writes a screenshot after startup
  (`<Env>_CAPTURE_WAIT`, default 4s) and quits; `<Env>_APPEARANCE=light|dark` fixes
  the palette without saving it.
- `Width` and `Height` size the window the first time it opens; `MinWidth` and
  `MinHeight` bound it. The frame is restored from then on (`StateKey: "main"`).
- `Menus` are the menus between the app menu and Window, in order.

`shell.New` builds the same shell without a window, for tests and benchmarks: its
`Options` take the Name and Menus, and the kernel's Post, Invalidate, Store and
Strict. `Run` posts with `mygo.App.WhenReady`, which runs a closure on the main
thread without drawing a frame, and gives the kernel the window's `Invalidate`, so
the kernel decides which posts draw a frame (see the kernel note's Threading).
Commands chosen from the menu bar or a system-wide shortcut run in a post that
draws one.

The shell does not automatically restart plugins by default. A plugin that can
safely repeat Setup after a runtime failure opts in through its manifest, for
example `Restart: &kernel.Restart{Max: 3, Within: time.Minute}`. The policy is
copied at installation; both limits must be positive. A restart creates a fresh
plugin and repeats Setup, without replaying the failed callback or user operation.
A toast says "<Title> restarted after an error" for an opted-in restart and
"<Title> stopped working" once the plugin stays Failed; Settings → Plugins shows
it as Restarting or Stopped with the error. A stopped plugin can be enabled again.

### Upgrade from v0.1

See the [v0.2 upgrade guide](upgrading-v0.2.md) for the API and behavior changes.

v0.2 changes this behavior: v0.1 shells implicitly restarted every plugin
up to three times per minute. Review each plugin's Setup, cleanup, workers and
external side effects before opting in. Dependents are also set up again when a
restarted provider returns. Leave restart unset when that is unsafe. Hosts using
the kernel directly may retain an explicit `Options.Restart` default; an individual
plugin can override it, including disabling it with `&kernel.Restart{}`.

### Shutdown

The native host calls Close with a three-second context. The kernel first prevents
activation and cancels all plugin lifetimes, then runs UI disposal, waits for
tracked workers, and flushes settings. Recovered disposer failures and unfinished
workers are reported by Close and logged by the host. OnDispose callbacks must
return promptly: the timeout bounds worker waiting and is passed to the final
settings save, but cannot interrupt synchronous UI cleanup. Use tracked Spawn
workers for blocking resource cleanup; see the kernel API's Blocking cleanup
section. A timeout reports incomplete shutdown; it does not kill a worker.

## Window

`shell` is the window host. It creates the kernel, opens the settings store, builds
the window and menu bar, and every frame draws what plugins contribute. It contains
no feature. Its own plugin (`shell`, locked) provides `shell.HostKey` and
`kernel.InspectorKey`.

| Point | Drawn |
|---|---|
| `shell.Pages` | the main area, one page at a time; the lowest Order is the default |
| `shell.Strip` | views across the title strip, after the window controls |
| `shell.TitleBar` | items at the end of the title strip |
| `shell.Overlays` | above everything (dialogs) |

The title strip, on `StripBg`, holds the strip views in a row after the window
controls (one with `Grow` takes the remaining width), then the title-bar items. It
drags the window where nothing in it takes the mouse. Without a strip view it shows
the page's `Title` instead. Below it the page fills a panel on `PanelBg`, inset 8 px
with a 12 px radius. The window title follows the page's `Title`.

The window is created transparent. `shell.Host.Backdrop()` (the shell's `backdrop`
setting) says what shows behind the strip and the panel:

- `clear` (the default): the desktop as it is. The window reports no material then,
  so the shell tells the palette with `native.SetClearWindow`, and `PaletteFor`
  makes `StripBg` and `PanelBg` veils of the background and `DrawerBg`, `Hover` and
  `ActiveTab` tints.
- `frosted`: the platform's under-window material, blurred. `ui.Context.Vibrancy()`
  reports it, and `PaletteFor` clears `StripBg`, veils `PanelBg` and `ActiveTab`, and
  tints `DrawerBg` and `Hover`.
- `solid`: the opaque palette.

Whenever `StripBg` is not opaque the root draws no background. `Bg` stays solid for
cards, bubbles and inputs. The `appearance` setting is System, Light or Dark (the
default).

`shell.Host.ShowPage` ignores unknown IDs. Startup selects the lowest-order page.
When the selected contribution disappears, the shell selects the lowest-order
remaining page, or an empty ID when none remain. `Host.Page` and `PageChanged`
report that selection; startup and fallback emit changes too. Plugin activation
and removal reconcile selection before reporting plugin status; scoped page
contribution changes reconcile in their queued `PointChanged` notification.
Rendering itself performs no navigation mutation.

Every render, command and title callback runs through `kernel.Invoke`, so a panic
fails its owning plugin and blocks its dependents. The plugin stays stopped unless
it has opted into automatic restart or the user enables it again.

Commands with a `Menu` appear in the menu bar under that name, in the order of
`App.Menus` (File, View, Help without it), and the menu owns their first shortcut.
File is followed by the standard Edit menu, View ends with the developer tools, and
Window comes last. Other shortcuts are window shortcuts. The menu is rebuilt
whenever plugins change state and whenever the commands change, as when a plugin
contributes one from a scope it opens later.

A command's `Global` keys work while the app is in the background too. In the
running app the shell binds them through `mygo.GlobalShortcut` for as long as a command
asks for them, lets them go when none does and when it closes, and runs the command
on the UI thread when they are pressed. Keys another app holds stay unbound; the
shell says so once in a toast, until no command asks for them.

`shell.Host` gives plugins the window services they need: show a page, toasts,
clipboard, opening links, desktop notifications (`Notify`), whether the window is
in front (`Foreground`), hiding the window and bringing it back to the front
(`SetHidden`, as while capturing the screen behind it) and the app's data folder (`DataDir`, where `settings.db`
lives; a plugin names its files after its ID; empty in tests) and web pages beside the
native controls (`NewWebView`, a `shell.WebView` over a `mygo.WebView` of the window,
which the plugin places with `Show`, loads, zooms, evaluates scripts in, captures and
closes; `shell.ErrNoWebViews` in tests, where `kittest.Host.Web` makes fakes). A page
loads a local file (`LoadFile`) or goes to an address (`LoadURL`) as a page of its own,
so sites that refuse to be framed still show. It moves through its history (`GoBack`,
`GoForward`, `CanGoBack`, `CanGoForward`) and reports the address it shows (`URL`) and
its `<title>` (`Title`, which the shell tracks and keeps off the window's own title).
`OnChange` calls back, on any goroutine, after the page goes elsewhere, by a link or a
redirect too, or renames itself; the plugin posts to the UI thread with `Scope.Post`
and reads `URL` and `Title` there. The fake keeps a history of its own: `LoadURL`, the
history buttons and `Navigate`, which stands for a link the page followed, move it at
once and call the listeners before they return. A clicked notification
brings the window to the front, then its ID is emitted on `shell.NoticeClicked`. The
app's notifications are cleared when it becomes active. On macOS they need a
packaged app (`mygo dev` or `mygo build`); under `go run` nothing is shown.

## Palette

`native.PaletteFor` is where every color comes from: the theme's colors, the strip,
panel and drawer, tints for hover and the active tab, the project colors, and the
inks and the redaction block for marks drawn on pictures, which stay the same in both
themes because they become the picture's pixels. An
app's test calls `kittest.ColorsStayInThePalette` on its tree, which fails on a
`ui.Hex` or `ui.RGBA` outside the kit's `native/palette.go`.

## Settings

If opening or loading the settings database fails, `shell.Run` starts with
in-memory settings and warns the user. It leaves unread values on disk untouched.
Hosts using `shell.New` directly still receive load errors from `Start`.
The shell shows a toast when a runtime save fails. The kernel retries unsaved
changes with the next save or at shutdown.

`plugins/settings` contributes the settings page and "Settings…" (⌘,). It lists
`settings.Sections` entries in order in a navigation column and renders only the
selected section in a separately scrolling detail pane. If that section disappears,
it shows the first available section. It adds its own Appearance and Plugins
sections; appearance offers System, Light and Dark, each drawn as a small window in
that theme (`native.PaletteOf`): the strip with a project's tabs over the panel,
System half of each, and a Window background choice of Clear, Frosted or Solid. The
plugin list groups Optional features above Required plugins, preserving installation
order within each group. Optional features have switches to turn them on and off
through `shell.Host`; required plugins have a Required badge.

## Plugin diagnostics

The `inspector` plugin adds View → Plugin diagnostics and a button in Settings.
Its read-only page lists every installed plugin. Expanding one shows required
service providers, missing requirements, owned registrations, scope and worker
counts, the time its callbacks took on the UI thread (in all, how many, the
slowest), its recent restarts, and any failure and recovered panic stack. It uses the public
`kernel.InspectorKey` service and shell page contributions.
