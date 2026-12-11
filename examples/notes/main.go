// Notes is the smallest app built on the kit: one plugin with a page, a
// command in the menu bar, a saved setting and a settings section, beside
// the kit's own settings page and inspector. Run it with
//
//	go run ./examples/notes
//
// NOTES_DATA_DIR keeps its settings elsewhere; the other variables
// shell.App.Env names work too.
package main

import (
	"strings"

	"github.com/xleotranx/wada-kit/contract/settings"
	"github.com/xleotranx/wada-kit/contract/shell"
	"github.com/xleotranx/wada-kit/kernel"
	"github.com/xleotranx/wada-kit/native"
	"github.com/xleotranx/wada-kit/plugins/inspector"
	kitsettings "github.com/xleotranx/wada-kit/plugins/settings"
	kitshell "github.com/xleotranx/wada-kit/shell"

	"github.com/egoist/mygo/ui"
)

func main() {
	kitshell.Run(kitshell.App{
		Name: "Notes", Folder: "wada-kit-notes", Env: "NOTES",
		Width: 900, Height: 640, MinWidth: 600, MinHeight: 400,
	},
		newNotes,
		inspector.New,
		kitsettings.New,
	)
}

// notes keeps a list of short notes in its settings.
type notes struct {
	ctx    *kernel.Context
	host   shell.Host
	saved  *kernel.Setting[[]string]
	newest *kernel.Setting[bool] // newest first
	rows   ui.ListState
	draft  string
	focus  bool
}

func newNotes() kernel.Plugin { return &notes{} }

func (*notes) Manifest() kernel.Manifest {
	return kernel.Manifest{ID: "notes", Title: "Notes", Locked: true,
		Description: "Short notes, kept in the settings.", Requires: []kernel.Named{shell.HostKey}}
}

func (n *notes) Setup(c *kernel.Context) error {
	n.ctx = c
	n.rows.KeepOffset = true
	n.host = kernel.Require(c, shell.HostKey)
	n.saved = kernel.NewSetting(c, "list", []string{})
	n.newest = kernel.NewSetting(c, "newest-first", true)
	kernel.Contribute(c, shell.Pages, "notes.page", 0, shell.Page{Title: func() string { return "Notes" }, Render: n.page})
	kernel.Contribute(c, kernel.Commands, "notes.new", 0, kernel.Command{
		Title: "New Note", Menu: "File", Keys: []string{"cmd+n"},
		Run: func() { n.host.ShowPage("notes.page"); n.focus = true }})
	kernel.Contribute(c, settings.Sections, "notes.settings", 10, settings.Section{
		Title: "Notes", Description: "How the list is ordered.", Render: n.settings})
	return nil
}

// Short lists cost less to build directly than to virtualize. See PERF.md.
const directNoteLimit = 12

func (n *notes) page(c *ui.Context) {
	pal := native.PaletteFor(c)
	list := n.saved.Get()
	newest := n.newest.Get()
	ui.Column(c).Fill().Padding(24).Gap(12).Children(func() {
		box := native.TextBox(c, &n.draft, native.TextBoxOptions{}).FillWidth().
			Label("New note").Placeholder("Write a note and press Return")
		box.OnSubmit(n.add)
		if n.focus {
			box.Focus()
			n.focus = false
		}
		if len(list) == 0 {
			ui.Text(c, "No notes yet.").FontSize(13).TextColor(pal.Muted)
		}
		raised, text := pal.Raised, pal.Text
		if len(list) <= directNoteLimit {
			for row := range list {
				i := noteIndex(row, len(list), newest)
				c.Key(i)
				noteRow(c, list[i], raised, text)
			}
			return
		}
		c.Key("notes")
		ui.List(c, &n.rows, len(list)).Fill().Gap(12).
			ItemKey(func(row int) any { return noteIndex(row, len(list), newest) }).
			Rows(func(row ui.ListRow) {
				noteRow(row.Context, list[noteIndex(row.Index, len(list), newest)], raised, text)
			})
	})
}

func noteIndex(row, count int, newest bool) int {
	if newest {
		return count - 1 - row
	}
	return row
}

func noteRow(c *ui.Context, note string, raised, text ui.Color) {
	ui.Box(c).FillWidth().Padding(10, 12).Radius(8).Background(raised).Children(func() {
		ui.Text(c, note).FontSize(14).TextColor(text)
	})
}

func (n *notes) add() {
	text := strings.TrimSpace(n.draft)
	if text == "" {
		return
	}
	n.saved.Set(append(n.saved.Get(), text))
	n.draft = ""
}

func (n *notes) settings(c *ui.Context) {
	pal := native.PaletteFor(c)
	on := n.newest.Get()
	value := on
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Text(c, "Newest first").FontSize(13.5).TextColor(pal.Text).Grow(1)
		native.Switch(c, &value, "Newest first", native.SwitchOptions{HideLabel: true})
	})
	if value != on { // a frame changes nothing; the change goes after it
		n.ctx.Post(func() { n.newest.Set(value) })
	}
}
