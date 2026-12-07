// Package skill is the agent skill that teaches coding agents to use the
// kite command. The command and the app carry it, so the instructions
// always match the kite they ship with.
package skill

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
)

//go:embed SKILL.md
var Text []byte

// Roots are the skill folders of the agents on this machine: Claude
// Code's always, Codex's and the shared ~/.agents when those exist.
func Roots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	roots := []string{filepath.Join(home, ".claude", "skills")}
	for _, dir := range []string{".codex", ".agents"} {
		if st, err := os.Stat(filepath.Join(home, dir)); err == nil && st.IsDir() {
			roots = append(roots, filepath.Join(home, dir, "skills"))
		}
	}
	return roots
}

// Install writes the skill as kite/SKILL.md in each root and returns the
// files written. A kite folder that is a link, such as one into a source
// checkout, is left alone.
func Install(roots []string) ([]string, error) {
	var written []string
	var errs []error
	for _, root := range roots {
		dir := filepath.Join(root, "kite")
		if st, err := os.Lstat(dir); err == nil && st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			errs = append(errs, err)
			continue
		}
		path := filepath.Join(dir, "SKILL.md")
		if err := os.WriteFile(path, Text, 0o644); err != nil {
			errs = append(errs, err)
			continue
		}
		written = append(written, path)
	}
	return written, errors.Join(errs...)
}

// Refresh rewrites the copies installed before, where they differ, so an
// update of the app updates the skill too. Folders without it stay so.
func Refresh(roots []string) {
	for _, root := range roots {
		dir := filepath.Join(root, "kite")
		if st, err := os.Lstat(dir); err != nil || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, "SKILL.md")
		old, err := os.ReadFile(path)
		if err != nil || bytes.Equal(old, Text) {
			continue
		}
		_ = os.WriteFile(path, Text, 0o644)
	}
}
