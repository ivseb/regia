package config

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/config/env"
)

func loadTest(vars map[string]string, args ...string) (Config, map[string]string, error) {
	return load(flag.NewFlagSet("config", flag.ContinueOnError), args, func(name string) (string, bool) { v, ok := vars[name]; return v, ok })
}

func testFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigDefaults(t *testing.T) {
	c, _, err := loadTest(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8080" || !c.Embedded() || c.Dev || c.LogFormat != "text" || c.SessionTTL != 12*time.Hour ||
		c.Collab.MaxUploadMB != 25 || c.Collab.SMTPPort != 587 || c.Collab.MailInterval != 3*time.Minute ||
		c.OIDC.Enabled() || c.OIDC.Name != "SSO" || strings.Join(c.OIDC.Scopes, " ") != "openid email profile" ||
		c.Backup.Dir != filepath.Join(c.DataDir, "backups") || c.Backup.Keep != 5 || !c.Backup.BeforeMigrate ||
		!c.Connectors.DiscoveryIndex || c.Connectors.AllowPrivate || c.Connectors.WebhookAllowPrivate || c.Connectors.ImportAllowPrivate {
		t.Fatal("impostazioni predefinite cambiate")
	}
	names := map[string]bool{}
	for _, f := range append(env.Fields(&c), env.Fields(&env.CI{})...) {
		if names[f.Name] || f.Secret && f.Default != "" {
			t.Errorf("%s: nome duplicato o segreto predefinito", f.Name)
		}
		names[f.Name] = true
	}
}

func TestConfigValidationCollectsErrors(t *testing.T) {
	vars := map[string]string{
		"REGIA_HTTP_ADDR": "127.0.0.1:65536", "REGIA_PPROF": "0.0.0.0:9000", "REGIA_SESSION_TTL": "-1s",
		"REGIA_LOG_FORMAT": "yaml", "REGIA_MAIL_INTERVAL": "1s", "REGIA_SMTP_PORT": "-1",
		"REGIA_BASE_URL": "server.test", "REGIA_OIDC_ONLY": "true", "REGIA_BACKUP_KEEP": "-1",
		"REGIA_BACKUP_BEFORE_MIGRATE": "invalid", "REGIA_TRUSTED_PROXIES": "bad",
		"REGIA_MAX_UPLOAD_MB": "9000", "REGIA_OCR_URL": "http://ocr.test",
		"REGIA_CONNECTOR_PROXY": "https://hidden-value@proxy.test:70000",
		"DATABASE_URL":          "postgres://hidden-value@server.test:broken",
	}
	_, _, err := loadTest(vars)
	if err == nil || strings.Contains(err.Error(), "hidden-value") {
		t.Fatal("validazione assente o valori sensibili esposti")
	}
	for k := range vars {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("manca %s", k)
		}
	}
	for _, k := range []string{"REGIA_APP_DATABASE_URL", "REGIA_OCR_TENANT", "REGIA_OCR_DIR", "REGIA_OIDC_ISSUER"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("manca %s", k)
		}
	}
}

func TestConfigTOMLPrecedence(t *testing.T) {
	path := testFile(t, `REGIA_HTTP_ADDR = ":8100"
REGIA_DATA_DIR = "./fromfile"
REGIA_LOG_FORMAT = "json"
REGIA_SESSION_TTL = "30m"
REGIA_DEV = true
REGIA_SMTP_PORT = 465
REGIA_DB_LOCK_TIMEOUT = "3s"
REGIA_DB_POOL_SIZE = 8
REGIA_TRUSTED_PROXIES = ["127.0.0.1","::1"]
REGIA_MEMBER_PASSWORD_FILE = "missing"
`)
	vars := map[string]string{"REGIA_CONFIG_FILE": "missing", "REGIA_MEMBER_PASSWORD": "synthetic", "REGIA_LOG_FORMAT": "text", "REGIA_HTTP_ADDR": ":8200", "REGIA_DEV": "bad"}
	c, src, err := loadTest(vars, "--config", path, "--http", ":8300", "--dev=false")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.LockTimeout != 3*time.Second || c.Database.PoolSize != 8 {
		t.Fatal("parametri del pool non letti dal file")
	}
	if c.Dev || c.HTTPAddr != ":8300" || c.LogFormat != "text" || c.SessionTTL != 30*time.Minute || c.Collab.SMTPPort != 465 || len(c.TrustedProxies) != 2 ||
		c.MemberPassword != "synthetic" || !strings.HasSuffix(c.Backup.Dir, "fromfile/backups") {
		t.Fatal("precedenza errata")
	}
	for k, want := range map[string]string{"REGIA_HTTP_ADDR": "flag", "REGIA_CONFIG_FILE": "flag", "REGIA_SESSION_TTL": "toml", "REGIA_BACKUP_KEEP": "default", "REGIA_LOG_FORMAT": "env"} {
		if src[k] != want {
			t.Errorf("origine di %s: %s", k, src[k])
		}
	}
}

func TestConfigTOMLRejectsMistakes(t *testing.T) {
	for _, bad := range []string{`REGIA_UNKNOWN = "sensitive-value"`, `REGIA_SMTP_PASSWORD = "sensitive-value`, `REGIA_LOG_FORMAT = true`, `REGIA_PG_TEST_NOFSYNC = 1`, `REGIA_ADMIN_PASSWORD = "sensitive-value"
REGIA_ADMIN_PASSWORD_FILE = "unused"`} {
		_, _, err := loadTest(map[string]string{"REGIA_CONFIG_FILE": testFile(t, bad)})
		if err == nil || strings.Contains(err.Error(), "sensitive-value") {
			t.Fatal("errore TOML assente o segreto esposto")
		}
	}
}

func TestConfigSecrets(t *testing.T) {
	for _, f := range append(env.Fields(&Config{}), env.Fields(&env.CI{})...) {
		if !f.Secret {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			vars := map[string]string{f.Name + "_FILE": testFile(t, " synthetic-value \r\n")}
			lookup := func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
			value, source, err := f.Read(lookup)
			if err != nil || value != " synthetic-value " || source != "file" {
				t.Fatal("lettura del segreto")
			}
			vars[f.Name] = "synthetic-value"
			if _, _, err = f.Read(lookup); err == nil || !strings.Contains(err.Error(), f.Name+"_FILE") || strings.Contains(err.Error(), "synthetic-value") {
				t.Fatal("conflitto non segnalato correttamente")
			}
			delete(vars, f.Name)
			vars[f.Name+"_FILE"] = testFile(t, "\n")
			if _, _, err = f.Read(lookup); err == nil {
				t.Fatal("accettato file vuoto")
			}
		})
	}
}

func TestConfigFileSecretsAndDatabase(t *testing.T) {
	url := "postgres://service:synthetic@127.0.0.1:1/db?sslmode=disable"
	file := testFile(t, url+"\n")
	path := testFile(t, fmt.Sprintf("DATABASE_URL_FILE = %q\nREGIA_APP_DATABASE_URL_FILE = %q\n", file, file))
	c, src, err := loadTest(map[string]string{"REGIA_CONFIG_FILE": path, "REGIA_BACKUP_PASSPHRASE_FILE": testFile(t, "synthetic-value")})
	if err != nil {
		t.Fatal(err)
	}
	if c.DatabaseURL != url || c.AppDatabaseURL != url || src["DATABASE_URL"] != "file" || c.Backup.Passphrase != "synthetic-value" {
		t.Fatal("segreti non applicati")
	}
}

func TestEnvironmentImportAlias(t *testing.T) {
	for _, src := range []string{`package p; import alias "os"; var read = alias.Getenv`, `package p; import . "os"; var read = LookupEnv`} {
		if !usesEnvironment(t, "example.go", []byte(src)) {
			t.Fatal("lettura non rilevata")
		}
	}
}
