//go:build !windows

package singbox

import "os/exec"

const coreBinaryName = "sing-box"

func hideWindow(*exec.Cmd) {}

// killStaleCore is a no-op: only Windows needs to clean up orphaned core processes by name.
func killStaleCore() {}
