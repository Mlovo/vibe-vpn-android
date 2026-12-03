package singbox

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"vibe-go/pkg/models"
)

func TestGenerateConfigVLESS(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{
		ID:          "vless-test",
		Name:        "Test VLESS Reality",
		Protocol:    "vless",
		Server:      "1.1.1.1",
		Port:        443,
		UUID:        "00000000-0000-0000-0000-000000000000",
		Security:    "reality",
		SNI:         "cloudflare.com",
		Fingerprint: "chrome",
		PublicKey:   "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA",
		ShortID:     "0123456789abcdef",
	}

	settings := models.Settings{
		SplitMode:   "whitelist",
		BypassLAN:   true,
		BypassRU:    true,
		AdBlock:     true,
		StrictRoute: false,
		MTU:         1400,
	}

	rules := []models.AppRule{
		{
			Name:     "firefox.exe",
			Path:     `C:\Program Files\Mozilla Firefox\firefox.exe`,
			Enabled:  true,
			IsCustom: true,
		},
	}

	cfgBytes, err := b.GenerateConfig("whitelist", rules, node, settings)
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}

	tmpFile := filepath.Join(os.TempDir(), "test_vless_check.json")
	if err := os.WriteFile(tmpFile, cfgBytes, 0644); err != nil {
		t.Fatalf("Failed to write tmp file: %v", err)
	}
	defer os.Remove(tmpFile)

	appData := os.Getenv("APPDATA")
	sbPath := filepath.Join(appData, "VPN", "core", "sing-box.exe")
	if _, err := os.Stat(sbPath); err != nil {
		t.Skip("sing-box.exe not found at APPDATA/VPN/core")
	}

	out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput()
	if err != nil {
		t.Fatalf("sing-box check failed: %v\nOutput: %s\nConfig:\n%s", err, string(out), string(cfgBytes))
	}
}

func TestGenerateConfigAWG(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{
		ID:            "awg-test",
		Name:          "Test AWG WARP",
		Protocol:      "wireguard",
		Server:        "162.159.192.1",
		Port:          500,
		PrivateKey:    "aGVsbG93b3JsZGhlbGxvd29ybGRoZWxsb3dvcmxkMQ==",
		PeerPublicKey: "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
		LocalAddress:  "172.16.0.2/32",
		Reserved:      []int{1, 2, 3},
		AWG: map[string]interface{}{
			"jc":   120,
			"jmin": 23,
			"jmax": 911,
			"s1":   0,
			"s2":   0,
			"h1":   1,
			"h2":   2,
			"h3":   3,
			"h4":   4,
		},
	}

	settings := models.Settings{
		SplitMode: "global",
		BypassLAN: true,
		MTU:       1280,
	}

	cfgBytes, err := b.GenerateConfig("global", nil, node, settings)
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}

	tmpFile := filepath.Join(os.TempDir(), "test_awg_check.json")
	if err := os.WriteFile(tmpFile, cfgBytes, 0644); err != nil {
		t.Fatalf("Failed to write tmp file: %v", err)
	}
	defer os.Remove(tmpFile)

	appData := os.Getenv("APPDATA")
	sbPath := filepath.Join(appData, "VPN", "core", "sing-box.exe")
	if _, err := os.Stat(sbPath); err != nil {
		t.Skip("sing-box.exe not found at APPDATA/VPN/core")
	}

	out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput()
	if err != nil {
		t.Fatalf("sing-box check failed: %v\nOutput: %s\nConfig:\n%s", err, string(out), string(cfgBytes))
	}
}

func TestGenerateConfigWarpDetour(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{
		ID:          "vless-test",
		Name:        "Test VLESS Reality with WARP Detour",
		Protocol:    "vless",
		Server:      "1.1.1.1",
		Port:        443,
		UUID:        "00000000-0000-0000-0000-000000000000",
		Security:    "reality",
		SNI:         "cloudflare.com",
		Fingerprint: "chrome",
		PublicKey:   "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA",
		ShortID:     "0123456789abcdef",
	}

	settings := models.Settings{
		SplitMode:   "global",
		BypassLAN:   true,
		BypassRU:    true,
		AdBlock:     true,
		StrictRoute: false,
		KillSwitch:  true,
		WarpDetour:  true,
		MTU:         1400,
	}

	cfgBytes, err := b.GenerateConfig("global", nil, node, settings)
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}

	tmpFile := filepath.Join(os.TempDir(), "test_warp_detour_check.json")
	if err := os.WriteFile(tmpFile, cfgBytes, 0644); err != nil {
		t.Fatalf("Failed to write tmp file: %v", err)
	}
	defer os.Remove(tmpFile)

	appData := os.Getenv("APPDATA")
	sbPath := filepath.Join(appData, "VPN", "core", "sing-box.exe")
	if _, err := os.Stat(sbPath); err != nil {
		t.Skip("sing-box.exe not found at APPDATA/VPN/core")
	}

	out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput()
	if err != nil {
		t.Fatalf("sing-box check failed: %v\nOutput: %s\nConfig:\n%s", err, string(out), string(cfgBytes))
	}
}

func TestGenerateConfigDirectDNSLocal(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{
		ID:          "vless-test",
		Name:        "Test VLESS Reality with Direct DNS Local",
		Protocol:    "vless",
		Server:      "1.1.1.1",
		Port:        443,
		UUID:        "00000000-0000-0000-0000-000000000000",
		Security:    "reality",
		SNI:         "cloudflare.com",
		Fingerprint: "chrome",
		PublicKey:   "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA",
		ShortID:     "0123456789abcdef",
	}

	settings := models.Settings{
		SplitMode:   "whitelist",
		DirectDNS:   "local",
		BypassRU:    false,
		StrictRoute: false,
		MTU:         1400,
	}

	cfgBytes, err := b.GenerateConfig("whitelist", nil, node, settings)
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}

	tmpFile := filepath.Join(os.TempDir(), "test_direct_dns_local_check.json")
	if err := os.WriteFile(tmpFile, cfgBytes, 0644); err != nil {
		t.Fatalf("Failed to write tmp file: %v", err)
	}
	defer os.Remove(tmpFile)

	appData := os.Getenv("APPDATA")
	sbPath := filepath.Join(appData, "VPN", "core", "sing-box.exe")
	if _, err := os.Stat(sbPath); err != nil {
		t.Skip("sing-box.exe not found at APPDATA/VPN/core")
	}

	out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput()
	if err != nil {
		t.Fatalf("sing-box check failed with DirectDNS=local: %v\nOutput: %s\nConfig:\n%s", err, string(out), string(cfgBytes))
	}
}

func TestGenerateConfigExtraProtocols(t *testing.T) {
	b := NewConfigBuilder()
	settings := models.Settings{
		SplitMode: "global",
		BypassLAN: true,
		MTU:       1400,
	}

	nodes := []models.Node{
		{
			ID:         "ss-test",
			Name:       "Test SS",
			Protocol:   "ss",
			Server:     "1.1.1.1",
			Port:       8388,
			Encryption: "aes-256-gcm",
			Password:   "secret",
		},
		{
			ID:          "trojan-ws-test",
			Name:        "Test Trojan WS",
			Protocol:    "trojan",
			Server:      "1.1.1.1",
			Port:        443,
			Password:    "secret",
			SNI:         "example.com",
			Network:     "ws",
			Path:        "/ws",
			Host:        "cdn.example.com",
			Fingerprint: "chrome",
		},
		{
			ID:          "vmess-grpc-test",
			Name:        "Test VMess gRPC",
			Protocol:    "vmess",
			Server:      "1.1.1.1",
			Port:        443,
			UUID:        "00000000-0000-0000-0000-000000000000",
			Encryption:  "auto",
			Security:    "tls",
			SNI:         "example.com",
			Network:     "grpc",
			ServiceName: "grpc-svc",
		},
	}

	appData := os.Getenv("APPDATA")
	sbPath := filepath.Join(appData, "VPN", "core", "sing-box.exe")
	_, sbErr := os.Stat(sbPath)

	for _, n := range nodes {
		nodeCopy := n
		cfgBytes, err := b.GenerateConfig("global", nil, &nodeCopy, settings)
		if err != nil {
			t.Fatalf("GenerateConfig error for %s: %v", n.ID, err)
		}
		if sbErr == nil {
			tmpFile := filepath.Join(os.TempDir(), "test_"+n.ID+".json")
			if err := os.WriteFile(tmpFile, cfgBytes, 0644); err != nil {
				t.Fatalf("Failed to write tmp file: %v", err)
			}
			out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput()
			os.Remove(tmpFile)
			if err != nil {
				t.Fatalf("sing-box check failed for %s: %v\nOutput: %s\nConfig:\n%s", n.ID, err, string(out), string(cfgBytes))
			}
		}
	}
}

func TestWhitelistDiscordRouting(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{Protocol: "vless", Server: "1.1.1.1", Port: 443, UUID: "00000000-0000-0000-0000-000000000000"}
	rules := []models.AppRule{{Name: "Discord.exe", Enabled: true}}
	cfgBytes, err := b.GenerateConfig("whitelist", rules, node, models.Settings{SplitMode: "whitelist"})
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}
	var cfg struct {
		Route struct {
			Rules []struct {
				Outbound     string   `json:"outbound"`
				ProcessName  []string `json:"process_name"`
				DomainSuffix []string `json:"domain_suffix"`
			} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		t.Fatal(err)
	}
	var gotProc, gotUpdate, gotDomain bool
	for _, r := range cfg.Route.Rules {
		if r.Outbound != "proxy-out" {
			continue
		}
		for _, p := range r.ProcessName {
			gotProc = gotProc || p == "Discord.exe"
			gotUpdate = gotUpdate || p == "Update.exe"
		}
		for _, d := range r.DomainSuffix {
			gotDomain = gotDomain || d == "discord.com"
		}
	}
	if !gotProc || !gotUpdate || !gotDomain {
		t.Fatalf("discord routing incomplete: proc=%v update=%v domain=%v", gotProc, gotUpdate, gotDomain)
	}
}

func TestCustomListManualRulesMerged(t *testing.T) {
	b := NewConfigBuilder()
	node := &models.Node{ID: "n", Protocol: "vless", Server: "1.1.1.1", Port: 443, UUID: "00000000-0000-0000-0000-000000000000"}
	settings := models.Settings{
		SplitMode: "whitelist",
		MTU:       1400,
		CustomLists: []models.CustomList{{
			ID: "l", Name: "l", URL: "https://example.com/list.txt", Action: "direct", Enabled: true,
			Domains: []string{"downloaded.com"}, IPs: []string{"1.1.1.0/24"},
			ManualDomains: []string{"manual.com"}, ManualIPs: []string{"2.2.2.2/32"},
		}},
	}
	cfgBytes, err := b.GenerateConfig("whitelist", nil, node, settings)
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}
	var cfg struct {
		Route struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
		DNS struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"dns"`
	}
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		t.Fatal(err)
	}
	has := func(rules []map[string]interface{}, key string, want ...string) bool {
		for _, r := range rules {
			vals, _ := r[key].([]interface{})
			got := map[string]bool{}
			for _, v := range vals {
				got[v.(string)] = true
			}
			ok := true
			for _, w := range want {
				ok = ok && got[w]
			}
			if ok {
				return true
			}
		}
		return false
	}
	if !has(cfg.Route.Rules, "domain_suffix", "downloaded.com", "manual.com") {
		t.Error("route rules missing merged domains")
	}
	if !has(cfg.Route.Rules, "ip_cidr", "1.1.1.0/24", "2.2.2.2/32") {
		t.Error("route rules missing merged IPs")
	}
	if !has(cfg.DNS.Rules, "domain_suffix", "downloaded.com", "manual.com") {
		t.Error("dns rules missing merged domains")
	}
}

type platformConfig struct {
	Inbounds []map[string]interface{} `json:"inbounds"`
	Route    struct {
		FindProcess *bool                    `json:"find_process"`
		Rules       []map[string]interface{} `json:"rules"`
	} `json:"route"`
	Experimental struct {
		ClashAPI struct {
			Secret string `json:"secret"`
		} `json:"clash_api"`
	} `json:"experimental"`
}

func generatePlatformConfig(t *testing.T, platform, mode string, rules []models.AppRule) ([]byte, platformConfig) {
	t.Helper()
	b := NewConfigBuilder()
	b.SetPlatform(platform)
	node := &models.Node{Protocol: "vless", Server: "1.1.1.1", Port: 443, UUID: "00000000-0000-0000-0000-000000000000"}
	cfgBytes, err := b.GenerateConfig(mode, rules, node, models.Settings{SplitMode: mode, MTU: 1400})
	if err != nil {
		t.Fatalf("GenerateConfig error: %v", err)
	}
	var cfg platformConfig
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfgBytes, cfg
}

func appRule(cfg platformConfig, outbound string) map[string]interface{} {
	for _, r := range cfg.Route.Rules {
		_, pkg := r["package_name"]
		_, proc := r["process_name"]
		_, path := r["process_path"]
		if r["outbound"] == outbound && (pkg || proc || path) {
			return r
		}
	}
	return nil
}

func TestGenerateConfigAndroid(t *testing.T) {
	rules := []models.AppRule{
		{Name: "org.telegram.messenger", Enabled: true},
		{Name: "com.android.chrome", Path: "/ignored", IsCustom: true, Enabled: true},
		{Name: "com.disabled.app", Enabled: false},
	}
	for mode, outbound := range map[string]string{"whitelist": "proxy-out", "blacklist": "direct"} {
		cfgBytes, cfg := generatePlatformConfig(t, PlatformAndroid, mode, rules)

		r := appRule(cfg, outbound)
		if r == nil {
			t.Fatalf("%s: no app rule routed to %s", mode, outbound)
		}
		if _, ok := r["process_name"]; ok {
			t.Errorf("%s: android rule must not use process_name: %v", mode, r)
		}
		if _, ok := r["process_path"]; ok {
			t.Errorf("%s: android rule must not use process_path: %v", mode, r)
		}
		pkgs, _ := r["package_name"].([]interface{})
		if len(pkgs) != 2 || pkgs[0] != "org.telegram.messenger" || pkgs[1] != "com.android.chrome" {
			t.Errorf("%s: package_name = %v", mode, pkgs)
		}
		if _, ok := cfg.Inbounds[0]["interface_name"]; ok {
			t.Errorf("%s: android tun inbound must not set interface_name", mode)
		}
		if cfg.Route.FindProcess != nil {
			t.Errorf("%s: android route must not set find_process", mode)
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(cfgBytes, &raw); err != nil {
			t.Fatal(err)
		}
		if _, ok := raw["experimental"]; ok {
			t.Errorf("%s: android config must not contain experimental.clash_api", mode)
		}
		checkWithSingBox(t, cfgBytes)
	}
}

func TestGenerateConfigWindowsDefault(t *testing.T) {
	rules := []models.AppRule{{Name: "firefox.exe", Path: `C:\ff\firefox.exe`, IsCustom: true, Enabled: true}}
	for _, platform := range []string{"", PlatformWindows} {
		_, cfg := generatePlatformConfig(t, platform, "whitelist", rules)
		r := appRule(cfg, "proxy-out")
		if r == nil || r["process_name"] == nil || r["process_path"] == nil || r["package_name"] != nil {
			t.Errorf("platform %q: want process_name+process_path rule, got %v", platform, r)
		}
		if cfg.Inbounds[0]["interface_name"] != "vpn-tun" {
			t.Errorf("platform %q: interface_name = %v", platform, cfg.Inbounds[0]["interface_name"])
		}
		if cfg.Route.FindProcess == nil || !*cfg.Route.FindProcess {
			t.Errorf("platform %q: find_process must be true", platform)
		}
	}
}

func TestClashSecretRandomPerConfig(t *testing.T) {
	cfgA, a := generatePlatformConfig(t, "", "global", nil)
	_, b := generatePlatformConfig(t, "", "global", nil)
	if a.Experimental.ClashAPI.Secret == "" || a.Experimental.ClashAPI.Secret == b.Experimental.ClashAPI.Secret {
		t.Fatalf("clash secrets must be non-empty and differ: %q %q", a.Experimental.ClashAPI.Secret, b.Experimental.ClashAPI.Secret)
	}
	if got := clashSecretFrom(cfgA); got != a.Experimental.ClashAPI.Secret {
		t.Fatalf("controller reads secret %q, config has %q", got, a.Experimental.ClashAPI.Secret)
	}
}

// checkWithSingBox runs `sing-box check` when a binary is available: $SINGBOX_BIN, else the desktop install.
func checkWithSingBox(t *testing.T, cfgBytes []byte) {
	t.Helper()
	sbPath := os.Getenv("SINGBOX_BIN")
	if sbPath == "" {
		sbPath = filepath.Join(os.Getenv("APPDATA"), "VPN", "core", "sing-box.exe")
		if _, err := os.Stat(sbPath); err != nil {
			t.Log("sing-box check skipped: set SINGBOX_BIN or install it to APPDATA/VPN/core")
			return
		}
	}
	tmpFile := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(tmpFile, cfgBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(sbPath, "check", "-c", tmpFile).CombinedOutput(); err != nil {
		t.Fatalf("sing-box check failed: %v\nOutput: %s\nConfig:\n%s", err, out, cfgBytes)
	}
}
