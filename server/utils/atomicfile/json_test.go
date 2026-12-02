package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJSONRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "store.json")
	type store struct {
		A int `json:"a"`
		B int `json:"b"`
	}

	// A missing file leaves the defaults.
	got := store{A: 1, B: 2}
	if found, err := ReadJSON(path, &got); found || err != nil || got != (store{1, 2}) {
		t.Fatalf("missing file: found %v, %v, %+v", found, err, got)
	}

	if err := WriteJSON(path, map[string]int{"a": 7}, 0o600); err != nil {
		t.Fatal(err)
	}
	if found, err := ReadJSON(path, &got); !found || err != nil || got != (store{7, 2}) {
		t.Fatalf("after the write: found %v, %v, %+v", found, err, got)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
}

// The caller tells a damaged file from a missing and from an unreadable one.
func TestReadJSONReportsADamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var v map[string]int
	if found, err := ReadJSON(path, &v); !found || err == nil {
		t.Fatalf("damaged: found %v, %v", found, err)
	}
	if found, err := ReadJSON(filepath.Dir(path), &v); found || err == nil {
		t.Fatalf("a directory: found %v, %v", found, err)
	}
}

func TestReadSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if secret, ok, err := ReadSecret(path); secret != "" || ok || err != nil {
		t.Fatalf("missing: %q, %v, %v", secret, ok, err)
	}
	for content, want := range map[string]string{"hush": "hush", " hush ": " hush ", "": ""} {
		if err := WriteFile(path, []byte(content+string(rune(10))), 0o600); err != nil {
			t.Fatal(err)
		}
		if secret, ok, err := ReadSecret(path); secret != want || ok != (want != "") || err != nil {
			t.Fatalf("%q: %q, %v, %v", content, secret, ok, err)
		}
	}
	if _, _, err := ReadSecret(filepath.Dir(path)); err == nil {
		t.Fatal("no error for a directory")
	}
}
