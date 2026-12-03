//go:build !windows

package storage

import "github.com/google/uuid"

// GetMachineHWID has no portable machine ID source; platforms pass their own HWID via Settings
// (Android: hash of ANDROID_ID), so this only fills an empty value, like the Windows fallback.
func GetMachineHWID() string {
	return uuid.New().String()
}
