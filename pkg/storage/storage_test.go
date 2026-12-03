package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"vibe-go/pkg/models"
)

func TestStorageLoad(t *testing.T) {
	s := NewStorageWithDir(t.TempDir())

	settings := s.LoadSettings()
	if settings.SplitMode == "" {
		t.Errorf("Expected non-empty SplitMode")
	}

	nodes := s.LoadNodes()
	t.Logf("Loaded %d nodes from storage", len(nodes))

	subs := s.LoadSubscriptions()
	t.Logf("Loaded %d subscriptions from storage", len(subs))

	rules := s.LoadRules()
	t.Logf("Loaded %d rules from storage", len(rules))
}

func TestStorageSaveLoadWarpDetour(t *testing.T) {
	s := NewStorageWithDir(t.TempDir())
	initial := s.LoadSettings()

	// Toggle to opposite
	target := !initial.WarpDetour
	initial.WarpDetour = target
	if err := s.SaveSettings(initial); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	reloaded := s.LoadSettings()
	if reloaded.WarpDetour != target {
		t.Fatalf("Expected WarpDetour to be %v, got %v", target, reloaded.WarpDetour)
	}

	// Toggle back
	initial.WarpDetour = !target
	if err := s.SaveSettings(initial); err != nil {
		t.Fatalf("SaveSettings revert failed: %v", err)
	}

	reloaded2 := s.LoadSettings()
	if reloaded2.WarpDetour != !target {
		t.Fatalf("Expected WarpDetour to revert to %v, got %v", !target, reloaded2.WarpDetour)
	}
}

func TestStorageFilesOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	s := NewStorageWithDir(dir)
	if err := s.SaveSettings(s.LoadSettings()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveNodes([]models.Node{{ID: "n", UUID: "secret"}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.json", "nodes.json", "user_nodes.json"} {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
			t.Errorf("%s mode = %v, want 0600", name, st.Mode().Perm())
		}
	}
}

func TestCustomListIDCannotEscapeDataDir(t *testing.T) {
	root := t.TempDir()
	s := NewStorageWithDir(filepath.Join(root, "app"))
	evil := []models.CustomList{{ID: "../../pwned", Domains: []string{"x.com"}}, {ID: "ok", Domains: []string{"y.com"}}}
	if err := s.SaveCustomLists(evil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "pwned.json")); err == nil {
		t.Fatal("list ID escaped the data directory")
	}
	if _, err := os.Stat(filepath.Join(root, "app", "custom_lists_data", "ok.json")); err != nil {
		t.Fatalf("valid list cache not written: %v", err)
	}
}
