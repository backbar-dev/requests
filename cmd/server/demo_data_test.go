package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

func TestDemoFirstStartAndRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")
	cfg := config.Config{PublicURL: config.DemoURL, SQLitePath: path}
	for _, name := range []string{"machine", "app.db.demo-new", "app.db.demo-new-wal"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("marker"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	open := func() string {
		t.Helper()
		s, err := openDatabase(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		demo, err := s.ForDemo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return demo.DemoGeneration()
	}
	first := open()
	if first == "" || open() != first {
		t.Fatal("restart lost the original visit")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "machine")); err != nil || string(got) != "marker" {
		t.Fatal("server marker changed")
	}
	for _, name := range []string{"app.db.demo-new", "app.db.demo-new-wal"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("leftover %s: %v", name, err)
		}
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepareDemoData(config.DemoURL, path); !errors.Is(err, store.ErrDemoExists) {
		t.Fatalf("preparing over an existing database: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("preparation changed the existing database")
	}
	next := filepath.Join(t.TempDir(), "app.db")
	if err := prepareDemoData(config.DemoURL, next); err != nil {
		t.Fatal(err)
	}
	cfg.SQLitePath = next
	if open() == first {
		t.Fatal("the reset reused the previous visit")
	}
}

func TestOrdinaryInstallationDoesNotBecomeDemo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")
	for _, address := range []string{"", "https://ordinary.example.org", config.DemoURL + "/"} {
		if err := prepareDemoData(address, path); err == nil {
			t.Fatalf("prepared data for %q", address)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("wrong address changed the directory")
	}
	for _, address := range []string{"https://ordinary.example.org", config.DemoURL} {
		s, err := openDatabase(t.Context(), config.Config{PublicURL: address, SQLitePath: path})
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.ForDemo(t.Context())
		s.Close()
		if err == nil {
			t.Fatal("ordinary database gained demo data")
		}
	}
}
