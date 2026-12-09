package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// fallbackVersion is only used when no matching manifest.json can be located
// next to the executable (unusual layouts, `go run`, tests). Normal startup
// always resolves the on-disk manifest, so this is a last resort — keep it in
// sync with manifest.json only for that case.
// last-resort value only; the on-disk manifest normally wins. The repo test
// TestFallbackMatchesRepoManifest keeps this in sync with manifest.json.
const fallbackVersion = "0.1.2"

// resolveVersion reports the plugin version the host expects for this binary.
//
// The plugin CLI never injects a version at build time (its Go build is only
// `go build -trimpath -o …`, no -ldflags -X), while the host rejects a
// sidecar whose plugin/initialize identity differs from the loaded manifest
// ("Plugin backend identity … does not match manifest …"). The manifest.json
// shipped inside the package is therefore the single source of truth.
//
// Layouts covered (both verified against the CLI and the .dbxp layout):
//
//	dev:       <project>/bin/<name>            -> <project>/manifest.json
//	installed: <root>/bin/<target>/<name>      -> <root>/manifest.json
func resolveVersion() string {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("version: cannot locate executable: %v", err)
		return fallbackVersion
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return versionFrom(exe)
}

// versionFrom walks up from the executable looking for the manifest.json that
// belongs to this plugin (same id), and returns its version.
func versionFrom(exe string) string {
	dir := filepath.Dir(exe)
	for depth := 0; depth < 5; depth++ {
		data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err == nil {
			var manifest struct {
				ID      string `json:"id"`
				Version string `json:"version"`
			}
			if json.Unmarshal(data, &manifest) == nil && manifest.ID == pluginID && manifest.Version != "" {
				return manifest.Version
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	log.Printf("version: no manifest.json with id %s above %s; using fallback %s", pluginID, exe, fallbackVersion)
	return fallbackVersion
}
