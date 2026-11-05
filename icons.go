package main

import (
	"embed"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icons/*.svg
var iconFS embed.FS

var icons = map[string]*ui.SVG{}

func init() {
	entries, err := iconFS.ReadDir("assets/icons")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".svg") {
			continue
		}
		b, err := iconFS.ReadFile("assets/icons/" + name)
		if err != nil {
			panic(err)
		}
		svg, err := ui.ParseSVG(b)
		if err != nil {
			panic(name + ": " + err.Error())
		}
		icons[strings.TrimSuffix(name, ".svg")] = svg
	}
}

func icon(name string) *ui.SVG {
	if s, ok := icons[name]; ok {
		return s
	}
	return icons["circle"]
}
