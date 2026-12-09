package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const manifestTemplate = `{
  "id": "%s",
  "version": "%s"
}
`

func writeManifest(t *testing.T, dir, id, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf(manifestTemplate, id, version)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Installed .dbxp layout: <root>/bin/<target>/activemq + <root>/manifest.json
func TestVersionFromInstalledLayout(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, pluginID, "9.9.9")
	exe := filepath.Join(root, "bin", "linux-arm64", "activemq")
	touch(t, exe)
	if got := versionFrom(exe); got != "9.9.9" {
		t.Fatalf("installed layout: got %q, want 9.9.9", got)
	}
}

// Dev host layout: <project>/bin/activemq + <project>/manifest.json
func TestVersionFromDevLayout(t *testing.T) {
	project := t.TempDir()
	writeManifest(t, project, pluginID, "8.8.8")
	exe := filepath.Join(project, "bin", "activemq")
	touch(t, exe)
	if got := versionFrom(exe); got != "8.8.8" {
		t.Fatalf("dev layout: got %q, want 8.8.8", got)
	}
}

// A nearer manifest for a different plugin must be skipped in favour of ours.
func TestVersionSkipsForeignManifest(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, pluginID, "7.7.7")
	writeManifest(t, filepath.Join(root, "bin"), "com.other.plugin", "1.2.3")
	exe := filepath.Join(root, "bin", "linux-x64", "activemq")
	touch(t, exe)
	if got := versionFrom(exe); got != "7.7.7" {
		t.Fatalf("foreign manifest: got %q, want 7.7.7", got)
	}
}

// The fallback must not drift from manifest.json: that exact drift shipped in
// v0.1.1 and made the host refuse to load the plugin.
func TestFallbackMatchesRepoManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != fallbackVersion {
		t.Fatalf("fallbackVersion %q != manifest.json version %q", fallbackVersion, manifest.Version)
	}
}

// No manifest at all → documented fallback, never an empty identity.
func TestVersionFallsBackWhenManifestMissing(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "bin", "activemq")
	touch(t, exe)
	if got := versionFrom(exe); got != fallbackVersion {
		t.Fatalf("fallback: got %q, want %q", got, fallbackVersion)
	}
	if fallbackVersion == "" {
		t.Fatal("fallbackVersion must not be empty")
	}
}
