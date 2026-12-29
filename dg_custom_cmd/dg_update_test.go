package dg_custom_cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDgBackupFileRejectsUnsafeName(t *testing.T) {
	dir := t.TempDir()
	name := "dsh_go.bak_2026-12-29_01-02-03"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := dgBackupFile(dir, "dsh_go", name); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../" + name, "config.yaml", "dsh_go", name + ".extra"} {
		if _, err := dgBackupFile(dir, "dsh_go", bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	link := "dsh_go.bak_2026-12-29_01-02-04"
	if err := os.Symlink(filepath.Join(dir, name), filepath.Join(dir, link)); err != nil {
		t.Fatal(err)
	}
	if _, err := dgBackupFile(dir, "dsh_go", link); err == nil {
		t.Fatal("accepted symlink backup")
	}
}
