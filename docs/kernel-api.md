# Kernel API

`kernel` is the plugin core: plugin lifecycle, scoped and reversible
registration, services, events, pipelines, extension points, commands, background
tasks and settings. It imports only the standard library and knows no feature or UI.
Signatures and exact behavior are documented in the package itself; this note gives
the model and the rules.

## Layers

```text
an app's main        composition: shell.Run with the app's plugins
an app's plugins     every feature; the kit's plugins/* are some of them
shell                the window host: kernel, settings store, layout, menus, shortcuts
contract/*           declarations shared between plugins (an app adds its own)
kernel               plugin core, standard library only
```

A contract package (`contract/<name>`, in the kit or an app) holds only
declarations: types, interfaces and the `Key`, `Topic`, `Pipeline` and `Point`
values plugins use to extend or consume a capability. No implementation, no state.

Import rules, enforced by depguard in the kit's and the app's `.golangci.yml`:

- `kernel` imports only the standard library.
- `contract/*` imports `kernel`, other contracts and MyGo `ui`.
- `shell` imports `kernel`, `contract/*`, `native` and MyGo; never a plugin.
- A plugin imports `kernel`, `contract/*`, `native` and MyGo; never another
  plugin and never `shell`.
- Only an app's main imports plugin packages and `shell`.
- Nothing in the kit imports an app.

## Concepts

| Concept | What it is | Many or one |
|---|---|---|
| `Plugin` | `Manifest()` plus `Setup(*Context) error` | — |
| `Factory` | `func() Plugin`: what `Install` takes; it makes a new plugin for each activation | one per installed plugin |
| `Context` | one plugin's handle and the root `Scope` of its registrations | one per active plugin |
| `Scope` | a lifetime whose registrations, workers and posts end together | any number (`NewScope`) |
| `Key[T]` | a service: `Provide`, `Require`, `Use` | exactly one provider |
| `Topic[T]` | an event: `On`, `Emit` | many listeners |
| `Pipeline[T]` | ordered transforms over a value: `Transform`, `Run`; each prepares the value and returns what it would change as a commit, which `Run`'s caller applies once the whole chain succeeds | many transforms |
| `Point[T]` | a collection of entries: `Contribute`, `Items`, `Invoke` | many entries |
| `Commands` | the kernel's own `Point[Command]`: title, menu, accelerators, a system-wide shortcut, run | many |
| `Task` | a replaceable background job (`Go`); stale results are dropped | — |
| `Settings`, `Setting[T]` | JSON values namespaced to the plugin; `Setting.Get` keeps what it decoded until a setting changes | one namespace per plugin |

Anything with many contributors is a `Point`; a `Key` has one provider.
The [extension guide](extensions.md) explains when to choose each mechanism and
walks through a tested two-plugin example.

`Emit` delivers payloads synchronously in subscription order, including nil
interface payloads (for example, `nil` on a `Topic[error]`). A typed nil pointer
held in an interface keeps its dynamic type. Services, point entries and
pipeline stages also preserve nil interface values. A registered nil service
returns `(nil, true)` from `Use`.

## Manifest

- `ID` matches `[a-z][a-z0-9-]*` and prefixes every entry the plugin contributes
  (`notes.new`, `settings.page`). `kernel` and `app` are reserved; entries the
  host contributes through the `Kernel` itself start with `HostPrefix` (`app.`).
- `Provides` lists the keys Setup must provide; `Requires` the keys that must have a
  provider before Setup runs. Requirements are keys, not plugin IDs: a plugin that
  requires `shell.HostKey` doesn't care which plugin provides it.
  Both lists accept `Key[T]` values or non-nil pointers to them. Install rejects
  topics, pipelines, points, name-only declarations and unnamed or nil keys.
  Install copies both dependency slices and snapshots pointer keys as values.
  The manifests returned by `Plugins`,
  `Inspect` and `PluginsChanged` have independent dependency slices too; editing
  them cannot change the installed dependency graph.
- `Locked` plugins can't be disabled. `DefaultOff` plugins start disabled until the
  user enables them once.
- `Restart` is an optional `*Restart` policy, copied at Install. Nil inherits
  `Options.Restart` (zero by default); `&kernel.Restart{}` explicitly disables
  automatic restart. A policy with positive `Max` and `Within` opts in with its own
  budget. Set it only when repeating Setup after a partial failure is safe. A
  policy cannot make external mutations idempotent or stop uncancellable workers.

## Lifecycle

```text
Install ──► Disabled ──Enable──► (requirements met?) ──no──► Blocked
                ▲                       │ yes                   │ provider appears
                │                     Setup ──error/panic──► Failed
             Disable                    │ ok                    │ Enable, or a restart
                └────────────────── Active ◄────────────────────┘
```

1. **Install** takes factories and reads manifests only: it calls each factory once
   and keeps the plugin it makes for its first activation. It rejects a factory that
   makes no plugin, malformed or duplicate IDs, a plugin requiring a key it provides,
   and requirement cycles. An error rolls back the entire batch, preserving earlier
   successful Install calls; corrected batches may reuse the rejected IDs. Factory
   and manifest panics return an error containing `*PanicError` unless Strict is set.
   Registry rollback also runs before a strict-mode panic propagates. Factories and
   manifests only construct and describe plugins: external side effects cannot be
   rolled back. Acquire resources in Setup and register cleanup through Context.
2. **Start** loads the store, then sets up enabled plugins in install order, repeating
   while a setup provides something new, so providers come before their consumers.
   Then it emits `Started` and `PluginsChanged`.
3. Every later activation calls the factory again, so a Setup always starts on a new
   plugin with nothing left of an earlier activation; state that must outlive one
   (such as a backend's count of connection attempts) lives outside the plugin. A
   factory that makes no plugin or one with another ID fails the activation. In
   non-strict mode, a factory or manifest panic also fails the activation with a
   `*PanicError`, preserving its stack for diagnostics. Dependents remain Blocked;
   other plugins keep running. Construction failures are not automatically retried,
   including when construction was attempted by a posted restart. Enable can retry.
4. A Setup that errors or panics, that disposes its own context, that declares a
   key it didn't provide, or during
   which a registration through its context failed (`Provide`, or `Contribute`, whose
   errors Setup need not check), has its registrations undone and the plugin is
   Failed. A plugin whose required provider
   went down while its Setup ran, as when a listener of the provider panicked at an
   event the Setup emitted, has its registrations undone once Setup returns and is
   Blocked. If the service has already been replaced when Setup returns, the
   consumer fails and can be enabled again. This prevents it from keeping a
   reference to the old provider, even if both activations have the same ID.
   Registration errors belong to the activation that owns the context: a rejected
   registration through an old context cannot fail a newer Setup. Provide rejects
   disposed contexts, including during a later activation of the same plugin.
5. **Disable** disposes, newest first, every active plugin that requires a key the
   target provides (they become Blocked), then the target. Its settings stay.
6. **Enable** sets the plugin up, then retries Blocked plugins. If called
   during a provider's Setup, a new dependent stays Blocked until that provider
   completes Setup successfully. Enabling a second
   provider of an active key returns an error and changes nothing; if two providers
   are enabled at Start, the later one in install order is Failed. Switching between
   two providers of a key is `Disable` of one, then `Enable` of the other.
7. Enablement is saved under the `kernel` namespace.
8. **Close** during Setup cancels and disposes the unfinished activation before
   its active providers and prevents further setups. A first Close attempted from
   a plugin disposer returns an error because that disposer must finish first.
   Call Close again after disposal returns. A Close already in progress remains
   idempotent. **Close** makes the kernel terminal and cancels all active plugin lifetimes and
   the host lifetime before any disposer runs. It then disposes every plugin in
   dependent-first order, waits for workers until its context ends, then
   collects the in-flight settings save and writes settings not yet saved. A failed
   batch is retried with newer changes taking precedence. A failed final save is
   returned to the caller; a timed-out save is never overlapped by another save.
   Recovered disposer panics are returned as `*PluginError` values containing
   `*PanicError`; multiple failures are joined with worker/settings errors. Cleanup
   continues in non-strict mode. Install and Start after Close, and Enable/Disable
   during or after Close, return errors. Repeated Close calls do nothing and return
   nil, so handle the first result; they do not resume a timed-out shutdown.

Adding or removing a contribution posts `PointChanged` with the point's name: once
for the changes to a point that land before the post runs. With a queued scheduler,
notification runs after disposal returns. A `Post` that runs at once announces each
change as it happens, including removals during disposal.
Contribution cleanup is registered before notification, so an immediate listener
that disposes the contribution's owner cannot leave the entry or its ID registered.

The `off` function `On` returns ends the subscription and lets go of it, so a scope
that subscribes and unsubscribes through its life does not grow.

Disposing a scope marks it dead, cancels its `Lifetime`, disposes child scopes and
runs its disposers, newest first. Afterwards its `Post` closures and task results are
dropped, including failure reports from `Spawn` workers that panic after disposal.
Use child scopes for local work and Kernel.Enable/Disable for plugin management.
Direct disposal of an active plugin root, including a locked plugin, stops that
activation as Failed and disposes its required dependents first. It does not
schedule an automatic restart; explicit Enable can retry. Repeated disposal of an
old root cannot stop a replacement activation. Root disposal during Setup fails
that Setup instead of activating a dead context.
The same protection applies to task results and task panics from an older plugin
activation, even when a Task is reused by a newer one. A disposed owner cannot
start an Emit or Run: Emit does nothing; Run returns an error and no commit.
This includes calls through the dying scope from its OnDispose callbacks; send
any required lifecycle notification through a live owner before disposal begins.
Disposing a pipeline caller during a stage aborts the run. Pending pipeline commits
also expire with the caller's exact scope, as well as the stage's scope; disposing
the caller during one commit prevents later commits.

Optional capability consumers remain active when a provider is disabled or fails.
Use reports no provider until one returns; re-query it on each use instead of
retaining the interface. Required consumers are disposed first and become Blocked;
when the provider returns, they receive fresh contexts and the new service value.
Read-only Use and Items retain registry lookup semantics during cleanup, including
availability of a required provider until its dependent's cleanup has finished.

### Blocking cleanup

`OnDispose` runs synchronously on the UI thread and must return promptly. Close's
context cannot interrupt a blocking disposer. UI handles must still be disposed
on that thread. A background resource whose cleanup may block can use an existing
tracked worker, registered during Setup:

```go
// resource is a local, worker-safe resource, not UI or mutable plugin state.
c.Spawn(func(ctx context.Context) {
	<-ctx.Done()
	if err := resource.Close(); err != nil {
		log.Printf("resource cleanup: %v", err)
	}
})
```

The same pattern runs on scope disposal, plugin disable/failure and kernel Close.
It must not depend on a posted UI closure to finish: Close waits on the UI thread,
and posts from disposed scopes are dropped. Avoid also closing that resource from
OnDispose. Workers may overlap disposal and each other; dependent-first UI disposal
does not order completion of background cleanup. A restart or re-enable may begin
while an older activation's cleanup is still running.

Close bounds its wait for workers; it cannot terminate an uncooperative goroutine.
An unfinished worker remains counted in diagnostics after a timeout. Worker cleanup
errors need worker-safe reporting, as above; a panic reported after scope disposal
does not revive or fail a newer activation. The final Store.Save receives Close's
context and must honor it; an implementation that ignores cancellation can block
that synchronous call. These limits apply to the shell's shutdown timeout too.

## Threading

- The kernel is not safe for concurrent use. Everything runs on the UI thread except
  `Scope.Lifetime`, `Scope.Post`, `Scope.PostQuiet`, `Scope.PostBackground`, the body of `Spawn` and the `work` function of `Go`.
- Workers never touch plugin state: they return a value (`Go`) or `Post` a closure.
- Frames: with `Options.Invalidate`, `Post` only schedules and the kernel asks for a
  frame after each closure it posts (`Scope.Post`, task results, `PointChanged`,
  restarts). `Scope.PostQuiet` asks for none: it is for frequent posts that mostly
  change what is not on show, as a backend's events. Its closure, or a listener of
  what it emits, calls `Scope.Invalidate` when what the window shows changed. A
  quiet closure after which nothing did still gets a frame within
  `Options.QuietRedraw` (250 ms by default), so a missed `Invalidate` shows late,
  not never. `Scope.FrameDue` tells it that a frame already asked for (as with the
  window's `After`) will show the change, which then needs neither. Without `Options.Invalidate`, `Post` is taken to draw a frame itself.
- An explicit kernel invalidation cancels a pending quiet timer. A callback
  already running can still request a frame. With an invalidation hook,
  `Scope.PostBackground` runs a scoped UI closure without scheduling any
  redraw or fallback. Use it for invisible changes or where every visible
  effect explicitly requests a frame. It preserves pending quiet redraws.
  Hosts that draw on every post still draw.
- A plugin starts every goroutine with `Spawn` or `Go`, never a `go` statement, which
  the kernel can neither recover nor wait for. A worker (a `Spawn` body or `Go` work,
  of any plugin) may `Spawn` a goroutine of its own; `Spawn` reports false, starting
  nothing, once the scope is disposed. `kittest.PluginsSpawnTheirGoroutines` fails an
  app's test on a `go` statement in its plugins.
- Rendering performs no kernel mutation. Reading `Items`, `Use` and settings during a
  frame is fine; `Emit`, `Contribute`, `Go` and `Setting.Set` belong in handlers.
- Navigation-dependent work belongs to a child scope. A page that shows one document
  of many makes one per open document and disposes it on switch, which drops that
  document's loads and subscriptions in one step.

## Failures

- A panic in Setup, a listener, a transform, a disposer, a posted closure, a `Spawn`
  worker, a task's `work` (also of a run a later one replaced) or `apply`, or a
  callback run through `Invoke` is recovered
  and fails the owning plugin, which is disposed with a `*PanicError` (value and
  stack). Other listeners still run. Dependents become Blocked.
- The shell renders every contribution and runs every command through `Invoke`, so
  a panicking view fails only its plugin, and the shell shows a toast naming it.
- `Invoke` accepts entries returned by `Items` on the same kernel and checks their
  original scope. Disposed contributions stay invalid after a plugin restarts or
  another contribution reuses their ID, including callbacks already queued by a menu.
- `Options.Strict` re-panics instead (tests, and `<Env>_STRICT=1`; see the shell note).
- The effective `Restart{Max, Within}` policy sets a plugin up again, on a new instance, after a
  failure at run time: after its Setup returned, as when a view, listener or worker
  panicked. The restart is posted, so the callback that failed unwinds first, and
  Blocked dependents come back with it. It repeats Setup, not the failed callback
  or user command. Restart safety must account for dependent plugins being set up
  again too. `Manifest.Restart` overrides `Options.Restart`; nil inherits it.
  Both limits must be positive; otherwise automatic restart is disabled.
  After `Max` restarts within `Within`, the
  next failure leaves the plugin Failed. A failing Setup, or a disposer that panics while the plugin
  is disposed for another reason, is not restarted. `Status.Restarting` marks a
  posted restart and `Status.Restarts` counts the restarts within the window;
  disabling the plugin cancels a posted restart, and enabling it starts the count
  over. Policies are copied at Install, and each plugin has its own budget and time
  window. The zero value never restarts. `Options.Now` is the clock for the window.
- A Failed plugin can be enabled again from Settings → Plugins.
- Panics in host callbacks, registered on the `Kernel` itself, are app bugs and are
  not recovered.
- `Run` returns a transform's error, or its panic, as a `*PluginError` naming the plugin
  and stops the chain; nothing is committed, so a failing transform is never skipped.
  A panicking commit fails only its plugin.

## Naming

- Keys, topics, pipelines and points: `<owning package>.<name>`, e.g. `shell.host`,
  `shell.strip`, `settings.sections`.
- A name is declared once per kind, with one type: `NewKey`, `NewTopic`,
  `NewPipeline` or `NewPoint` panics when the name was declared with another type,
  which would otherwise fail a type assertion later, possibly in the host.
- Entry IDs: `<plugin id>.<name>`; the kernel enforces the prefix.
- Shortcuts are fixed: each command declares its accelerators, and there is no
  remapping. The shell gives a command's first key to the menu bar when it has a
  `Menu`; its other keys are window shortcuts. `Global` names keys that run the
  command while the app is in the background too.

## Storage

The shell implements `kernel.Store` with SQLite through `github.com/egoist/mygo/plugins/sqlite`:
`settings.db` in `$<Env>_DATA_DIR`, or else `~/Library/Application Support/<Folder>/`
for a production build (`mygo build`) and `<Folder>-dev/` for a development run
(`go run`, `mygo dev`; see `mygo.IsDev`), where `Env` and `Folder` are the app's
`shell.App`; with one table:

```sql
CREATE TABLE settings (
  namespace TEXT NOT NULL,   -- plugin ID, or "kernel" for enablement
  key       TEXT NOT NULL,
  value     TEXT NOT NULL,   -- JSON
  PRIMARY KEY (namespace, key)
);
```

`Setting[T].Get` decodes the stored value once and keeps it until any setting
changes, so reading one while drawing costs nothing; the value it returns is shared,
so a caller copies a map or slice before changing it, then `Set`s the copy.

The kernel batches changed values and saves them off the UI thread, one save at a
time; a failed save emits `SaveFailed` and is retried with the next one. A database of
another schema is refused, not rewritten: the app keeps settings in memory for that run
and says so. Plugins never see this SQL; one that needs a database of its own keeps
it in `shell.Host.DataDir`, named after its ID.

For an independent consumer scaffold and executable async document pattern, see
[Build an app](build-an-app.md) and the [document recipe](recipes/async-document.md).

## Example

The notes plugin of `examples/notes` (shortened here) adds a page, a command in the
File menu and a settings section, and keeps its list in a setting:

```go
func newNotes() kernel.Plugin { return &notes{} } // installed as shell.Run(app, newNotes, …)

func (*notes) Manifest() kernel.Manifest {
	return kernel.Manifest{ID: "notes", Title: "Notes", Locked: true, Requires: []kernel.Named{shell.HostKey}}
}

func (n *notes) Setup(c *kernel.Context) error {
	n.host = kernel.Require(c, shell.HostKey)
	n.saved = kernel.NewSetting(c, "list", []string{})
	kernel.Contribute(c, shell.Pages, "notes.page", 0, shell.Page{Title: func() string { return "Notes" }, Render: n.page})
	kernel.Contribute(c, kernel.Commands, "notes.new", 0, kernel.Command{Title: "New Note", Menu: "File",
		Keys: []string{"cmd+n"}, Run: func() { n.host.ShowPage("notes.page"); n.focus = true }})
	return kernel.Contribute(c, settings.Sections, "notes.settings", 10, settings.Section{Title: "Notes", Render: n.settings})
}
```

Without the settings plugin installed the section is simply never drawn; nothing
else changes.

## Testing

`Kernel.Inspect` returns plugin diagnostics in install order: status, resolved
required-service providers, live scope count, registered services/listeners/
transforms/contributions, running worker count, UI-thread time and recovered panic
stack. Workers remain counted after cancellation until their bodies exit, including
work from a previous activation. `Diagnostic.Time` is a `Meter`: the time the
plugin's callbacks (Setup, listeners, transforms, posts, `apply`, disposers and what
runs through `Invoke`) took on the UI thread since it was installed, their number,
and the slowest. A callback is charged only for its own time: a listener that emits
an event does not pay for other plugins' listeners. Measuring costs two clock reads
per callback. The shell provides this read-only API as `InspectorKey`.

`kernel/kerneltest`:

- `kerneltest.New(t, factories...)` starts a Strict kernel with an in-memory store. The
  test goroutine is the UI thread; posts and background work queue until the test runs
  them. `Flush` drains both; `RunWork(i)`, `RunPosts` and `WaitPosts(n)` let a test
  choose the order in which work finishes and results arrive. `Frames` counts the
  frames the kernel asked for, so a test can check that a quiet post asked for one
  only when what it changed is on show.
- `kerneltest.Start(t, kerneltest.Config{Store, Lenient, Restart, Now, QuietRedraw}, factories...)`
  shares a store across restarts, fails plugins on panic instead of re-panicking, and
  restarts them by a policy and clock of the test's. `QuietRedraw` is the kernel's;
  the harness leaves it off unless a test sets it.
- `kerneltest.Keep(&p, func() *Plugin { return &Plugin{…} })` is a factory that keeps
  the plugin set up now in `p`, so a test looks into the current instance, also after
  a restart. A test double that records what plugins did, such as `kittest.Host`,
  is its own factory (`host.New` returns the host), so what it recorded survives
  restarts; an app's own plugins never are.
- Cleanup closes the kernel and fails the test if workers are still running.

`kittest` has `Host`, a fake `shell.Host` that records what plugins ask of the
window; `ColorsStayInThePalette`, the guard an app's test calls on its own tree so
that every color comes from `native.PaletteFor`; and `PluginsSpawnTheirGoroutines`,
which an app's test calls on its plugins folder.

## Out-of-process plugins

Not built. Registrations are plain data plus callbacks, so a bridge plugin could
later run an external process and register entries on its behalf, with callbacks
forwarding to it. Keep event and value types of points meant for that
JSON-encodable.
