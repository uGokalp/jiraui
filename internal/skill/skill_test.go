package skill

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallAndRefresh(t *testing.T) {
	root := t.TempDir()
	linked := t.TempDir()
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(linked, "kite")); err != nil {
		t.Fatal(err)
	}
	written, err := Install([]string{root, linked})
	if err != nil || len(written) != 1 || written[0] != filepath.Join(root, "kite", "SKILL.md") {
		t.Fatalf("written %v, err %v", written, err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "SKILL.md")); err == nil {
		t.Fatal("wrote through a link")
	}

	stale := filepath.Join(root, "kite", "SKILL.md")
	_ = os.WriteFile(stale, []byte("old"), 0o644)
	fresh := t.TempDir()
	Refresh([]string{root, fresh})
	if b, _ := os.ReadFile(stale); !bytes.Equal(b, Text) {
		t.Fatal("stale copy not refreshed")
	}
	if _, err := os.Stat(filepath.Join(fresh, "kite")); err == nil {
		t.Fatal("refresh installed where there was none")
	}
}

func TestSkillHasFrontmatter(t *testing.T) {
	if !bytes.HasPrefix(Text, []byte("---\nname: kite\ndescription: ")) {
		t.Fatalf("frontmatter: %q", Text[:40])
	}
}
