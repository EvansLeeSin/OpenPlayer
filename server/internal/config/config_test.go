package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFileEnvAndToken(t *testing.T) {
	dir := t.TempDir()
	yaml := "listen: \":9000\"\nopenlist:\n  url: http://openlist:5244\n  username: file-user\n  password: file-pass\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENLIST_PASSWORD", "env-pass")
	t.Setenv("OPENLIST_PUBLIC_URL", "http://192.0.2.1:5244")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9000" || c.OpenList.Username != "file-user" || c.OpenList.Password != "env-pass" || c.OpenList.PublicURL != "http://192.0.2.1:5244" {
		t.Fatalf("config = %+v", c)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	created, err := c.EnsureAPIToken(false)
	if err != nil || !created || len(c.APIToken) != 48 {
		t.Fatalf("token created=%v err=%v tok=%q", created, err, c.APIToken)
	}
	first := c.APIToken
	c2, _ := Load(dir)
	if created, _ := c2.EnsureAPIToken(false); created || c2.APIToken != first {
		t.Fatalf("token not persisted: %q vs %q", c2.APIToken, first)
	}
	if _, err := c2.EnsureAPIToken(true); err != nil || c2.APIToken == first {
		t.Fatal("rotate did not change token")
	}
	info, _ := os.Stat(filepath.Join(dir, "api_token"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("api_token mode = %v", info.Mode().Perm())
	}
}

func TestLibraries(t *testing.T) {
	dir := t.TempDir()
	yaml := "openlist:\n  url: http://x\n  token: t\nlibraries:\n  - name: 电影\n    roots: [/m]\n  - name: 私密\n    roots: [/a, /b]\n    private: true\n    card_shape: landscape\n    unscraped: false\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(c.Libraries) != 2 || !c.Libraries[1].Private || c.Libraries[1].ShowUnscraped() || !c.Libraries[0].ShowUnscraped() || len(c.Libraries[1].Roots) != 2 {
		t.Fatalf("libraries = %+v", c.Libraries)
	}
	if c.ScanAt != "04:00" {
		t.Errorf("scan_at default = %q", c.ScanAt)
	}
	t.Setenv("OPENPLAYER_LIBRARIES", "电影=/影视/电影;私密:编号=/x,/y")
	c, _ = Load(dir)
	if len(c.Libraries) != 2 || c.Libraries[1].Name != "编号" || !c.Libraries[1].Private || len(c.Libraries[1].Roots) != 2 {
		t.Fatalf("env libraries = %+v", c.Libraries)
	}
	c.Libraries[0].CardShape = "round"
	if err := c.Validate(); err == nil {
		t.Error("bad card_shape accepted")
	}
}

func TestValidateMissing(t *testing.T) {
	c, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != DefaultListen {
		t.Errorf("listen = %q", c.Listen)
	}
	if err := c.Validate(); err == nil {
		t.Fatal("expected missing-config error")
	}
}
