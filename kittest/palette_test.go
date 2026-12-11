package kittest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recorder counts the guard's complaints without failing the test.
type recorder struct {
	testing.TB
	errors int
}

func (r *recorder) Errorf(string, ...any) { r.errors++ }
func (r *recorder) Helper()               {}

func TestAnAppsOwnPaletteFileIsChecked(t *testing.T) {
	checkPalette(t, 1)
}

func TestGuardCounts(t *testing.T) {
	for n := range 9 {
		checkPalette(t, n)
		checkGoStatements(t, n)
	}
}

func checkPalette(t *testing.T, n int) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":            "module example.com/app\n",
		"native/palette.go": "package native\n\nimport \"github.com/egoist/mygo/ui\"\n\n" + strings.Repeat("var _ = ui.Hex(\"#f00\")\n", n),
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &recorder{TB: t}
	ColorsStayInThePalette(r, root)
	if r.errors != n {
		t.Fatalf("an app's native/palette.go raised %d complaints, want %d", r.errors, n)
	}
}

func TestAPluginsGoStatementIsCaught(t *testing.T) {
	checkGoStatements(t, 1)
}

func checkGoStatements(t *testing.T, n int) {
	t.Helper()
	dir := t.TempDir()
	body := "package p\n\nfunc f() {" + strings.Repeat("go func() {}()\n", n) + "}\n"
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	PluginsSpawnTheirGoroutines(r, dir)
	if r.errors != n {
		t.Fatalf("a go statement raised %d complaints, want %d", r.errors, n)
	}
}

// TestKitPluginsSpawnTheirGoroutines holds the kit's own plugins to it.
func TestKitPluginsSpawnTheirGoroutines(t *testing.T) {
	PluginsSpawnTheirGoroutines(t, "../plugins")
}
