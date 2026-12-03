//go:build windows

package singbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// NewController uses the desktop data directory %APPDATA%\VPN.
func NewController() *Controller {
	return NewControllerWithDir(filepath.Join(os.Getenv("APPDATA"), "VPN"))
}

const coreBinaryName = "sing-box.exe"

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}

// killStaleCore terminates previous or orphaned sing-box instances.
func killStaleCore() {
	killCmd := exec.Command("taskkill", "/F", "/IM", coreBinaryName)
	killCmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	_ = killCmd.Run()
}
