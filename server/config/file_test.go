package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testPorts = "port:\n  http: 80\n  https: 443\n"

// useConfigFile points the saves at a file with this content.
func useConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	original := configurationFile
	configurationFile = path
	t.Cleanup(func() { configurationFile = original })
	return path
}

func readString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestConcurrentUpdatesLoseNothing(t *testing.T) {
	useConfigFile(t, testPorts)

	const saves = 24
	var wg sync.WaitGroup
	for i := range saves {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := Update(func(c *Config) error {
				c.Security.AllowedNetworks = append(c.Security.AllowedNetworks, fmt.Sprintf("10.0.%d.0/24", i))
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	conf, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(conf.Security.AllowedNetworks); got != saves {
		t.Fatalf("%d of %d saves are in the file", got, saves)
	}
}

// A reader, and so a board that loses power, finds the old file or the new one
// and never part of either: the file a save replaces is not written to, and
// nothing is left beside it.
func TestASaveReplacesTheFileWhole(t *testing.T) {
	path := useConfigFile(t, testPorts)
	before := readString(t, path)
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	oldInfo, err := old.Stat()
	if err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			data, err := os.ReadFile(path)
			if err == nil {
				_, err = Parse(data)
			}
			if err != nil {
				t.Errorf("a reader during a save: %s", err)
				return
			}
		}
	}()
	for i := range 20 {
		if err := Update(func(c *Config) error { c.Host = strings.Repeat("h", 4096+i); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	<-done

	content := make([]byte, len(before)+1)
	n, _ := old.ReadAt(content, 0)
	if string(content[:n]) != before {
		t.Fatalf("the old file was written to: %q", content[:n])
	}
	newInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(oldInfo, newInfo) {
		t.Fatal("the file was rewritten in place")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("the directory holds %v, %v", entries, err)
	}
}

func TestAFailedSaveKeepsTheFile(t *testing.T) {
	refused := errors.New("refused")
	for name, tc := range map[string]struct {
		content string
		fn      func(*Config) error
	}{
		"not YAML":              {"port: [", func(*Config) error { return nil }},
		"a value of no use":     {testPorts + "vnc: 7\n", func(*Config) error { return nil }},
		"no ports":              {"proto: http\n", func(*Config) error { return nil }},
		"refused by the caller": {testPorts, func(c *Config) error { c.Proto = "https"; return refused }},
	} {
		t.Run(name, func(t *testing.T) {
			path := useConfigFile(t, tc.content)
			if err := Update(tc.fn); err == nil {
				t.Fatal("no error")
			}
			if got := readString(t, path); got != tc.content {
				t.Fatalf("the file is now %q", got)
			}
		})
	}
}

// A power cut between the write and the rename leaves part of a new file under
// its temporary name. The settings are still the old ones, and can be saved.
func TestATornTemporaryFileIsNotTheConfiguration(t *testing.T) {
	path := useConfigFile(t, "proto: http\n"+testPorts)
	torn := filepath.Join(filepath.Dir(path), ".server.yaml.tmp-1")
	if err := os.WriteFile(torn, []byte("proto: htt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if conf, err := Read(); err != nil || conf.Proto != "http" {
		t.Fatalf("read %+v, %v", conf, err)
	}
	if err := Update(func(c *Config) error { c.Proto = "https"; return nil }); err != nil {
		t.Fatal(err)
	}
	if conf, err := Read(); err != nil || conf.Proto != "https" || conf.Port.Http != 80 {
		t.Fatalf("read %+v, %v", conf, err)
	}
}

func TestASaveKeepsTheModeAndUnknownKeys(t *testing.T) {
	path := useConfigFile(t, "PROTO: http\n"+testPorts+`anchored: &a [1]
aliased: *a
newer:
  deep:
    - one
vnc:
  port: "5901"
  newerKey: kept
`)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Update(func(c *Config) error { c.Proto = "https"; return nil }); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	conf, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if conf.Proto != "https" || conf.VNC.Port != 5901 {
		t.Fatalf("proto %q, VNC port %d", conf.Proto, conf.VNC.Port)
	}
	got := readString(t, path)
	for _, want := range []string{"newer:\n    deep:\n        - one\n", "newerKey: kept", "anchored:"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is gone from\n%s", want, got)
		}
	}
	if strings.Contains(got, "PROTO") || strings.Contains(got, "aliased") {
		t.Errorf("the file is\n%s", got)
	}
}

func TestABlockIsSavedAndApplied(t *testing.T) {
	useConfigFile(t, testPorts)
	block := NewBlock(func(c *Config) *VNC { return &c.VNC })
	original := block.Get()
	t.Cleanup(func() { GetInstance().VNC = original })

	want := VNC{Enabled: true, Port: 5999}
	if err := block.Set(want); err != nil {
		t.Fatal(err)
	}
	conf, err := Read()
	if err != nil || conf.VNC != want || block.Get() != want {
		t.Fatalf("saved %+v, running %+v, %v", conf.VNC, block.Get(), err)
	}

	useConfigFile(t, "port: [")
	if err := block.Set(VNC{Port: 1}); err == nil {
		t.Fatal("no error")
	}
	if block.Get() != want {
		t.Fatalf("a failed save changed the running value to %+v", block.Get())
	}
}
