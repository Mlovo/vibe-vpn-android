package mobile

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"vibe-go/pkg/models"
)

const (
	vlessLink  = "vless://00000000-0000-0000-0000-000000000000@1.1.1.1:443?security=reality&sni=cloudflare.com&pbk=AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA&sid=01&fp=chrome#Test"
	trojanLink = "trojan://secretpass@2.2.2.2:443?sni=tr.example.com#Trojan"
	wgConf     = `[Interface]
PrivateKey = aGVsbG93b3JsZHByaXZhdGVrZXkxMjM0NTY3ODkwMTI=
Address = 172.16.0.2/32

[Peer]
PublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=
Endpoint = 162.159.192.1:2408
`
)

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func decode[T any](t *testing.T, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad JSON %q: %v", s, err)
	}
	return v
}

func TestInitRequired(t *testing.T) {
	mu.Lock()
	st = nil
	mu.Unlock()
	if _, err := ParseLink(vlessLink); err == nil {
		t.Fatal("expected error before Init")
	}
	if err := Init("  "); err == nil {
		t.Fatal("expected error for empty dir")
	}
}

func TestParseLinkAddsOnce(t *testing.T) {
	setup(t)
	first, err := ParseLink(vlessLink)
	if err != nil {
		t.Fatal(err)
	}
	node := decode[models.Node](t, first)
	if node.Protocol != "vless" || node.Server != "1.1.1.1" {
		t.Fatalf("unexpected node %+v", node)
	}
	if _, err := ParseLink(vlessLink); err != nil {
		t.Fatal(err)
	}
	if n := len(st.LoadNodes()); n != 1 {
		t.Fatalf("duplicate link stored %d times", n)
	}
	if _, err := ParseLink("garbage"); err == nil {
		t.Fatal("expected error for malformed link")
	}
}

func TestSubscriptionAddAndRefresh(t *testing.T) {
	setup(t)
	var body atomic.Value
	body.Store(vlessLink)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=3; expire=4")
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(body.Load().(string)))))
	}))
	defer srv.Close()

	if _, err := ParseLink(trojanLink); err != nil { // manual node must survive refresh
		t.Fatal(err)
	}
	added := decode[[]models.Node](t, must(AddSubscription("sub", srv.URL)))
	if len(added) != 1 || added[0].SubscriptionName != "sub" {
		t.Fatalf("unexpected subscription nodes %+v", added)
	}
	if subs := st.LoadSubscriptions(); len(subs) != 1 || subs[0].Total != 3 || !subs[0].HasUserInfo {
		t.Fatalf("subscription not stored: %+v", subs)
	}

	body.Store(vlessLink + "\n" + strings.Replace(vlessLink, "1.1.1.1", "3.3.3.3", 1))
	all := decode[[]models.Node](t, must(RefreshSubscriptions()))
	if len(all) != 3 {
		t.Fatalf("want manual + 2 refreshed nodes, got %d: %+v", len(all), all)
	}
	if subs := st.LoadSubscriptions(); subs[0].Count != 2 {
		t.Fatalf("subscription count not updated: %+v", subs)
	}

	if _, err := AddSubscription("", srv.URL); err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestImportWireguardAndBuildConfig(t *testing.T) {
	setup(t)
	if _, err := BuildConfig(""); err == nil {
		t.Fatal("expected error without nodes")
	}
	if _, err := ParseLink(vlessLink); err != nil {
		t.Fatal(err)
	}
	wg := decode[models.Node](t, must(ImportWireguardConf(wgConf, "home.conf")))
	if st.LoadSettings().ActiveNodeID != wg.ID {
		t.Fatal("imported WireGuard node must become active")
	}

	cfg := decode[map[string]interface{}](t, must(BuildConfig("")))
	if _, ok := cfg["experimental"]; ok {
		t.Error("android config must not contain clash_api")
	}
	inbound := cfg["inbounds"].([]interface{})[0].(map[string]interface{})
	if _, ok := inbound["interface_name"]; ok {
		t.Error("android tun must not set interface_name")
	}
	if eps, _ := cfg["endpoints"].([]interface{}); len(eps) != 1 {
		t.Errorf("active WireGuard node must become the endpoint, got %v", cfg["endpoints"])
	}

	if _, err := BuildConfig("{"); err == nil {
		t.Fatal("expected error for invalid state JSON")
	}
}

func TestBuildConfigExplicitState(t *testing.T) {
	setup(t)
	state := `{
		"settings": {"split_mode": "whitelist", "mtu": 1400},
		"node": {"id": "n", "protocol": "vless", "server": "1.1.1.1", "port": 443, "uuid": "00000000-0000-0000-0000-000000000000"},
		"rules": [{"name": "org.telegram.messenger", "enabled": true}]
	}`
	out := must(BuildConfig(state))
	if !strings.Contains(out, `"package_name"`) || strings.Contains(out, `"process_name"`) {
		t.Fatalf("whitelist rule must use package_name:\n%s", out)
	}
}

func TestPingNodesInput(t *testing.T) {
	if _, err := PingNodes("nope"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if got := must(PingNodes("[]")); got != "{}" {
		t.Fatalf("PingNodes([]) = %s", got)
	}
}

func TestProfileRoundTrip(t *testing.T) {
	setup(t)
	if _, err := ParseLink(vlessLink); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRules([]models.AppRule{{Name: "org.telegram.messenger", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	exported := must(ExportProfile())

	setup(t) // fresh data dir
	summary := decode[map[string]int](t, must(ImportProfile(exported)))
	if summary["nodes"] != 1 {
		t.Fatalf("summary %v", summary)
	}
	if len(st.LoadNodes()) != 1 || len(st.LoadRules()) != 1 || st.LoadSettings().SplitMode == "" {
		t.Fatal("profile not restored")
	}
	if _, err := ImportProfile("not json"); err == nil {
		t.Fatal("expected error for invalid profile")
	}
}

func TestGenerateWarp(t *testing.T) {
	if testing.Short() {
		t.Skip("registers a device via the Cloudflare WARP API")
	}
	setup(t)
	node := decode[models.Node](t, must(GenerateWarp("AmneziaWG")))
	if node.PrivateKey == "" || st.LoadSettings().ActiveNodeID != node.ID {
		t.Fatalf("unexpected WARP node %+v", node)
	}
}

func must(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}

func TestListAndSetActiveNode(t *testing.T) {
	setup(t)
	vless := decode[models.Node](t, must(ParseLink(vlessLink)))
	trojan := decode[models.Node](t, must(ParseLink(trojanLink)))
	out := must(ListNodes())
	if strings.Contains(out, "secretpass") || strings.Contains(out, "00000000-0000") {
		t.Fatalf("ListNodes leaks secrets: %s", out)
	}
	list := decode[struct {
		ActiveID string `json:"active_id"`
		Nodes    []struct {
			ID       string `json:"id"`
			Protocol string `json:"protocol"`
		} `json:"nodes"`
	}](t, out)
	if len(list.Nodes) != 2 || list.Nodes[1].Protocol != "trojan" {
		t.Fatalf("unexpected list %+v", list)
	}
	if err := SetActiveNode(trojan.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(must(BuildConfig("")), `"trojan"`) {
		t.Fatal("BuildConfig must use the active node")
	}
	if err := SetActiveNode("missing"); err == nil {
		t.Fatal("expected error for unknown node")
	}
	_ = vless
}

func TestInitDefaultsToGlobalOnce(t *testing.T) {
	dir := setup(t)
	if got := st.LoadSettings().SplitMode; got != "global" {
		t.Fatalf("fresh Android profile split_mode = %q, want global", got)
	}
	s := st.LoadSettings()
	s.SplitMode = "whitelist"
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	if got := st.LoadSettings().SplitMode; got != "whitelist" {
		t.Fatalf("Init overwrote a saved split_mode: %q", got)
	}
}
