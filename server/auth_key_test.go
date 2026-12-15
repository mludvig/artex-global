package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrCreateJWTKeyPersists(t *testing.T) {
	keyDir, dataDir := t.TempDir(), t.TempDir()
	first, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("key changed across calls; sessions would be invalidated on restart")
	}
	info, err := os.Stat(filepath.Join(keyDir, jwtKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key mode = %o, want 600", perm)
	}
}

func TestLoadOrCreateJWTKeyCreatesDir(t *testing.T) {
	keyDir := filepath.Join(t.TempDir(), "nested", "secrets")
	if _, err := loadOrCreateJWTKey(keyDir, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keyDir, jwtKeyFilename)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadOrCreateJWTKeyMigratesLegacyKey(t *testing.T) {
	keyDir, dataDir := t.TempDir(), t.TempDir()
	want := []byte(strings.Repeat("l", 32))
	legacy := filepath.Join(dataDir, jwtKeyFilename)
	if err := os.WriteFile(legacy, want, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("legacy key not reused; existing sessions would be invalidated")
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy key still present at %s", legacy)
	}
}
