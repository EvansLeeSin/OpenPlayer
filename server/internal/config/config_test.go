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
