// Package config loads server settings from <data>/config.yaml and the
// environment (environment wins). Secrets are never written by the server
// except the generated API token in <data>/api_token.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type OpenList struct {
	URL         string `yaml:"url"`
	PublicURL   string `yaml:"public_url"`
	Username    string `yaml:"username"`
	Password    string `yaml:"password"`
	Token       string `yaml:"token"`
	Concurrency int    `yaml:"concurrency"`
}

type Config struct {
	Listen   string   `yaml:"listen"`
	DataDir  string   `yaml:"-"`
	OpenList OpenList `yaml:"openlist"`
	// HTTP proxy for fetching remote artwork (TMDB …), e.g. http://10.0.0.1:7890.
	ArtworkProxy string `yaml:"artwork_proxy"`
	// APIToken is read from OPENPLAYER_API_TOKEN or <data>/api_token.
	APIToken string `yaml:"-"`
}

const DefaultListen = ":8095"

// Load reads config from dataDir and the environment.
func Load(dataDir string) (*Config, error) {
	if dataDir == "" {
		dataDir = envOr("OPENPLAYER_DATA_DIR", "./data")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	c := &Config{Listen: DefaultListen, DataDir: abs}
	b, err := os.ReadFile(filepath.Join(abs, "config.yaml"))
	switch {
	case err == nil:
		if err := yaml.Unmarshal(b, c); err != nil {
			return nil, fmt.Errorf("config.yaml: %w", err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	c.applyEnv()
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	return c, nil
}

func (c *Config) applyEnv() {
	set := func(dst *string, key string) {
		if v, ok := os.LookupEnv(key); ok {
			*dst = v
		}
	}
	set(&c.Listen, "OPENPLAYER_LISTEN")
	set(&c.ArtworkProxy, "OPENPLAYER_ARTWORK_PROXY")
	set(&c.APIToken, "OPENPLAYER_API_TOKEN")
	set(&c.OpenList.URL, "OPENLIST_URL")
	set(&c.OpenList.PublicURL, "OPENLIST_PUBLIC_URL")
	set(&c.OpenList.Username, "OPENLIST_USERNAME")
	set(&c.OpenList.Password, "OPENLIST_PASSWORD")
	set(&c.OpenList.Token, "OPENLIST_TOKEN")
	if v := os.Getenv("OPENLIST_CONCURRENCY"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.OpenList.Concurrency = n
		}
	}
}

// Validate reports missing settings in user-facing words.
func (c *Config) Validate() error {
	var missing []string
	if c.OpenList.URL == "" {
		missing = append(missing, "OpenList 地址（OPENLIST_URL）")
	}
	if c.OpenList.Token == "" && c.OpenList.Username == "" {
		missing = append(missing, "OpenList 账号（OPENLIST_USERNAME / OPENLIST_PASSWORD）或令牌（OPENLIST_TOKEN）")
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少配置：%s", strings.Join(missing, "；"))
	}
	return nil
}

func (c *Config) tokenFile() string { return filepath.Join(c.DataDir, "api_token") }

// EnsureAPIToken loads the API token or generates one on first start.
// Returns true when a new token was created.
func (c *Config) EnsureAPIToken(rotate bool) (bool, error) {
	if c.APIToken != "" && !rotate {
		return false, nil
	}
	if !rotate {
		if b, err := os.ReadFile(c.tokenFile()); err == nil {
			if t := strings.TrimSpace(string(b)); t != "" {
				c.APIToken = t
				return false, nil
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return false, err
	}
	c.APIToken = hex.EncodeToString(buf)
	if err := os.WriteFile(c.tokenFile(), []byte(c.APIToken+"\n"), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
