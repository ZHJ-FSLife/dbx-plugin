package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The fallback must stay byte-identical to the shipped manifest version, or
// the host rejects the sidecar identity on every platform (v0.1.1 incident).
func TestFallbackMatchesRepoManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifest.json"))
	if err != nil {
		t.Fatalf("read repo manifest: %v", err)
	}
	var manifest struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse repo manifest: %v", err)
	}
	if manifest.ID != pluginID {
		t.Errorf("manifest id = %q, want %q", manifest.ID, pluginID)
	}
	if manifest.Version != fallbackVersion {
		t.Errorf("fallbackVersion = %q, want manifest version %q", fallbackVersion, manifest.Version)
	}
}

func TestVersionFromWalksUpToManifest(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"id": pluginID, "version": "9.9.9"})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	got := versionFrom(filepath.Join(bin, "dbx-plugin-apiload"))
	if got != "9.9.9" {
		t.Errorf("versionFrom = %q, want 9.9.9", got)
	}
}

func TestVersionFromIgnoresForeignManifest(t *testing.T) {
	dir := t.TempDir()
	payload, _ := json.Marshal(map[string]string{"id": "other.plugin", "version": "5.0.0"})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := versionFrom(filepath.Join(dir, "exe")); got != fallbackVersion {
		t.Errorf("versionFrom = %q, want fallback %q (foreign id must be ignored)", got, fallbackVersion)
	}
}
