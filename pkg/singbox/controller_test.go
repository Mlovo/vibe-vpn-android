//go:build !windows

package singbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartWritesConfigOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	c := NewControllerWithDir(dir)
	if err := c.Start([]byte(`{}`)); err == nil {
		t.Fatal("Start must fail without a core binary")
	}
	st, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0600 {
		t.Fatalf("config.json mode = %v, want 0600", st.Mode().Perm())
	}
}
