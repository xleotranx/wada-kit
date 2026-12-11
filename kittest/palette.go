package kittest

import (
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kitModule is the kit's module path: only its native/palette.go defines colors.
const kitModule = "github.com/xleotranx/wada-kit"

// ColorsStayInThePalette keeps every color of a module's interface in
// native.PaletteFor: a ui.Hex or ui.RGBA in any Go file under root, the
// module's root, means a pane has grown its own theme. Folders of other
// modules, hidden folders and build are skipped; tests may name a literal
// color to check a pixel, and the kit's own native/palette.go defines them.
func ColorsStayInThePalette(t testing.TB, root string) {
	t.Helper()
	// The palette's own file is skipped only when root is the kit; an app's
	// native/palette.go would be a second theme.
	palette := ""
	if mod, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil &&
		strings.HasPrefix(string(mod), "module "+kitModule+"\n") {
		palette = filepath.Join(root, "native", "palette.go")
	}
	inspectSources(t, root, func(path string, entry fs.DirEntry) bool {
		if !entry.IsDir() {
			return filepath.Clean(path) == palette
		}
		if path == root {
			return false
		}
		if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "build" {
			return true
		}
		_, err := os.Stat(filepath.Join(path, "go.mod"))
		return err == nil
	}, func(fset *token.FileSet, n ast.Node) {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return
		}
		pkg, ok := sel.X.(*ast.Ident)
		if ok && pkg.Name == "ui" && (sel.Sel.Name == "Hex" || sel.Sel.Name == "RGBA") {
			t.Errorf("%s: ui.%s belongs in native.PaletteFor", fset.Position(sel.Pos()), sel.Sel.Name)
		}
	})
}
