package mcpservice

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/utils/atomicfile"
)

const (
	ConfigFile   = "/etc/kvm/mcp.json"
	apiKeyPrefix = "nag_mcp_"
	apiKeyBytes  = 32
)

var (
	configMu       sync.Mutex
	configFilePath = ConfigFile
)

type Config struct {
	APIKey string `json:"apiKey"`
	// Owner is the account that made the key, and the key is good only while
	// that account may use MCP. Empty for a key made before it was recorded,
	// or while authentication was off.
	Owner string `json:"owner,omitempty"`
}

// ownerMayUse reports whether the account that made the key may still use MCP.
func (c Config) ownerMayUse() bool {
	if c.Owner == "" {
		return true
	}
	user, err := authn.DefaultStore.Get(c.Owner)
	return err == nil && user.Enabled && user.Can(authn.GrantMCP)
}

// cached is the config, which every MCP request asks for.
var cached authn.CachedFile[Config]

func loadConfig() (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()

	return loadConfigFromPath(configFilePath)
}

func updateConfig(update func(Config) (Config, error)) (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()

	cfg, err := loadConfigFromPath(configFilePath)
	if err != nil {
		return Config{}, err
	}

	updated, err := update(cfg)
	if err != nil {
		return Config{}, err
	}
	if err := saveConfigToPath(configFilePath, updated); err != nil {
		return Config{}, err
	}

	return updated, nil
}

func loadConfigFromPath(path string) (Config, error) {
	cfg, err := cached.Load(path, func(data []byte) (Config, error) {
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("decode MCP config: %w", err)
		}
		return cfg, nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	return cfg, err
}

func saveConfigToPath(path string, cfg Config) error {
	defer cached.Forget()
	if err := atomicfile.WriteJSON(path, cfg, 0o600); err != nil {
		return fmt.Errorf("replace MCP config: %w", err)
	}

	return nil
}

// ensureAPIKey makes a key for owner when there is none, or when the one there
// is belongs to an account that may no longer use MCP.
func ensureAPIKey(owner string) func(Config) (Config, error) {
	return func(cfg Config) (Config, error) {
		if cfg.APIKey != "" && cfg.ownerMayUse() {
			return cfg, nil
		}
		return regenerateAPIKey(owner)(cfg)
	}
}

func regenerateAPIKey(owner string) func(Config) (Config, error) {
	return func(cfg Config) (Config, error) {
		key, err := generateAPIKey()
		if err != nil {
			return Config{}, err
		}
		cfg.APIKey, cfg.Owner = key, owner
		return cfg, nil
	}
}

func generateAPIKey() (string, error) {
	raw := make([]byte, apiKeyBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate MCP API key: %w", err)
	}

	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}
