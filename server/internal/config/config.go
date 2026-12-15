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
	"time"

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

// Library is one poster wall: a name and the OpenList folders it shows.
type Library struct {
	Name  string   `yaml:"name"`
	Roots []string `yaml:"roots"`
	// Private libraries stay hidden until the app is unlocked.
	Private bool `yaml:"private"`
	// CardShape: portrait (default), landscape or auto.
	CardShape string `yaml:"card_shape"`
	// Unscraped: true (default) also lists videos without NFO.
	Unscraped *bool `yaml:"unscraped"`
}

type Config struct {
	Listen   string   `yaml:"listen"`
	DataDir  string   `yaml:"-"`
	OpenList OpenList `yaml:"openlist"`
	// HTTP proxy for fetching remote artwork (TMDB …), e.g. http://10.0.0.1:7890.
	ArtworkProxy string `yaml:"artwork_proxy"`
	// TMDB API key (v3) used to fill missing posters/backdrops by TMDB/IMDb id.
	TMDBKey string `yaml:"tmdb_api_key"`
	// Daily scan time "HH:MM" (local time, TZ env); "off" disables.
	ScanAt    string    `yaml:"scan_at"`
	Libraries []Library `yaml:"libraries"`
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
	c := &Config{Listen: DefaultListen, DataDir: abs, ScanAt: "04:00"}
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
	set(&c.TMDBKey, "TMDB_API_KEY")
	set(&c.ScanAt, "OPENPLAYER_SCAN_AT")
	// OPENPLAYER_LIBRARIES="电影=/影视/电影;剧集=/影视/电视;私密:JAV=/影视/9kg/jav"
	// ("私密:" or "private:" marks a private library; roots split by ",").
	if v := strings.TrimSpace(os.Getenv("OPENPLAYER_LIBRARIES")); v != "" {
		c.Libraries = parseLibrariesEnv(v)
	}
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

func parseLibrariesEnv(v string) []Library {
	var out []Library
	for _, part := range strings.Split(v, ";") {
		name, roots, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		lib := Library{Name: strings.TrimSpace(name)}
		for _, prefix := range []string{"私密:", "private:"} {
			if strings.HasPrefix(lib.Name, prefix) {
				lib.Private = true
				lib.Name = strings.TrimSpace(strings.TrimPrefix(lib.Name, prefix))
			}
		}
		for _, r := range strings.Split(roots, ",") {
			if r = strings.TrimSpace(r); r != "" {
				lib.Roots = append(lib.Roots, r)
			}
		}
		out = append(out, lib)
	}
	return out
}

// ShowUnscraped reports whether videos without NFO are listed.
func (l Library) ShowUnscraped() bool { return l.Unscraped == nil || *l.Unscraped }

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
	seen := map[string]bool{}
	for i, l := range c.Libraries {
		if l.Name == "" || len(l.Roots) == 0 {
			return fmt.Errorf("片库配置第 %d 项缺少名称或目录", i+1)
		}
		if seen[l.Name] {
			return fmt.Errorf("片库名称重复：%s", l.Name)
		}
		seen[l.Name] = true
		switch l.CardShape {
		case "", "portrait", "landscape", "auto":
		default:
			return fmt.Errorf("片库 %s 的 card_shape 只能是 portrait、landscape 或 auto", l.Name)
		}
	}
	if c.ScanAt != "off" && c.ScanAt != "" {
		if _, err := time.Parse("15:04", c.ScanAt); err != nil {
			return fmt.Errorf("scan_at 格式应为 HH:MM 或 off：%s", c.ScanAt)
		}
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
