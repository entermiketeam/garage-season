package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// TestNewFilesTranslated — в новых файлах каждая русская строка переводится на английский
// (строки с %d и т.п. — тоже: словарь переводит их кусками).
func TestNewFilesTranslated(t *testing.T) {
	old := lang
	setLang("en")
	defer setLang(old)
	fs := token.NewFileSet()
	for _, f := range []string{"tools.go", "bench.go", "hands.go", "net.go", "condor.go", "peds.go", "doors.go", "news.go", "winter.go", "swim.go", "riverbed.go", "pinewood.go", "wrecks.go", "fishing.go", "prompt.go", "accountsettings.go", "bodysand.go", "frontparts.go", "rust.go", "sunk.go", "plunge.go", "sponge.go", "sign.go", "climate.go", "weather.go", "glass.go", "canyon.go", "canyon_draw.go", "fica.go", "worlds.go", "lan.go", "servers.go", "chat.go", "passenger.go"} {
		af, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			if bl, ok := n.(*ast.BasicLit); ok && bl.Kind == token.STRING {
				s, _ := strconv.Unquote(bl.Value)
				if out := tr(s); hasCyr(out) {
					t.Errorf("%s: не переведено %q → %q", fs.Position(bl.Pos()), s, out)
				}
			}
			return true
		})
	}
}
