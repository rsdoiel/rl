package rl

import (
	"strings"
)

const (
    // Version number of release
    Version = "0.0.0"

    // ReleaseDate, the date version.go was generated
    ReleaseDate = "2026-10-25"

    // ReleaseHash, the Git hash when version.go was generated
    ReleaseHash = "c9bebc3"

)

// FmtHelp lets you process a text block with simple curly brace markup.
func FmtHelp(src string, appName string, version string, releaseDate string, releaseHash string) string {
	m := map[string]string {
		"{app_name}": appName,
		"{version}": version,
		"{release_date}": releaseDate,
		"{release_hash}": releaseHash,
	}
	for k, v := range m {
		if strings.Contains(src, k) {
			src = strings.ReplaceAll(src, k, v)
		}
	}
	return src
}

