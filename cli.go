package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"kite/internal/skill"
)

var cmdInstallCLI = command{Title: "Install Command Line Tool…", Run: func(a *App) { a.installCLI() }}

// cliDirs are where the kite command is linked, first one that takes it:
// Homebrew's and the system's bin, which are on PATH, then ~/.local/bin,
// which needs no administrator.
func cliDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{"/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, ".local", "bin")}
}

func (a *App) installCLI() {
	res, err := mygo.App.Path(mygo.PathResources)
	src := filepath.Join(res, "kite")
	if _, serr := os.Stat(src); err != nil || serr != nil {
		mygo.Dialog.Error("This build has no command line tool", "Build it from the source with go install ./cmd/kite.")
		return
	}
	dest, err := linkCLI(src, cliDirs())
	if err != nil {
		mygo.Dialog.Error("The command line tool was not installed", err.Error())
		return
	}
	detail := "Linked " + dest + ". Run kite help, or kite schema for agents."
	if written, err := skill.Install(skill.Roots()); err == nil && len(written) > 0 {
		detail += "\n\nThe kite skill for coding agents is in " + strings.Join(written, ", ") + "."
	}
	if !onPath(filepath.Dir(dest)) {
		detail += "\n\n" + filepath.Dir(dest) + " is not on your PATH yet. Add it in your shell profile."
	}
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageInfo, Message: "kite is installed", Detail: detail})
}

// linkCLI links src into the first of dirs that exists and can be written,
// creating the last one. It replaces an old link, never a file.
func linkCLI(src string, dirs []string) (string, error) {
	var tried []string
	for i, dir := range dirs {
		if i == len(dirs)-1 {
			_ = os.MkdirAll(dir, 0o755)
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		dest := filepath.Join(dir, "kite")
		if st, err := os.Lstat(dest); err == nil {
			if st.Mode()&os.ModeSymlink == 0 {
				tried = append(tried, dest+" is another program")
				continue
			}
			if err := os.Remove(dest); err != nil {
				tried = append(tried, err.Error())
				continue
			}
		}
		if err := os.Symlink(src, dest); err != nil {
			tried = append(tried, err.Error())
			continue
		}
		return dest, nil
	}
	return "", errors.New(strings.Join(tried, "\n"))
}

func onPath(dir string) bool {
	return slices.Contains(filepath.SplitList(os.Getenv("PATH")), dir)
}
