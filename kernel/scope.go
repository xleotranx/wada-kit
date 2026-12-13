package kernel

import (
	"context"
	"errors"
	"slices"
)

// Owner is anything registrations can belong to: *Context, *Scope and *Kernel.
// Only this package implements it.
type Owner interface{ owner() *scope }

// scope is one lifetime. Everything registered on it is undone by dispose.
// All fields belong to the UI thread except ctx, which is immutable.
type scope struct {
	k         *Kernel
	plugin    *plugin // nil for the kernel's own root scope
	parent    *scope
	ctx       context.Context
	cancel    context.CancelFunc
	alive     bool
	children  []*scope
	disposers []*disposer
	dropped   int // disposers whose fn was dropped and that are still listed
}

// disposer is one registration's undo; fn is nil once it was undone early,
// as by the off function of On.
type disposer struct{ fn func() }

func newScope(k *Kernel, p *plugin, parent *scope) *scope {
	base := context.Background()
	if parent != nil {
		base = parent.ctx
	}
	ctx, cancel := context.WithCancel(base)
	s := &scope{k: k, plugin: p, parent: parent, ctx: ctx, cancel: cancel, alive: true}
	if parent != nil {
		parent.children = append(parent.children, s)
	}
	return s
}

// onDispose registers fn on a live scope, or runs nothing on a dead one.
func (s *scope) onDispose(fn func()) *disposer {
	if !s.alive {
		return nil
	}
	d := &disposer{fn}
	s.disposers = append(s.disposers, d)
	return d
}

// drop forgets a disposer whose registration was undone early, so a scope
// that subscribes and unsubscribes for its whole life keeps no more than a
// few of them.
func (s *scope) drop(d *disposer) {
	if d == nil || d.fn == nil || !s.alive {
		return
	}
	d.fn = nil
	s.dropped++
	if s.dropped > 16 && 2*s.dropped > len(s.disposers) {
		s.disposers = slices.DeleteFunc(s.disposers, func(d *disposer) bool { return d.fn == nil })
		s.dropped = 0
	}
}

// failSetup records err as the failure of the Setup that is running for the
// scope's activation, if one is, and returns it. Old contexts must not poison
// another activation of the same plugin record.
func (s *scope) failSetup(err error) error {
	if p := s.plugin; p != nil && p.settingUp && p.setupErr == nil {
		root := s
		for root.parent != nil {
			root = root.parent
		}
		if p.ctx != nil && root == p.ctx.s {
			p.setupErr = err
		}
	}
	return err
}

// dispose marks the scope dead, cancels its context, disposes children newest
// first, then runs its own disposers newest first. It is idempotent.
func (s *scope) dispose() {
	if !s.alive {
		return
	}
	s.alive = false
	s.cancel()
	for i := len(s.children) - 1; i >= 0; i-- {
		s.children[i].dispose()
	}
	s.children = nil
	for i := len(s.disposers) - 1; i >= 0; i-- {
		if fn := s.disposers[i].fn; fn != nil {
			s.k.call(s.plugin, fn)
		}
	}
	s.disposers = nil
	if p := s.parent; p != nil && p.alive {
		p.children = unregister(p.children, s)
	}
}

// Scope is a lifetime whose registrations unwind together. Use NewScope for
// work tied to something shorter than the plugin, such as one open conversation.
type Scope struct{ s *scope }

func (s *Scope) owner() *scope { return s.s }

// Lifetime is cancelled when the scope is disposed. Safe on any goroutine.
func (s *Scope) Lifetime() context.Context { return s.s.ctx }

func (s *Scope) Alive() bool { return s.s.alive }

// OnDispose runs fn synchronously on the UI thread during dispose, in reverse
// registration order. It must not block: Close's context cannot interrupt it.
// Use a Spawn worker that waits for Lifetime cancellation for blocking cleanup.
func (s *Scope) OnDispose(fn func()) { s.s.onDispose(fn) }

// NewScope returns a child scope, disposed with this one at the latest.
func (s *Scope) NewScope() *Scope {
	if !s.s.alive {
		dead := newScope(s.s.k, s.s.plugin, nil)
		dead.dispose()
		return &Scope{dead}
	}
	return &Scope{newScope(s.s.k, s.s.plugin, s.s)}
}

// Dispose cancels Lifetime, then undoes every registration. Idempotent.
// Dispose child scopes for local work. Disposing an active plugin's root stops
// that activation as Failed and blocks its dependents, without automatic restart;
// use Kernel.Disable for normal plugin management. During Setup it fails Setup.
func (s *Scope) Dispose() {
	sc := s.s
	if p := sc.plugin; p != nil && p.ctx != nil && p.ctx.s == sc && !p.settingUp {
		if !sc.alive || p.disposing {
			return
		}
		sc.k.dispose(p, Failed, errors.New("kernel: active plugin context disposed"))
		sc.k.changed()
		return
	}
	sc.dispose()
}

// Post runs fn on the UI thread if the scope is still alive then, and draws a
// frame after it. Safe on any goroutine.
func (s *Scope) Post(fn func()) {
	sc := s.s
	sc.k.post(sc.guarded(fn))
}

// PostQuiet runs fn on the UI thread if the scope is still alive then,
// without drawing a frame for it: fn, and whatever it calls (as the listeners
// of an event it emits), call Invalidate when what the window shows changed.
// A closure after which nothing did still gets a frame within the kernel's
// QuietRedraw. It is for frequent posts that mostly change what is not on
// show, as a backend's events for conversations in the background. Safe on
// any goroutine.
func (s *Scope) PostQuiet(fn func()) {
	sc := s.s
	sc.k.postQuiet(sc.guarded(fn))
}

// PostBackground runs fn on the UI thread while the scope is alive.
// With an Invalidate hook there is no automatic frame or fallback.
// Use only when all visible effects explicitly request a frame.
// Like Post, it is safe on any goroutine.
func (s *Scope) PostBackground(fn func()) {
	sc := s.s
	sc.k.opts.Post(sc.guarded(fn))
}

func (sc *scope) guarded(fn func()) func() {
	return func() {
		if sc.alive {
			sc.k.call(sc.plugin, fn)
		}
	}
}

// Invalidate asks for a frame, as after a change of what the window shows
// made in a PostQuiet closure. Call it on the UI thread.
func (s *Scope) Invalidate() { s.s.k.invalidate() }

// FrameDue tells the kernel that a frame already asked for, as with the
// window's After, will show what a PostQuiet closure changed: it needs
// neither Invalidate nor the QuietRedraw frame. Call it on the UI thread.
func (s *Scope) FrameDue() { s.s.k.asked = true }

// Spawn runs a long-lived worker bound to Lifetime and reports whether it
// started: it does not once the scope is disposed. Close waits for it to
// return. A panic in fn fails the owning plugin. Call it on the UI thread or
// from a worker the kernel runs (a Spawn body or the work of Go, of any
// plugin), which is how a worker starts a goroutine of its own; a plugin
// never uses a bare go statement, whose panic would end the app.
// A worker may perform blocking resource cleanup after ctx is cancelled; it stays
// counted until it returns, and Close's context bounds the wait for that return.
func (s *Scope) Spawn(fn func(ctx context.Context)) bool {
	sc := s.s
	if sc.ctx.Err() != nil { // cancelled first by dispose; safe off the UI thread
		return false
	}
	done := sc.beginWork()
	go func() {
		defer done()
		if err := recovered(func() { fn(sc.ctx) }); err != nil {
			s.Post(func() { sc.k.fail(sc.plugin, err) })
		}
	}()
	return true
}

// beginWork is called on the UI thread, or by a worker the kernel already
// counts, so Close cannot be waiting on a zero count meanwhile; its
// completion is safe on a worker.
func (s *scope) beginWork() func() {
	s.k.workers.Add(1)
	if s.plugin != nil {
		s.plugin.workers.Add(1)
	}
	return func() {
		if s.plugin != nil {
			s.plugin.workers.Add(-1)
		}
		s.k.workers.Done()
	}
}

// Context is one plugin's handle: its root scope plus plugin-level facilities.
type Context struct {
	Scope
	p *plugin
}

func (c *Context) ID() string { return c.p.m.ID }

// Settings returns the plugin's namespaced settings.
func (c *Context) Settings() *Settings { return &Settings{k: c.s.k, ns: c.p.m.ID} }
