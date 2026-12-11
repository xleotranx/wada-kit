package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/xleotranx/wada-kit/kernel/kerneltest"
	"github.com/xleotranx/wada-kit/kittest"
	kitsettings "github.com/xleotranx/wada-kit/plugins/settings"
	kitshell "github.com/xleotranx/wada-kit/shell"

	"github.com/egoist/mygo/ui"
)

func TestANoteIsAddedAndKept(t *testing.T) {
	checkPersistence(t, "Buy milk")
}

func FuzzNotePersistence(f *testing.F) {
	f.Add("milk")
	f.Add("a small note")
	f.Fuzz(func(t *testing.T, input string) {
		// Restrict typed input to single-line printable text.
		input = strings.Map(func(r rune) rune {
			if r >= 32 && r <= 126 {
				return r
			}
			return -1
		}, input[:min(len(input), 32)])
		checkPersistence(t, "Note "+input+"!")
	})
}

func checkPersistence(t *testing.T, note string) {
	t.Helper()
	want, err := json.Marshal([]string{note})
	if err != nil {
		t.Fatal(err)
	}
	store := kerneltest.NewStore()
	// Save completions must run on the test UI thread, even during shutdown.
	posts := make(chan func(), 16)
	s, err := kitshell.New(kitshell.Options{Name: "Notes", Post: func(fn func()) { posts <- fn }, Store: store}, newNotes, kitsettings.New)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := s.Close(ctx); err != nil {
			t.Error(err)
		}
	}()
	for len(posts) > 0 {
		(<-posts)()
	}
	tt := ui.NewTester(s.View, 900, 640)
	tt.Frame()
	if !tt.HasText("No notes yet.") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("New note"); err != nil {
		t.Fatal(err)
	}
	tt.Type(note)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText(note) || tt.HasText("No notes yet.") {
		t.Fatalf("texts %q", tt.Texts())
	}
	timeout := time.After(3 * time.Second)
	for {
		select {
		case fn := <-posts:
			fn()
			if string(store.Raw("notes", "list")) == string(want) {
				return
			}
		case <-timeout:
			t.Fatal("note was not persisted")
		}
	}
}

func notesFrame(t testing.TB, count int) (*notes, *ui.Tester) {
	t.Helper()
	var n *notes
	host := &kittest.Host{}
	kerneltest.New(t, host.New, kerneltest.Keep(&n, func() *notes { return &notes{} }))
	list := make([]string, count)
	for i := range list {
		list[i] = fmt.Sprintf("Note %d", i)
	}
	if err := n.saved.Set(list); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(n.page, 900, 640)
	tt.Frame()
	return n, tt
}

func BenchmarkNotesFrame(b *testing.B) {
	for _, size := range []int{10, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			_, tt := notesFrame(b, size)
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}

func TestNotesListOrderAndScrolling(t *testing.T) {
	n, tt := notesFrame(t, 12)
	if !tt.HasText("Note 11") {
		t.Fatal("missing newest note")
	}
	n.draft = "New note at the top"
	n.add()
	tt.Frame()
	if !tt.HasText("New note at the top") {
		t.Fatal("newest note missing after switching to virtual rows")
	}
	n, tt = notesFrame(t, 1000)
	if !tt.HasText("Note 999") || tt.HasText("Note 0") || len(tt.Texts()) > 100 {
		t.Fatalf("expected only rows near the newest note, built %d texts", len(tt.Texts()))
	}
	if err := n.newest.Set(false); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Note 0") {
		t.Fatal("oldest note missing after reversing order")
	}
	n.rows.ScrollToEnd()
	tt.Frame()
	if !tt.HasText("Note 999") {
		t.Fatal("last note unreachable")
	}
}

func TestNoteIndexPermutation(t *testing.T) {
	for count := 1; count <= 2*directNoteLimit; count++ {
		for row := range count {
			i := noteIndex(row, count, true)
			if i < 0 || i >= count || noteIndex(i, count, true) != row || noteIndex(row, count, false) != row || (row > 0 && i >= noteIndex(row-1, count, true)) {
				t.Fatalf("count %d row %d maps to %d", count, row, i)
			}
		}
	}
}
