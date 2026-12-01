package network

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRootOwnedFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "wifiap")
	if rootOwnedFile(file) {
		t.Fatal("a missing flag counted")
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := rootOwnedFile(file), os.Getuid() == 0; got != want {
		t.Fatalf("a flag of uid %d: %v, want %v", os.Getuid(), got, want)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if rootOwnedFile(link) {
		t.Fatal("a symlink counted")
	}
	if rootOwnedFile(dir) {
		t.Fatal("a directory counted")
	}
}

func TestWritePrivateFileTightensAnOldFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "wifi.pass")
	if err := os.WriteFile(file, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writePrivateFile(file, []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", info.Mode().Perm())
	}
}
