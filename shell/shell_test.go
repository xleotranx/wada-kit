package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xleotranx/wada-kit/contract/shell"
	"github.com/xleotranx/wada-kit/kernel"
	"github.com/xleotranx/wada-kit/kernel/kerneltest"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type plugin struct {
	id      string
	setup   func(*kernel.Context) error
	restart *kernel.Restart
}

func (p *plugin) Manifest() kernel.Manifest {
	return kernel.Manifest{ID: p.id, Title: p.id, Restart: p.restart}
}
func (p *plugin) Setup(c *kernel.Context) error { return p.setup(c) }
func (p *plugin) New() kernel.Plugin            { return p }

func text(s string) shell.View {
	return shell.View{Render: func(c *ui.Context) { ui.Text(c, s) }}
}

// newShell starts a lenient shell whose posts run when the test calls run.
func newShell(t *testing.T, plugins ...kernel.Factory) (*Shell, func()) {
	t.Helper()
	var queue []func()
	var mu sync.Mutex
	s, err := New(Options{Name: "Kit", Post: func(fn func()) {
		mu.Lock()
		queue = append(queue, fn)
		mu.Unlock()
	}, Store: kerneltest.NewStore()}, plugins...)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.Close(ctx)
	})
	return s, func() {
		for {
			mu.Lock()
			if len(queue) == 0 {
				mu.Unlock()
				return
			}
			fn := queue[0]
			queue = queue[1:]
			mu.Unlock()
			fn()
		}
	}
}

func TestShellDrawsContributionsAndSwitchesPages(t *testing.T) {
	ran := 0
	p := &plugin{id: "notes", setup: func(c *kernel.Context) error {
		kernel.Contribute(c, shell.TitleBar, "notes.badge", 0, text("Badge"))
		kernel.Contribute(c, shell.Pages, "notes.main", 0, shell.Page{Title: func() string { return "Main page" }, Render: func(c *ui.Context) { ui.Text(c, "Main body") }})
		kernel.Contribute(c, shell.Pages, "notes.other", 1, shell.Page{Render: func(c *ui.Context) { ui.Text(c, "Other body") }})
		return kernel.Contribute(c, kernel.Commands, "notes.run", 0, kernel.Command{Title: "Run", Keys: []string{"cmd+shift+r"}, Run: func() { ran++ }})
	}}
	s, _ := newShell(t, p.New)
	var title string
	s.opts.SetTitle = func(t string) { title = t }
	tt := ui.NewTester(s.View, 1200, 800)
	tt.Frame()
	for _, want := range []string{"Badge", "Main page", "Main body"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}
	// Without a Strip view the page's title leads the title strip.
	if visibleTitle, ok := tt.Find("Main page"); !ok || visibleTitle.Y > float32(headerStrip) || visibleTitle.X > 24 {
		t.Fatalf("title does not lead the strip: %+v", visibleTitle)
	}
	if badge, ok := tt.Find("Badge"); !ok || badge.X+badge.W < 1200-16 {
		t.Fatalf("title-bar item is not at the end of the strip: %+v", badge)
	}
	if title != "Main page — Kit" {
		t.Fatalf("window title %q", title)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	if ran != 1 {
		t.Fatalf("shortcut ran %d times", ran)
	}
	host, _ := kernel.Use(s.Kernel, shell.HostKey)
	host.ShowPage("notes.other")
	tt.Frame()
	if !tt.HasText("Other body") || tt.HasText("Main body") {
		t.Fatalf("page switch: %q", tt.Texts())
	}
}

func TestStripReplacesThePageTitle(t *testing.T) {
	p := &plugin{id: "tabs", setup: func(c *kernel.Context) error {
		kernel.Contribute(c, shell.Strip, "tabs.strip", 0, shell.View{Grow: true, Render: func(c *ui.Context) {
			ui.Row(c).Fill().Children(func() { ui.Text(c, "First tab") })
		}})
		kernel.Contribute(c, shell.TitleBar, "tabs.badge", 0, text("Badge"))
		return kernel.Contribute(c, shell.Pages, "tabs.main", 0, shell.Page{Title: func() string { return "Main page" },
			Render: func(c *ui.Context) { ui.Text(c, "Main body") }})
	}}
	s, _ := newShell(t, p.New)
	var title string
	s.opts.SetTitle = func(t string) { title = t }
	tt := ui.NewTester(s.View, 1200, 800)
	tt.Frame()
	if tt.HasText("Main page") {
		t.Fatalf("strip layout drew the page title: %q", tt.Texts())
	}
	if title != "Main page — Kit" {
		t.Fatalf("window title %q", title)
	}
	tab, ok := tt.Find("First tab")
	if !ok || tab.Y > float32(headerStrip) {
		t.Fatalf("strip view not in the title strip: %+v", tab)
	}
	if badge, ok := tt.Find("Badge"); !ok || badge.X+badge.W < 1200-16 || badge.Y > float32(headerStrip) {
		t.Fatalf("title-bar item is not at the end of the strip: %+v", badge)
	}
	// The page sits in the panel: below the strip and inset from the edges.
	if body, ok := tt.Find("Main body"); !ok || body.Y < float32(headerStrip) || body.X < 8 {
		t.Fatalf("page not in the panel: %+v", body)
	}
}

func TestShowPageAnnouncesEachChange(t *testing.T) {
	var got []string
	p := &plugin{id: "watch", setup: func(c *kernel.Context) error {
		for i, id := range []string{"a", "b"} {
			kernel.Contribute(c, shell.Pages, "watch."+id, i, shell.Page{Render: func(*ui.Context) {}})
		}
		kernel.On(c, shell.PageChanged, func(id string) { got = append(got, id) })
		return nil
	}}
	s, _ := newShell(t, p.New)
	host, _ := kernel.Use(s.Kernel, shell.HostKey)
	got = nil // startup selects the default page
	for _, id := range []string{"watch.b", "watch.b", "watch.a", "watch.b"} {
		host.ShowPage(id)
	}
	if !slices.Equal(got, []string{"watch.b", "watch.a", "watch.b"}) {
		t.Fatalf("PageChanged %q", got)
	}
}

func TestNavigationTracksDefaultAndRemovedPages(t *testing.T) {
	var pageScope *kernel.Scope
	var changes []string
	p := &plugin{id: "pages", setup: func(c *kernel.Context) error {
		kernel.On(c, shell.PageChanged, func(id string) { changes = append(changes, id) })
		kernel.Contribute(c, shell.Pages, "pages.first", 0, shell.Page{Render: func(c *ui.Context) { ui.Text(c, "First") }})
		pageScope = c.NewScope()
		return kernel.Contribute(pageScope, shell.Pages, "pages.second", 1, shell.Page{Render: func(c *ui.Context) { ui.Text(c, "Second") }})
	}}
	s, drain := newShell(t, p.New)
	host, _ := kernel.Use(s.Kernel, shell.HostKey)
	var laterChanges []string
	kernel.On(s.Kernel, shell.PageChanged, func(id string) { laterChanges = append(laterChanges, id) })
	if host.Page() != "pages.first" {
		t.Fatalf("default page = %q", host.Page())
	}
	host.ShowPage("missing")
	if host.Page() != "pages.first" {
		t.Fatalf("invalid navigation changed page: %q", host.Page())
	}
	host.ShowPage("pages.second")
	pageScope.Dispose()
	drain()
	if host.Page() != "pages.first" {
		t.Fatalf("removed page = %q", host.Page())
	}
	tt := ui.NewTester(s.View, 900, 640)
	tt.Frame()
	if !tt.HasText("First") {
		t.Fatalf("fallback not rendered: %q", tt.Texts())
	}
	if err := s.Kernel.Disable("pages"); err != nil {
		t.Fatal(err)
	}
	drain()
	if host.Page() != "" {
		t.Fatalf("empty window page = %q", host.Page())
	}
	if !slices.Equal(changes, []string{"pages.first", "pages.second", "pages.first"}) {
		t.Fatalf("changes = %q", changes)
	}
	if !slices.Equal(laterChanges, []string{"pages.second", "pages.first", ""}) {
		t.Fatalf("fallback events = %q", laterChanges)
	}
	if err := kernel.Contribute(s.Kernel, shell.Pages, "app.late", 0, shell.Page{Render: func(*ui.Context) {}}); err != nil {
		t.Fatal(err)
	}
	drain()
	if host.Page() != "app.late" {
		t.Fatalf("late default = %q", host.Page())
	}
}

func TestPanickingViewFailsOnlyItsPlugin(t *testing.T) {
	policy := kernel.Restart{Max: 3, Within: time.Minute}
	bad := &plugin{id: "bad", restart: &policy, setup: func(c *kernel.Context) error {
		return kernel.Contribute(c, shell.TitleBar, "bad.view", 0, shell.View{Render: func(*ui.Context) { panic("broken view") }})
	}}
	good := &plugin{id: "good", setup: func(c *kernel.Context) error {
		return kernel.Contribute(c, shell.Pages, "good.page", 0, shell.Page{Render: func(c *ui.Context) { ui.Text(c, "Still here") }})
	}}
	s, drain := newShell(t, bad.New, good.New)
	tt := ui.NewTester(s.View, 1000, 700)
	status := func() kernel.Status {
		st := s.Kernel.Plugins()
		return st[slices.IndexFunc(st, func(x kernel.Status) bool { return x.Manifest.ID == "bad" })]
	}
	// Each failure within the policy restarts the plugin, which fails again
	// on its next frame; past the policy it stays stopped.
	for range policy.Max {
		tt.Frame()
		if st := status(); st.State != kernel.Failed || !st.Restarting || !tt.HasText("Still here") {
			t.Fatalf("bad=%v restarting=%v texts=%q", st.State, st.Restarting, tt.Texts())
		}
		drain()
		if st := status(); st.State != kernel.Active {
			t.Fatalf("bad was not restarted: %v %v", st.State, st.Err)
		}
	}
	tt.Frame()
	tt.Frame()
	if st := status(); st.State != kernel.Failed || st.Restarting {
		t.Fatalf("bad=%v restarting=%v", st.State, st.Restarting)
	}
	// The newest toasts show: the restarts, then the stop.
	texts := tt.Texts()
	restarted, stopped := slices.Index(texts, "bad restarted after an error"), slices.Index(texts, "bad stopped working")
	if restarted < 0 || stopped < restarted {
		t.Fatalf("toasts %q", texts)
	}
}

func TestShellDoesNotRestartPluginsByDefault(t *testing.T) {
	setups := 0
	p := &plugin{id: "bad", setup: func(c *kernel.Context) error {
		setups++
		return kernel.Contribute(c, kernel.Commands, "bad.run", 0, kernel.Command{
			Run: func() { panic("failed user operation") },
		})
	}}
	s, drain := newShell(t, p.New)
	command := kernel.Items(s.Kernel, kernel.Commands)[0]
	kernel.Invoke(s.Kernel, command, func(c kernel.Command) { c.Run() })
	drain()
	for _, st := range s.Kernel.Plugins() {
		if st.Manifest.ID == "bad" && (st.State != kernel.Failed || st.Restarting || st.Restarts != 0) {
			t.Fatalf("shell restarted plugin without opt-in: %+v", st)
		}
	}
	if setups != 1 {
		t.Fatalf("ran Setup %d times; want 1", setups)
	}
}

func TestAccelerators(t *testing.T) {
	for in, want := range map[string]accelerator{
		"cmd+n":        {ui.Cmd, ui.KeyN, "CmdOrCtrl+N"},
		"Cmd+Shift+.":  {ui.Cmd | ui.Shift, ui.KeyPeriod, "CmdOrCtrl+Shift+."},
		"ctrl+alt+f12": {ui.Ctrl | ui.Alt, ui.KeyF12, "Ctrl+Alt+F12"},
		"shift+escape": {ui.Shift, ui.KeyEscape, "Shift+Escape"},
	} {
		got, err := parseAccelerator(in)
		if err != nil || got != want {
			t.Errorf("parseAccelerator(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "cmd+", "hyper+k", "cmd+nope"} {
		if _, err := parseAccelerator(bad); err == nil {
			t.Errorf("parseAccelerator(%q) accepted", bad)
		}
	}
}

func TestSQLiteStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.db")
	s, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	err = s.Save(ctx, []kernel.Value{
		{Namespace: "a", Key: "x", JSON: json.RawMessage(`1`)},
		{Namespace: "a", Key: "y", JSON: json.RawMessage(`"two"`)},
	})
	if err == nil {
		err = s.Save(ctx, []kernel.Value{{Namespace: "a", Key: "x", JSON: json.RawMessage(`3`)}, {Namespace: "a", Key: "y"}})
	}
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	values, err := s.Load(ctx)
	if err != nil || len(values) != 1 || values[0].Key != "x" || string(values[0].JSON) != "3" {
		t.Fatalf("values %+v, %v", values, err)
	}
	if _, err := s.db.Execute(ctx, "PRAGMA user_version = 9"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := openStore(path); err == nil || !strings.Contains(err.Error(), "schema 9") {
		t.Fatalf("other schema opened: %v", err)
	}
}

func TestNoticesReachTheDesktopAndClicksReachPlugins(t *testing.T) {
	var shown []shell.Notice
	var clicked []string
	front := false
	listener := &plugin{id: "listener", setup: func(c *kernel.Context) error {
		kernel.On(c, shell.NoticeClicked, func(id string) { clicked = append(clicked, id) })
		return nil
	}}
	s, err := New(Options{Post: func(fn func()) { fn() }, Store: kerneltest.NewStore(),
		Notify: func(n shell.Notice) { shown = append(shown, n) }, Foreground: func() bool { return front }}, listener.New)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	host, _ := kernel.Use(s.Kernel, shell.HostKey)
	host.Notify(shell.Notice{ID: "chat:s1", Title: "Done"})
	s.NoticeClicked("chat:s1")
	if len(shown) != 1 || shown[0].ID != "chat:s1" || host.Foreground() || len(clicked) != 1 || clicked[0] != "chat:s1" {
		t.Fatalf("shown %+v foreground %v clicked %q", shown, host.Foreground(), clicked)
	}
}

func TestDevelopmentKeepsItsOwnDataFolder(t *testing.T) {
	if dataFolder("notes", true) != "notes-dev" || dataFolder("notes", false) != "notes" {
		t.Fatalf("dev %q, production %q", dataFolder("notes", true), dataFolder("notes", false))
	}
}

// menuLabels names the menus after the app menu.
func menuLabels(m *mygo.Menu) []string {
	var out []string
	for _, it := range m.Items()[1:] {
		out = append(out, it.Label)
	}
	return out
}

func TestMenusFollowTheAppsOrder(t *testing.T) {
	p := &plugin{id: "notes", setup: func(c *kernel.Context) error {
		for i, menu := range []string{"Help", "Notes", "File", "Elsewhere"} {
			if err := kernel.Contribute(c, kernel.Commands, fmt.Sprintf("notes.c%d", i), i,
				kernel.Command{Title: "Run " + menu, Menu: menu, Run: func() {}}); err != nil {
				return err
			}
		}
		return nil
	}}
	for _, tc := range []struct {
		menus []string
		want  []string
	}{
		{[]string{"File", "Notes", "Help"}, []string{"File", "Edit", "Notes", "Help", "Window"}},
		{nil, []string{"File", "Edit", "View", "Help", "Window"}}, // View holds the developer tools
	} {
		var built *mygo.Menu
		s, err := New(Options{Menus: tc.menus, Post: func(fn func()) { fn() }, Store: kerneltest.NewStore(),
			SetMenu: func(m *mygo.Menu) { built = m }}, p.New)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		if got := menuLabels(built); !slices.Equal(got, tc.want) {
			t.Errorf("menus %q: menu bar %q, want %q", tc.menus, got, tc.want)
		}
		s.Close(context.Background())
	}
}

func TestAppNeedsOnePlainFolderName(t *testing.T) {
	for folder, ok := range map[string]bool{"notes": true, "": false, ".": false, "..": false,
		"../shared": false, "/tmp/notes": false, "a/b": false} {
		if err := (App{Name: "Notes", Folder: folder}).check(); (err == nil) != ok {
			t.Errorf("folder %q: %v", folder, err)
		}
	}
	if (App{Folder: "notes"}).check() == nil {
		t.Error("an App without a Name was accepted")
	}
}

// A command contributed after start, as from a scope a plugin opens later,
// reaches the menu bar, and leaves it with its scope.
func TestTheMenuFollowsTheCommands(t *testing.T) {
	var ctx *kernel.Context
	p := &plugin{id: "notes", setup: func(c *kernel.Context) error { ctx = c; return nil }}
	var built *mygo.Menu
	var queue []func()
	s, err := New(Options{Menus: []string{"File", "Notes"}, Post: func(fn func()) { queue = append(queue, fn) },
		Store: kerneltest.NewStore(), SetMenu: func(m *mygo.Menu) { built = m }}, p.New)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	run := func() {
		for len(queue) > 0 {
			q := queue
			queue = nil
			for _, fn := range q {
				fn()
			}
		}
	}
	run()
	if slices.Contains(menuLabels(built), "Notes") {
		t.Fatal("an empty menu was shown")
	}
	later := ctx.NewScope()
	kernel.Contribute(later, kernel.Commands, "notes.later", 0, kernel.Command{Title: "Later", Menu: "Notes", Run: func() {}})
	run()
	if !slices.Contains(menuLabels(built), "Notes") {
		t.Fatalf("menus %v lack the later command's", menuLabels(built))
	}
	later.Dispose()
	run()
	if slices.Contains(menuLabels(built), "Notes") {
		t.Fatalf("menus %v keep a withdrawn command's", menuLabels(built))
	}
}

// The shortcut table follows the commands: a command added later answers its
// key, one withdrawn no longer does, and an unchanged frame builds nothing.
func TestShortcutsFollowTheCommands(t *testing.T) {
	var ctx *kernel.Context
	p := &plugin{id: "notes", setup: func(c *kernel.Context) error { ctx = c; return nil }}
	s, run := newShell(t, p.New)
	tt := ui.NewTester(s.View, 800, 600)
	tt.Frame()
	ran := 0
	later := ctx.NewScope()
	kernel.Contribute(later, kernel.Commands, "notes.later", 0, kernel.Command{Title: "Later", Keys: []string{"cmd+j"}, Run: func() { ran++ }})
	run()
	tt.Frame()
	built := &s.keys.bindings[0]
	tt.Frame()
	if &s.keys.bindings[0] != built {
		t.Fatal("an unchanged frame built the shortcuts again")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	if ran != 1 {
		t.Fatalf("a later command's shortcut ran %d times", ran)
	}
	later.Dispose()
	run()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyJ)
	if ran != 1 || len(s.keys.bindings) != 0 {
		t.Fatalf("a withdrawn command's shortcut ran: %d, bindings %d", ran, len(s.keys.bindings))
	}
}

// System-wide shortcuts follow the commands: bound while a command asks for
// them, run on the UI thread when pressed, let go when it no longer does or
// the shell closes; keys another app holds are reported once.
func TestGlobalShortcutsFollowTheCommands(t *testing.T) {
	var ctx *kernel.Context
	p := &plugin{id: "notes", setup: func(c *kernel.Context) error { ctx = c; return nil }}
	bound := map[string]func(){}
	var queue []func()
	s, err := New(Options{Post: func(fn func()) { queue = append(queue, fn) }, Store: kerneltest.NewStore(),
		BindGlobal: func(keys string, fn func()) error {
			if keys == "CmdOrCtrl+Shift+3" {
				return errors.New("taken")
			}
			bound[keys] = fn
			return nil
		},
		UnbindGlobal: func(keys string) { delete(bound, keys) }}, p.New)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	run := func() {
		for len(queue) > 0 {
			q := queue
			queue = nil
			for _, fn := range q {
				fn()
			}
		}
	}
	ran := 0
	later := ctx.NewScope()
	kernel.Contribute(later, kernel.Commands, "notes.capture", 0, kernel.Command{Title: "Capture…", Keys: []string{"cmd+shift+2"},
		Global: "ctrl+cmd+shift+2", Run: func() { ran++ }})
	kernel.Contribute(later, kernel.Commands, "notes.taken", 1, kernel.Command{Title: "Taken", Global: "cmd+shift+3", Run: func() {}})
	run()
	press, ok := bound["Ctrl+CmdOrCtrl+Shift+2"]
	if !ok || len(bound) != 1 {
		t.Fatalf("bound %v", slices.Collect(maps.Keys(bound)))
	}
	press()
	if ran != 0 {
		t.Fatal("the command ran off the UI thread")
	}
	run()
	if ran != 1 {
		t.Fatal("the shortcut did not run its command")
	}
	kernel.Contribute(ctx, kernel.Commands, "notes.more", 2, kernel.Command{Title: "More", Run: func() {}})
	run()
	if len(s.host.toasts) != 1 || !strings.Contains(s.host.toasts[0].Title, "Taken") {
		t.Fatalf("toasts %+v", s.host.toasts)
	}
	later.Dispose()
	run()
	if len(bound) != 0 {
		t.Fatalf("a withdrawn command kept %v", slices.Collect(maps.Keys(bound)))
	}
	press()
	run()
	if ran != 1 {
		t.Fatal("a withdrawn command's shortcut still ran")
	}
	kernel.Contribute(ctx, kernel.Commands, "notes.again", 3, kernel.Command{Title: "Again", Global: "ctrl+cmd+shift+2", Run: func() {}})
	run()
	s.Close(context.Background())
	if len(bound) != 0 {
		t.Fatal("closing kept a shortcut bound")
	}
}

// TestHostCapture checks the optional capture method: a window asks its
// renderer for a PNG, and a headless host says it has none.
func TestHostCapture(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nkit")
	h := &host{capture: func() ([]byte, error) { return png, nil }}
	got, err := h.Capture()
	if err != nil || string(got) != string(png) {
		t.Fatalf("Capture() = %q, %v", got, err)
	}
	if _, err := (&host{}).Capture(); !errors.Is(err, ErrNoCapture) {
		t.Fatalf("a host with no renderer returned %v", err)
	}
}

type unreadableStore struct{ *kerneltest.Store }

func (unreadableStore) Load(context.Context) ([]kernel.Value, error) {
	return nil, errors.New("read failed")
}

func TestAppStoreFallsBackOnLoadFailure(t *testing.T) {
	checkFallback(t, []byte{0})
}

func FuzzAppStore(f *testing.F) {
	f.Add([]byte{1, 0, 2}, "disk full")
	f.Fuzz(func(t *testing.T, ops []byte, message string) {
		checkFallback(t, ops[:min(32, len(ops))])
		s, _ := newShell(t)
		kernel.Emit(s.Kernel, kernel.SaveFailed, errors.New(message))
		if len(s.host.toasts) != 1 || s.host.toasts[0].Description != message {
			t.Fatalf("toasts %v", s.host.toasts)
		}
	})
}

func checkFallback(t *testing.T, ops []byte) {
	t.Helper()
	disk := kerneltest.NewStore()
	store := &appStore{Store: unreadableStore{disk}}
	s, err := New(Options{Post: func(func()) {}, Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if store.loadErr == nil || s.host.Appearance() != "dark" {
		t.Fatal("missing fallback or host defaults")
	}
	for _, op := range ops {
		mode := []string{"light", "dark", "system"}[op%3]
		s.host.SetAppearance(mode)
		if s.host.Appearance() != mode {
			t.Fatal("in-memory change lost")
		}
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if disk.Saves() != 0 {
		t.Fatal("overwrote unread settings")
	}
}

func TestShellReportsSaveFailure(t *testing.T) {
	s, _ := newShell(t)
	kernel.Emit(s.Kernel, kernel.SaveFailed, errors.New("disk full"))
	if len(s.host.toasts) != 1 || s.host.toasts[0].Description != "disk full" {
		t.Fatalf("toasts: %v", s.host.toasts)
	}
}

func FuzzAppFolder(f *testing.F) {
	for _, name := range []string{"notes", "..", "a/b", "a\\b", ""} {
		f.Add(name)
	}
	f.Fuzz(func(t *testing.T, name string) {
		valid := name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
		if err := (App{Name: "Notes", Folder: name}).check(); (err == nil) != valid {
			t.Fatalf("folder %q: %v", name, err)
		}
	})
}
