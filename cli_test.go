package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkCLI(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "kite")
	if err := os.WriteFile(src, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing")
	taken := filepath.Join(root, "taken")
	local := filepath.Join(root, "home", ".local", "bin")
	_ = os.Mkdir(taken, 0o755)
	_ = os.WriteFile(filepath.Join(taken, "kite"), []byte("other"), 0o755)

	dest, err := linkCLI(src, []string{missing, taken, local})
	if err != nil || dest != filepath.Join(local, "kite") {
		t.Fatalf("dest %q, err %v", dest, err)
	}
	if got, _ := os.Readlink(dest); got != src {
		t.Fatalf("link points to %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(taken, "kite")); string(b) != "other" {
		t.Fatal("replaced another program")
	}
	if again, err := linkCLI(src, []string{local}); err != nil || again != dest {
		t.Fatalf("relink: %q %v", again, err)
	}
}
