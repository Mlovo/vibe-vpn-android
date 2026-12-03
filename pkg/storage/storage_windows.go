//go:build windows

package storage

import (
	"os"
	"path/filepath"
)

// NewStorage uses the desktop data directory %APPDATA%\VPN; other platforms call NewStorageWithDir.
func NewStorage() *Storage {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData = "."
	}
	return NewStorageWithDir(filepath.Join(appData, "VPN"))
}
