package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Role string

const (
	RoleAdmin   Role = "admin"
	RoleExecute Role = "execute"
	RoleRead    Role = "read"
)

type Token struct {
	ID    string
	Token string
	Role  Role
}

type LegacyPaths struct {
	AgentRunStore                string
	DropRecordsDir               string
	TrainingDataDir              string
	CopilotProgressStore         string
	ActivityCopilotProgressStore string
	MaaLockFile                  string
}

type Config struct {
	Host                string
	Port                int
	BasePath            string
	DataDir             string
	CoreDir             string
	CoreDirExplicit     bool
	ResourceDir         string
	ResourceDirExplicit bool
	MAAConfigDir        string
	MAADataDir          string
	MAAStateDir         string
	GameAssetDir        string
	ClientType          string
	ADBPath             string
	ADBAddress          string
	PRTSBaseURL         string
	Tokens              []Token
	TokenSource         string
	LocalMode           bool
	CORSOrigins         []string
	HTTPS               HTTPSConfig
	WebRTC              WebRTCConfig
	Legacy              LegacyPaths
	AllowLocalAdmin     bool
}

type HTTPSConfig struct {
	CertPath string
	KeyPath  string
}

type WebRTCConfig struct {
	Dir      string
	Port     int
	Username string
	Password string
	HostIP   string
}

type Option func(*Config)

func WithAllowLocalAdmin(allow bool) Option {
	return func(c *Config) {
		c.AllowLocalAdmin = allow
	}
}

func Load(opts ...Option) (Config, error) {
	c := Config{
		Host:         envOr("LA_PLUMA_HOST", "127.0.0.1"),
		BasePath:     normalizeBasePath(envOr("LA_PLUMA_BASE_PATH", "")),
		ClientType:   envOr("MAA_CLIENT_TYPE", "Official"),
		ADBPath:      absolutePathLike(envOr("ADB_PATH", "")),
		ADBAddress:   envOr("ADB_ADDRESS", ""),
		PRTSBaseURL:  envOr("LA_PLUMA_PRTS_BASE_URL", "https://prts.maa.plus"),
		MAAConfigDir: envOr("MAA_CONFIG_DIR", ""),
		MAADataDir:   envOr("MAA_DATA_DIR", ""),
		MAAStateDir:  envOr("MAA_STATE_DIR", ""),
		GameAssetDir: absolutePath(envOr("LA_PLUMA_GAME_ASSET_DIR", "")),
		Legacy: LegacyPaths{
			AgentRunStore:                absolutePath(os.Getenv("LA_PLUMA_AGENT_RUN_STORE")),
			DropRecordsDir:               absolutePath(os.Getenv("LA_PLUMA_DROP_RECORDS_DIR")),
			TrainingDataDir:              absolutePath(os.Getenv("LA_PLUMA_TRAINING_DATA_DIR")),
			CopilotProgressStore:         absolutePath(os.Getenv("LA_PLUMA_COPILOT_PROGRESS_STORE")),
			ActivityCopilotProgressStore: absolutePath(os.Getenv("LA_PLUMA_ACTIVITY_COPILOT_PROGRESS_STORE")),
			MaaLockFile:                  absolutePath(os.Getenv("LA_PLUMA_MAA_LOCK_FILE")),
		},
		HTTPS: HTTPSConfig{
			CertPath: absolutePath(os.Getenv("LA_PLUMA_HTTPS_CERT_PATH")),
			KeyPath:  absolutePath(os.Getenv("LA_PLUMA_HTTPS_KEY_PATH")),
		},
		WebRTC: WebRTCConfig{
			Dir:      absolutePath(os.Getenv("LA_PLUMA_WEBRTC_DIR")),
			Username: envOr("LA_PLUMA_WEBRTC_USERNAME", "admin"),
			Password: envOr("LA_PLUMA_WEBRTC_PASSWORD", "admin123"),
			HostIP:   strings.TrimSpace(os.Getenv("LA_PLUMA_WEBRTC_HOST_IP")),
		},
	}
	port, err := parsePort(envOr("PORT", "3000"))
	if err != nil {
		return Config{}, err
	}
	c.Port = port
	if v := os.Getenv("LA_PLUMA_WEBRTC_PORT"); v != "" {
		p, err := parsePort(v)
		if err != nil {
			return Config{}, fmt.Errorf("LA_PLUMA_WEBRTC_PORT: %w", err)
		}
		c.WebRTC.Port = p
	}
	if c.WebRTC.Port == 0 {
		c.WebRTC.Port = 8443
	}
	if c.WebRTC.Dir == "" {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			c.WebRTC.Dir = absolutePath(filepath.Join(home, "ScrcpyOverWebRTC"))
		}
	}
	dataDir := envOr("LA_PLUMA_DATA_DIR", "data")
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}
	c.DataDir = dataDir
	c.MAAConfigDir = defaultMAAConfigDir(c)
	c.MAADataDir = absolutePath(c.MAADataDir)
	c.MAAStateDir = absolutePath(c.MAAStateDir)
	c.CoreDir = absolutePath(os.Getenv("LA_PLUMA_CORE_DIR"))
	c.CoreDirExplicit = c.CoreDir != ""
	c.ResourceDir = absolutePath(os.Getenv("LA_PLUMA_RESOURCE_DIR"))
	c.ResourceDirExplicit = c.ResourceDir != ""
	if c.CoreDir == "" {
		c.CoreDir = defaultMaaDataDir(c)
	}
	if c.ResourceDir == "" {
		c.ResourceDir = c.CoreDir
	}
	c.CORSOrigins = splitList(os.Getenv("LA_PLUMA_CORS_ORIGINS"))

	tokens, source, err := loadTokens()
	if err != nil {
		return Config{}, err
	}
	c.Tokens = tokens
	c.TokenSource = source
	c.LocalMode = len(tokens) == 0
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	for _, opt := range opts {
		opt(&c)
	}
	return c, nil
}

func (c Config) validate() error {
	if c.Host == "" {
		return errors.New("LA_PLUMA_HOST must not be empty")
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("invalid port %d", c.Port)
	}
	if !isLoopbackHost(c.Host) && len(c.Tokens) == 0 {
		return fmt.Errorf("non-loopback host %q requires LA_PLUMA_TOKEN, LA_PLUMA_TOKENS, or LA_PLUMA_TOKEN_FILE", c.Host)
	}
	if (c.HTTPS.CertPath == "") != (c.HTTPS.KeyPath == "") {
		return errors.New("LA_PLUMA_HTTPS_CERT_PATH and LA_PLUMA_HTTPS_KEY_PATH must be set together")
	}
	if c.ClientType == "" {
		return errors.New("MAA_CLIENT_TYPE must not be empty")
	}
	return nil
}

func loadTokens() ([]Token, string, error) {
	single := os.Getenv("LA_PLUMA_TOKEN")
	multi := os.Getenv("LA_PLUMA_TOKENS")
	file := os.Getenv("LA_PLUMA_TOKEN_FILE")
	sources := 0
	for _, value := range []string{single, multi, file} {
		if value != "" {
			sources++
		}
	}
	if sources > 1 {
		return nil, "", errors.New("configure only one of LA_PLUMA_TOKEN, LA_PLUMA_TOKENS, and LA_PLUMA_TOKEN_FILE")
	}
	if single != "" {
		if strings.TrimSpace(single) == "" {
			return nil, "", errors.New("LA_PLUMA_TOKEN must not be blank")
		}
		return []Token{{ID: "default", Token: single, Role: RoleAdmin}}, "LA_PLUMA_TOKEN", nil
	}
	raw := ""
	source := ""
	switch {
	case multi != "":
		raw = multi
		source = "LA_PLUMA_TOKENS"
	case file != "":
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, "", fmt.Errorf("read token file: %w", err)
		}
		raw = string(data)
		source = "LA_PLUMA_TOKEN_FILE"
	default:
		return nil, "", nil
	}
	tokens, err := parseTokensJSON([]byte(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", source, err)
	}
	return tokens, source, nil
}

type tokenDocument struct {
	Tokens []struct {
		ID    string `json:"id"`
		Token string `json:"token"`
		Role  string `json:"role"`
	} `json:"tokens"`
}

func parseTokensJSON(raw []byte) ([]Token, error) {
	var doc tokenDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse tokens JSON: %w", err)
	}
	if len(doc.Tokens) == 0 {
		return nil, errors.New("tokens must contain at least one entry")
	}
	seenIDs := make(map[string]struct{}, len(doc.Tokens))
	seenTokens := make(map[string]struct{}, len(doc.Tokens))
	tokens := make([]Token, 0, len(doc.Tokens))
	for i, entry := range doc.Tokens {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			return nil, fmt.Errorf("tokens[%d].id must not be empty", i)
		}
		if entry.Token == "" {
			return nil, fmt.Errorf("tokens[%d].token must not be empty", i)
		}
		role := Role(strings.TrimSpace(entry.Role))
		if role != RoleAdmin && role != RoleExecute && role != RoleRead {
			return nil, fmt.Errorf("tokens[%d].role must be admin, execute, or read", i)
		}
		if _, ok := seenIDs[id]; ok {
			return nil, fmt.Errorf("duplicate token id %q", id)
		}
		if _, ok := seenTokens[entry.Token]; ok {
			return nil, errors.New("duplicate token value")
		}
		seenIDs[id] = struct{}{}
		seenTokens[entry.Token] = struct{}{}
		tokens = append(tokens, Token{ID: id, Token: entry.Token, Role: role})
	}
	return tokens, nil
}

func defaultMAAConfigDir(c Config) string {
	if value := strings.TrimSpace(c.MAAConfigDir); value != "" {
		return absolutePath(value)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			return absolutePath(filepath.Join(appData, "maa"))
		}
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, "AppData", "Roaming", "maa"))
		}
	case "darwin":
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, "Library", "Application Support", "com.loong.maa"))
		}
	default:
		if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
			return absolutePath(filepath.Join(xdg, "maa"))
		}
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, ".config", "maa"))
		}
	}
	return ""
}

func defaultMaaDataDir(c Config) string {
	if value := strings.TrimSpace(c.MAADataDir); value != "" {
		return absolutePath(value)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			return absolutePath(filepath.Join(local, "maa"))
		}
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, "AppData", "Local", "maa"))
		}
	case "darwin":
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, "Library", "Application Support", "com.loong.maa"))
		}
	default:
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			return absolutePath(filepath.Join(xdg, "maa"))
		}
		if strings.TrimSpace(home) != "" {
			return absolutePath(filepath.Join(home, ".local", "share", "maa"))
		}
	}
	return ""
}

func absolutePath(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		return abs
	}
	return trimmed
}

func absolutePathLike(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || filepath.IsAbs(trimmed) {
		if trimmed == "" {
			return ""
		}
		return filepath.Clean(trimmed)
	}
	if strings.ContainsAny(trimmed, `/\`) {
		return absolutePath(trimmed)
	}
	return trimmed
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func parsePort(value string) (int, error) {
	port, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %q", value)
	}
	return port, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func normalizeBasePath(value string) string {
	v := strings.TrimSpace(value)
	if v == "" || v == "/" {
		return ""
	}
	if !strings.HasPrefix(v, "/") {
		v = "/" + v
	}
	return strings.TrimRight(v, "/")
}

func splitList(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if p == "*" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func (c Config) ResolvedMAAConfigDir() string {
	return defaultMAAConfigDir(c)
}
