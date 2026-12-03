package singbox

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"vibe-go/pkg/models"
)

type Controller struct {
	mu          sync.Mutex
	appDir      string
	clashSecret string
	corePath    string
	configPath  string
	cmd         *exec.Cmd
	logFile     *os.File
	httpClient  *http.Client
	isRunning   bool
	status      string
	downSpeed   int64
	upSpeed     int64
	totalDown   int64
	totalUp     int64
	stopTraffic chan struct{}
}

// NewControllerWithDir keeps config.json, core.log and the fallback core/ binary under dir.
func NewControllerWithDir(dir string) *Controller {
	c := &Controller{
		appDir:     dir,
		configPath: filepath.Join(dir, "config.json"),
		httpClient: &http.Client{Timeout: 3 * time.Second},
		status:     "Отключено",
	}
	c.corePath = c.resolveCorePath()
	return c
}

// resolveCorePath is re-run in Start: NewController runs before startup() unpacks the embedded core.
func (c *Controller) resolveCorePath() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "assets", "core", coreBinaryName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return filepath.Join(c.appDir, "core", coreBinaryName)
}

func (c *Controller) Start(configBytes []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isRunning {
		_ = c.stopInternal()
	}

	killStaleCore()
	time.Sleep(100 * time.Millisecond)

	// Ensure config directory exists and write config
	cfgDir := filepath.Dir(c.configPath)
	_ = os.MkdirAll(cfgDir, 0755)
	// config.json holds node keys/UUIDs and the clash secret: owner-only.
	if err := os.WriteFile(c.configPath, configBytes, 0600); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	_ = os.Chmod(c.configPath, 0600) // WriteFile keeps the mode of an existing file

	// Verify sing-box binary exists
	c.corePath = c.resolveCorePath()
	if _, err := os.Stat(c.corePath); err != nil {
		return fmt.Errorf("sing-box binary not found at %s", c.corePath)
	}

	coreDir := filepath.Dir(c.corePath)
	logPath := filepath.Join(cfgDir, "core.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		logFile = nil
	}

	cmd := exec.Command(c.corePath, "run", "-c", c.configPath)
	cmd.Dir = coreDir
	hideWindow(cmd)
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	if err := cmd.Start(); err != nil {
		if logFile != nil {
			logFile.Close()
		}
		return fmt.Errorf("failed to start sing-box: %w", err)
	}

	// Monitor process exit via channel
	exitChan := make(chan error, 1)
	go func() {
		exitChan <- cmd.Wait()
	}()

	// Verification: wait 500ms to ensure process didn't exit immediately on error
	select {
	case waitErr := <-exitChan:
		if logFile != nil {
			logFile.Close()
		}
		errText := readLastLines(logPath, 15)
		return fmt.Errorf("sing-box crashed on startup (exit %v): %s", waitErr, errText)
	case <-time.After(500 * time.Millisecond):
		// Process is still running successfully
	}

	c.cmd = cmd
	c.logFile = logFile
	c.clashSecret = clashSecretFrom(configBytes)
	c.isRunning = true
	c.status = "Подключено"

	// Watch for unexpected process termination during runtime
	go func() {
		<-exitChan
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.isRunning && c.cmd == cmd {
			if c.stopTraffic != nil {
				close(c.stopTraffic)
				c.stopTraffic = nil
			}
			if c.logFile != nil {
				c.logFile.Close()
				c.logFile = nil
			}
			c.cmd = nil
			c.isRunning = false
			c.status = "Отключено"
			c.downSpeed = 0
			c.upSpeed = 0
		}
	}()

	c.stopTraffic = make(chan struct{})
	go c.pollTraffic(c.stopTraffic, c.clashSecret)

	return nil
}

func (c *Controller) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stopInternal()
}

func (c *Controller) stopInternal() error {
	if c.stopTraffic != nil {
		close(c.stopTraffic)
		c.stopTraffic = nil
	}
	if c.cmd != nil && c.cmd.Process != nil {
		// Attempt graceful interrupt first so Wintun unhooks cleanly
		_ = c.cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = c.cmd.Process.Kill()
			<-done
		}
		c.cmd = nil
	}
	if c.logFile != nil {
		c.logFile.Close()
		c.logFile = nil
	}

	killStaleCore()

	c.isRunning = false
	c.status = "Отключено"
	c.downSpeed = 0
	c.upSpeed = 0
	return nil
}

func (c *Controller) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isRunning
}

func (c *Controller) GetStatus() (bool, string, int64, int64, int64, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isRunning, c.status, c.downSpeed, c.upSpeed, c.totalDown, c.totalUp
}

// clashSecretFrom reads the clash_api secret that GenerateConfig put into the config.
func clashSecretFrom(configBytes []byte) string {
	var cfg struct {
		Experimental struct {
			ClashAPI struct {
				Secret string `json:"secret"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	_ = json.Unmarshal(configBytes, &cfg)
	return cfg.Experimental.ClashAPI.Secret
}

func (c *Controller) pollTraffic(stop chan struct{}, secret string) {
	client := c.httpClient
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			req, err := http.NewRequest("GET", "http://127.0.0.1:9090/traffic", nil)
			if err != nil {
				continue
			}
			req.Header.Set("Authorization", "Bearer "+secret)
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			var t struct {
				Up   int64 `json:"up"`
				Down int64 `json:"down"`
			}
			dec := json.NewDecoder(resp.Body)
			if err := dec.Decode(&t); err == nil {
				c.mu.Lock()
				c.downSpeed = t.Down
				c.upSpeed = t.Up
				c.totalDown += t.Down
				c.totalUp += t.Up
				c.mu.Unlock()
			}
			resp.Body.Close()
		}
	}
}

func formatBytesPretty(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	kb := float64(b) / 1024.0
	if kb < 1024.0 {
		return fmt.Sprintf("%.1f KB", kb)
	}
	mb := kb / 1024.0
	if mb < 1024.0 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	gb := mb / 1024.0
	return fmt.Sprintf("%.2f GB", gb)
}

func (c *Controller) GetConnections() ([]models.ConnectionGroup, error) {
	client := c.httpClient
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	req, err := http.NewRequest("GET", "http://127.0.0.1:9090/connections", nil)
	if err != nil {
		return []models.ConnectionGroup{}, err
	}
	c.mu.Lock()
	secret := c.clashSecret
	c.mu.Unlock()
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := client.Do(req)
	if err != nil {
		return []models.ConnectionGroup{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var data struct {
		Connections []struct {
			ID       string `json:"id"`
			Metadata struct {
				Process         string `json:"process"`
				ProcessPath     string `json:"processPath"`
				Host            string `json:"host"`
				DestinationIP   string `json:"destinationIP"`
				DestinationPort string `json:"destinationPort"`
				SourceIP        string `json:"sourceIP"`
				Network         string `json:"network"`
				Type            string `json:"type"`
			} `json:"metadata"`
			Rule     string   `json:"rule"`
			Chains   []string `json:"chains"`
			Upload   int64    `json:"upload"`
			Download int64    `json:"download"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return []models.ConnectionGroup{}, err
	}

	type groupAgg struct {
		process  string
		count    int
		down     int64
		up       int64
		children []models.ConnectionItem
	}

	groupsMap := make(map[string]*groupAgg)
	for _, conn := range data.Connections {
		proc := conn.Metadata.Process
		if proc == "" && conn.Metadata.ProcessPath != "" {
			cleanPath := strings.ReplaceAll(conn.Metadata.ProcessPath, "/", "\\")
			proc = filepath.Base(cleanPath)
		}
		if proc == "" && conn.Metadata.SourceIP != "" {
			proc = conn.Metadata.SourceIP
		}
		if proc == "" {
			proc = "Системный трафик"
		}

		group, exists := groupsMap[proc]
		if !exists {
			group = &groupAgg{
				process:  proc,
				count:    0,
				children: []models.ConnectionItem{},
			}
			groupsMap[proc] = group
		}
		group.count++
		group.down += conn.Download
		group.up += conn.Upload

		dest := conn.Metadata.Host
		if dest == "" {
			dest = conn.Metadata.DestinationIP
		}
		if dest == "" {
			dest = "direct"
		}
		if conn.Metadata.DestinationPort != "" {
			dest = fmt.Sprintf("%s:%s", dest, conn.Metadata.DestinationPort)
		}

		rule := conn.Rule
		if rule == "" && len(conn.Chains) > 0 {
			rule = conn.Chains[len(conn.Chains)-1]
		}
		if rule == "" {
			rule = "proxy"
		}

		group.children = append(group.children, models.ConnectionItem{
			ID:          conn.ID,
			Destination: dest,
			Rule:        rule,
			DownSpeed:   formatBytesPretty(conn.Download),
			UpSpeed:     formatBytesPretty(conn.Upload),
		})
	}

	var sortedGroups []*groupAgg
	for _, g := range groupsMap {
		sortedGroups = append(sortedGroups, g)
	}
	sort.Slice(sortedGroups, func(i, j int) bool {
		return (sortedGroups[i].down + sortedGroups[i].up) > (sortedGroups[j].down + sortedGroups[j].up)
	})

	var result []models.ConnectionGroup
	for _, g := range sortedGroups {
		result = append(result, models.ConnectionGroup{
			Process:   g.process,
			Count:     g.count,
			DownSpeed: formatBytesPretty(g.down),
			UpSpeed:   formatBytesPretty(g.up),
			Children:  g.children,
		})
	}
	return result, nil
}

func (c *Controller) GetLogs(maxLines int) string {
	if maxLines <= 0 {
		maxLines = 250
	}
	cfgDir := filepath.Dir(c.configPath)
	logPath := filepath.Join(cfgDir, "core.log")
	return readLastLines(logPath, maxLines)
}

func (c *Controller) ClearLogs() error {
	cfgDir := filepath.Dir(c.configPath)
	logPath := filepath.Join(cfgDir, "core.log")
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return nil
	}
	f.Close()
	return nil
}

var ansiRegex = regexp.MustCompile(`\x1b(?:[@-Z\\-_]|\[[0-?]*[ -/]*[@-~])|\x1b0?\[[0-9;]*[a-zA-Z]?`)

func isNoiseLogLine(line string) bool {
	// Windows local DNS probe & malformed packet noise
	if strings.Contains(line, "router: process DNS packet: unpack request") ||
		strings.Contains(line, "dns: bad question") ||
		strings.Contains(line, "dns: overflow unpacking") ||
		strings.Contains(line, "dns: bad rdata") {
		return true
	}

	// Security path permission notice when running elevated from AppData
	if strings.Contains(line, "lxd: running elevated from") ||
		strings.Contains(line, "must not be writable by a non-administrative principal") ||
		strings.Contains(line, "starting anyway; the service would refuse this binary") ||
		strings.Contains(line, "sing-box lxd --service=install") {
		return true
	}

	// High-frequency per-packet routing traces (games, background Windows telemetry, torrents)
	if strings.Contains(line, "router: found process path:") ||
		strings.Contains(line, "inbound packet connection") ||
		strings.Contains(line, "inbound DNS packet") ||
		strings.Contains(line, "outbound packet connection") ||
		strings.Contains(line, "inbound/tun[tun-in]: inbound connection") ||
		strings.Contains(line, "outbound/direct[direct]: outbound connection") {
		return true
	}

	return false
}

func readLastLines(filePath string, n int) string {
	f, err := os.Open(filePath)
	if err != nil {
		return ""
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return ""
	}

	var scanner *bufio.Scanner
	const maxReadBytes = 256 * 1024
	if stat.Size() > maxReadBytes {
		if _, err := f.Seek(stat.Size()-maxReadBytes, io.SeekStart); err == nil {
			r := bufio.NewReader(f)
			_, _ = r.ReadString('\n')
			scanner = bufio.NewScanner(r)
		} else {
			scanner = bufio.NewScanner(f)
		}
	} else {
		scanner = bufio.NewScanner(f)
	}

	var lines []string
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	for scanner.Scan() {
		raw := scanner.Text()
		clean := ansiRegex.ReplaceAllString(raw, "")
		clean = strings.TrimSpace(clean)
		if clean == "" || isNoiseLogLine(clean) {
			continue
		}
		lines = append(lines, clean)
		if len(lines) > n {
			lines = lines[1:]
		}
	}
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	return sb.String()
}
