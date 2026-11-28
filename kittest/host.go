// Package kittest helps an app's tests: Host fakes what the shell provides
// plugins, ColorsStayInThePalette guards the app's colors and
// PluginsSpawnTheirGoroutines its plugins' goroutines.
package kittest

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/xleotranx/wada-kit/contract/shell"
	"github.com/xleotranx/wada-kit/kernel"

	"github.com/egoist/mygo/ui"
)

// Host provides shell.HostKey and records what plugins ask of the window.
type Host struct {
	ctx        *kernel.Context
	PageID     string
	Toasts     []string
	Copied     string
	Opened     []string
	Behind     string // what Backdrop reports
	Mode       string
	PluginList []kernel.Status
	Toggled    []string
	Notices    []shell.Notice
	Clip       shell.Clipboard // what Clipboard returns
	Background bool            // the window is not in front
	Hidden     bool            // what SetHidden set last
	Data       string          // what DataDir returns
	// Web makes the pages NewWebView gives a plugin, given how many it made
	// before, so a test can script each; nil returns shell.ErrNoWebViews.
	// WebViews are the pages made, in order.
	Web      func(n int) *WebView
	WebViews []*WebView
}

// New installs the fake: it is its own factory, so a test reads what it
// recorded across restarts. A fake may; a plugin of the app may not.
func (h *Host) New() kernel.Plugin { return h }

func (*Host) Manifest() kernel.Manifest {
	return kernel.Manifest{ID: "fake-host", Provides: []kernel.Named{shell.HostKey}}
}

func (h *Host) Setup(c *kernel.Context) error {
	h.ctx = c
	return kernel.Provide[shell.Host](c, shell.HostKey, h)
}

// ShowPage records a navigation request and emits shell.PageChanged when it
// changes. This recording fake does not resolve page contributions or fallback;
// use shell.New for integration tests of effective navigation.
func (h *Host) ShowPage(id string) {
	if id == h.PageID {
		return
	}
	h.PageID = id
	if h.ctx != nil {
		kernel.Emit(h.ctx, shell.PageChanged, id)
	}
}

func (h *Host) Page() string               { return h.PageID }
func (h *Host) Toast(t ui.Toast)           { h.Toasts = append(h.Toasts, t.Title) }
func (h *Host) Copy(text string) error     { h.Copied = text; return nil }
func (h *Host) Clipboard() shell.Clipboard { return h.Clip }
func (h *Host) OpenURL(url string)         { h.Opened = append(h.Opened, url) }
func (h *Host) Appearance() string         { return h.Mode }
func (h *Host) SetAppearance(mode string)  { h.Mode = mode }
func (h *Host) Backdrop() string           { return h.Behind }
func (h *Host) SetBackdrop(mode string)    { h.Behind = mode }
func (h *Host) Plugins() []kernel.Status   { return h.PluginList }
func (h *Host) Enable(id string) error     { h.Toggled = append(h.Toggled, "+"+id); return nil }
func (h *Host) Disable(id string) error    { h.Toggled = append(h.Toggled, "-"+id); return nil }
func (h *Host) Notify(n shell.Notice)      { h.Notices = append(h.Notices, n) }
func (h *Host) Foreground() bool           { return !h.Background }
func (h *Host) SetHidden(hidden bool)      { h.Hidden = hidden }
func (h *Host) DataDir() string            { return h.Data }

func (h *Host) NewWebView() (shell.WebView, error) {
	if h.Web == nil {
		return nil, shell.ErrNoWebViews
	}
	v := h.Web(len(h.WebViews))
	h.WebViews = append(h.WebViews, v)
	return v, nil
}

// WebView fakes a page: it records what the plugin loads, keeps a history
// of the addresses it went to, and its Eval and Capture answer what a test
// sets before the plugin calls them. A test reads its fields on the UI
// thread, after the plugin's work has come back.
//
// LoadFile, LoadURL, GoBack and GoForward move the page at once and call
// the OnChange listeners before they return, where a real page moves later;
// Navigate moves it as a link or a redirect would.
type WebView struct {
	Loaded  []string // the files LoadFile was given, in order
	URLs    []string // the addresses LoadURL was given, in order
	Reloads int
	Zoom    float64 // what SetZoom set last
	Closed  bool
	// History is every address the page went to, files as file:// URLs,
	// and At the index of the one it shows; Back and Forward move At.
	History []string
	At      int
	// PageTitle is what Title returns; moving clears it, Navigate sets it.
	PageTitle string
	// LoadURLErr, when set, is what LoadURL returns, going nowhere.
	LoadURLErr error
	// EvalFunc answers Eval, from the plugin's worker; nil returns nothing.
	EvalFunc func(ctx context.Context, code string) (any, error)
	PNG      []byte // what Capture returns

	listeners map[int]func()
	next      int
}

var _ shell.WebView = (*WebView)(nil)

// Show draws a plain box where the page would show.
func (v *WebView) Show(c *ui.Context) ui.Element { return ui.Box(c).Label("Web page") }

func (v *WebView) LoadFile(path string) error {
	v.Loaded = append(v.Loaded, path)
	v.Navigate("file://"+filepath.ToSlash(path), "")
	return nil
}

func (v *WebView) LoadURL(url string) error {
	if v.LoadURLErr != nil {
		return v.LoadURLErr
	}
	v.URLs = append(v.URLs, url)
	v.Navigate(url, "")
	return nil
}

func (v *WebView) Reload()                  { v.Reloads++ }
func (v *WebView) SetZoom(f float64)        { v.Zoom = f }
func (v *WebView) Capture() ([]byte, error) { return v.PNG, nil }
func (v *WebView) Close()                   { v.Closed = true; v.listeners = nil }

func (v *WebView) CanGoBack() bool    { return v.At > 0 }
func (v *WebView) CanGoForward() bool { return v.At < len(v.History)-1 }
func (v *WebView) Title() string      { return v.PageTitle }

func (v *WebView) GoBack() {
	if v.CanGoBack() {
		v.move(v.At - 1)
	}
}

func (v *WebView) GoForward() {
	if v.CanGoForward() {
		v.move(v.At + 1)
	}
}

// URL is the address in History the page shows; empty before any load.
func (v *WebView) URL() string {
	if v.At < 0 || v.At >= len(v.History) {
		return ""
	}
	return v.History[v.At]
}

// Navigate takes the page to url with title, as a link the user followed
// or a redirect would: it drops the history forward of the page, adds url
// and calls the OnChange listeners.
func (v *WebView) Navigate(url, title string) {
	if len(v.History) > 0 {
		v.History = v.History[:v.At+1]
	}
	v.History = append(v.History, url)
	v.At = len(v.History) - 1
	v.PageTitle = title
	v.changed()
}

func (v *WebView) move(at int) {
	v.At = at
	v.PageTitle = ""
	v.changed()
}

// OnChange calls fn each time the page moves until off is called or the
// page closes. It calls fn on the goroutine that moved the page.
func (v *WebView) OnChange(fn func()) (off func()) {
	if v.Closed {
		return func() {}
	}
	if v.listeners == nil {
		v.listeners = map[int]func(){}
	}
	id := v.next
	v.next++
	v.listeners[id] = fn
	return func() { delete(v.listeners, id) }
}

func (v *WebView) changed() {
	ids := make([]int, 0, len(v.listeners))
	for id := range v.listeners {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if fn, ok := v.listeners[id]; ok {
			fn()
		}
	}
}

func (v *WebView) Eval(ctx context.Context, code string) (any, error) {
	if v.EvalFunc == nil {
		return nil, nil
	}
	return v.EvalFunc(ctx, code)
}
