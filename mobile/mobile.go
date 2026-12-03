// Package mobile is the gomobile facade for the Android app. It is bound together with libbox
// in one AAR (one Go runtime). Only gomobile-friendly types cross the boundary: complex values
// are JSON strings in the desktop format of pkg/models. Behaviour mirrors the App.* methods
// of the desktop app.go.
package mobile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vibe-go/pkg/models"
	"vibe-go/pkg/pinger"
	"vibe-go/pkg/singbox"
	"vibe-go/pkg/storage"
	"vibe-go/pkg/subs"
	"vibe-go/pkg/warp"
)

// appVersion goes into exported profiles; set with -ldflags "-X vibe-go/mobile.appVersion=...".
var appVersion = "dev"

var (
	mu sync.Mutex // serializes load-modify-save sequences on storage
	st *storage.Storage
)

// Init opens the data directory (Android: context.filesDir). Call once before anything else.
func Init(dataDir string) error {
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("empty data directory")
	}
	mu.Lock()
	defer mu.Unlock()
	s := storage.NewStorageWithDir(dataDir)
	// The desktop default "whitelist" sends only picked apps through the tunnel; until the
	// Android UI can pick apps, a fresh profile tunnels everything.
	if _, err := os.Stat(filepath.Join(dataDir, "settings.json")); errors.Is(err, os.ErrNotExist) {
		settings := s.LoadSettings()
		settings.SplitMode = "global"
		if err := s.SaveSettings(settings); err != nil {
			return err
		}
	}
	st = s
	return nil
}

func store() (*storage.Storage, error) {
	if st == nil {
		return nil, errors.New("mobile.Init was not called")
	}
	return st, nil
}

func initialized() (*storage.Storage, error) {
	mu.Lock()
	defer mu.Unlock()
	return store()
}

func toJSON(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// ParseLink parses a node link (vless://, vmess://, ss://, trojan://, hy2://, tuic://) and adds it
// to the stored nodes unless a node with the same ID or server:port exists. Returns the node JSON.
func ParseLink(link string) (string, error) {
	link = strings.TrimSpace(link)
	if link == "" {
		return "", errors.New("empty link")
	}
	node := subs.ParseNodeLink(link)
	if node == nil {
		return "", errors.New("unsupported or malformed node link")
	}
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return "", err
	}
	nodes := s.LoadNodes()
	for _, n := range nodes {
		if n.ID == node.ID || (n.Server == node.Server && n.Port == node.Port) {
			return toJSON(n)
		}
	}
	if err := s.SaveNodes(append(nodes, *node)); err != nil {
		return "", err
	}
	return toJSON(node)
}

func subscriptionFromFetch(sub models.Subscription, res *subs.FetchResult) models.Subscription {
	sub.UpdatedAt = time.Now().Format("02.01 15:04")
	sub.Count = len(res.Nodes)
	sub.Upload, sub.Download, sub.Total, sub.Expire = res.Upload, res.Download, res.Total, res.Expire
	sub.HasUserInfo = res.HasUserInfo
	return sub
}

// AddSubscription downloads a subscription, stores it and its nodes. Returns the new nodes JSON.
func AddSubscription(name, url string) (string, error) {
	name, url = strings.TrimSpace(name), strings.TrimSpace(url)
	if name == "" || url == "" {
		return "", errors.New("name and url must not be empty")
	}
	s, err := initialized()
	if err != nil {
		return "", err
	}
	settings := s.LoadSettings()
	sub := models.Subscription{ID: fmt.Sprintf("sub_%d", time.Now().UnixNano()), Name: name, URL: url}
	res, err := subs.FetchAndParse(url, sub.ID, name, settings.UserAgent, settings.HWID)
	if err != nil {
		return "", fmt.Errorf("fetch subscription: %w", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if err := s.SaveSubscriptions(append(s.LoadSubscriptions(), subscriptionFromFetch(sub, res))); err != nil {
		return "", err
	}
	if err := s.SaveNodes(append(s.LoadNodes(), res.Nodes...)); err != nil {
		return "", err
	}
	return toJSON(nonNil(res.Nodes))
}

// RefreshSubscriptions re-downloads every subscription, replacing its nodes; a subscription that
// fails to download keeps its old nodes (as on desktop). Returns all stored nodes JSON.
func RefreshSubscriptions() (string, error) {
	s, err := initialized()
	if err != nil {
		return "", err
	}
	settings := s.LoadSettings()
	fetched := map[string]*subs.FetchResult{}
	for _, sub := range s.LoadSubscriptions() {
		if res, err := subs.FetchAndParse(sub.URL, sub.ID, sub.Name, settings.UserAgent, settings.HWID); err == nil {
			fetched[sub.ID] = res
		}
	}

	mu.Lock()
	defer mu.Unlock()
	subsList := s.LoadSubscriptions()
	for i, sub := range subsList {
		if res, ok := fetched[sub.ID]; ok {
			subsList[i] = subscriptionFromFetch(sub, res)
		}
	}
	nodes := []models.Node{}
	for _, n := range s.LoadNodes() {
		if _, replaced := fetched[n.SubscriptionID]; !replaced {
			nodes = append(nodes, n)
		}
	}
	for _, sub := range subsList {
		if res, ok := fetched[sub.ID]; ok {
			nodes = append(nodes, res.Nodes...)
		}
	}
	if err := s.SaveSubscriptions(subsList); err != nil {
		return "", err
	}
	if err := s.SaveNodes(nodes); err != nil {
		return "", err
	}
	return toJSON(nodes)
}

// addActiveNode puts node first and makes it the active node, like desktop GenerateWarp/ImportWarpConfig.
func addActiveNode(node *models.Node) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return "", err
	}
	if err := s.SaveNodes(append([]models.Node{*node}, s.LoadNodes()...)); err != nil {
		return "", err
	}
	settings := s.LoadSettings()
	settings.ActiveNodeID = node.ID
	if err := s.SaveSettings(settings); err != nil {
		return "", err
	}
	return toJSON(node)
}

// GenerateWarp registers a new Cloudflare WARP device ("masque" or AmneziaWG for anything else),
// stores it as the active node and returns its JSON.
func GenerateWarp(mode string) (string, error) {
	if _, err := initialized(); err != nil {
		return "", err
	}
	node, err := warp.GenerateWarp(mode)
	if err != nil {
		return "", err
	}
	return addActiveNode(node)
}

// ImportWireguardConf parses a WireGuard/AmneziaWG .conf, stores it as the active node and returns its JSON.
func ImportWireguardConf(content, name string) (string, error) {
	node, err := warp.ParseWireguardConf(content, name)
	if err != nil {
		return "", err
	}
	return addActiveNode(node)
}

// buildState is the BuildConfig input. Absent fields are taken from storage: settings (with
// custom lists), the active node (or the first one), app rules, and for WARP Detour the first
// stored WireGuard node.
type buildState struct {
	Settings *models.Settings `json:"settings"`
	Node     *models.Node     `json:"node"`
	Rules    []models.AppRule `json:"rules"`
	WarpNode *models.Node     `json:"warp_node"`
}

// BuildConfig returns the sing-box config JSON for Android (package_name rules, VpnService TUN,
// no clash_api). In app rules Name is the Android package name.
func BuildConfig(stateJSON string) (string, error) {
	var state buildState
	if strings.TrimSpace(stateJSON) != "" {
		if err := json.Unmarshal([]byte(stateJSON), &state); err != nil {
			return "", fmt.Errorf("invalid state JSON: %w", err)
		}
	}
	mu.Lock()
	s, err := store()
	if err != nil {
		mu.Unlock()
		return "", err
	}
	if state.Settings == nil {
		settings := s.LoadSettings()
		settings.CustomLists = s.LoadCustomLists()
		state.Settings = &settings
	}
	nodes := s.LoadNodes()
	if state.Node == nil {
		for i := range nodes {
			if nodes[i].ID == state.Settings.ActiveNodeID {
				state.Node = &nodes[i]
				break
			}
		}
		if state.Node == nil && len(nodes) > 0 {
			state.Node = &nodes[0]
		}
	}
	if state.Node == nil {
		mu.Unlock()
		return "", errors.New("no node to connect to")
	}
	if state.Rules == nil {
		state.Rules = s.LoadRules()
	}
	if state.Settings.WarpDetour && state.WarpNode == nil {
		for i := range nodes {
			proto := strings.ToLower(nodes[i].Protocol)
			if (proto == "wireguard" || proto == "warp") && nodes[i].PrivateKey != "" {
				state.WarpNode = &nodes[i]
				break
			}
		}
	}
	mu.Unlock()

	if state.Settings.WarpDetour && state.WarpNode == nil {
		// same fallback as desktop: register a throwaway WARP device for the detour
		if gen, err := warp.GenerateWarp("AmneziaWG"); err == nil {
			state.WarpNode = gen
		}
	}

	b := singbox.NewConfigBuilder()
	b.SetPlatform(singbox.PlatformAndroid)
	if state.Settings.WarpDetour {
		b.SetWarpNode(state.WarpNode)
	}
	cfg, err := b.GenerateConfig(state.Settings.SplitMode, state.Rules, state.Node, *state.Settings)
	return string(cfg), err
}

// PingNodes pings the given nodes (JSON array) concurrently and returns {"<node id>": ms} JSON,
// 0 meaning unreachable.
func PingNodes(nodesJSON string) (string, error) {
	var nodes []models.Node
	if err := json.Unmarshal([]byte(nodesJSON), &nodes); err != nil {
		return "", fmt.Errorf("invalid nodes JSON: %w", err)
	}
	return toJSON(pinger.PingAll(nodes))
}

// ExportProfile returns a backup of settings, subscriptions, nodes, app rules and custom lists in
// the desktop BackupProfile format. It contains keys: the caller must store it privately.
func ExportProfile() (string, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return "", err
	}
	return toJSON(models.BackupProfile{
		Version:       appVersion,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Settings:      s.LoadSettings(),
		Subscriptions: s.LoadSubscriptions(),
		Nodes:         s.LoadNodes(),
		AppRules:      s.LoadRules(),
		CustomLists:   s.LoadCustomLists(),
	})
}

// ImportProfile restores a BackupProfile (desktop or Android) and returns
// {"nodes":n,"subscriptions":n,"custom_lists":n} JSON.
func ImportProfile(profileJSON string) (string, error) {
	var p models.BackupProfile
	if err := json.Unmarshal([]byte(profileJSON), &p); err != nil {
		return "", fmt.Errorf("invalid profile: %w", err)
	}
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return "", err
	}
	if p.Settings.SplitMode != "" {
		if err := s.SaveSettings(p.Settings); err != nil {
			return "", err
		}
	}
	if p.Subscriptions != nil {
		if err := s.SaveSubscriptions(p.Subscriptions); err != nil {
			return "", err
		}
	}
	if p.Nodes != nil {
		if err := s.SaveNodes(p.Nodes); err != nil {
			return "", err
		}
	}
	if p.AppRules != nil {
		if err := s.SaveRules(p.AppRules); err != nil {
			return "", err
		}
	}
	if p.CustomLists != nil {
		if err := s.SaveCustomLists(p.CustomLists); err != nil {
			return "", err
		}
	}
	return toJSON(map[string]int{"nodes": len(p.Nodes), "subscriptions": len(p.Subscriptions), "custom_lists": len(p.CustomLists)})
}

func nonNil(nodes []models.Node) []models.Node {
	if nodes == nil {
		return []models.Node{}
	}
	return nodes
}

// nodeSummary is what the UI lists: no keys, UUIDs or passwords (the ID may embed server:port).
type nodeSummary struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Protocol         string `json:"protocol"`
	SubscriptionName string `json:"subscription_name,omitempty"`
}

// ListNodes returns {"active_id": "...", "nodes": [{id, name, protocol, subscription_name}]} JSON.
func ListNodes() (string, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return "", err
	}
	list := []nodeSummary{}
	for _, n := range s.LoadNodes() {
		list = append(list, nodeSummary{ID: n.ID, Name: n.Name, Protocol: n.Protocol, SubscriptionName: n.SubscriptionName})
	}
	return toJSON(map[string]interface{}{"active_id": s.LoadSettings().ActiveNodeID, "nodes": list})
}

// SetActiveNode makes the stored node with this ID the one BuildConfig connects to.
func SetActiveNode(id string) error {
	mu.Lock()
	defer mu.Unlock()
	s, err := store()
	if err != nil {
		return err
	}
	for _, n := range s.LoadNodes() {
		if n.ID == id {
			settings := s.LoadSettings()
			settings.ActiveNodeID = id
			return s.SaveSettings(settings)
		}
	}
	return errors.New("node not found")
}
