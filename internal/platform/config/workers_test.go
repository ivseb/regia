package config

import (
	"strings"
	"testing"
	"time"

	"regia/internal/platform/config/env"
)

func TestWorkerSettings(t *testing.T) {
	c, _, err := loadTest(nil)
	if err != nil || !c.Workers.Enabled || c.Collab.MailInterval != 3*time.Minute || c.Workers.Webhook != 5*time.Second || c.Workers.SessionCleanup != time.Hour || c.Workers.EarnedValue != 24*time.Hour {
		t.Fatalf("predefiniti: %+v, %v", c.Workers, err)
	}
	vars := map[string]string{"REGIA_WORKERS": "off", "REGIA_MAIL_INTERVAL": "0"}
	for _, f := range env.Fields(&c.Workers) {
		if d, ok := f.Value.Interface().(time.Duration); ok {
			if d <= 0 {
				t.Errorf("%s disabilitato", f.Name)
			}
			vars[f.Name] = "0"
		}
	}
	c, _, err = loadTest(vars)
	if err != nil || c.Workers != (Workers{}) || c.Collab.MailInterval != 0 {
		t.Fatalf("disattivazione: %+v, %v", c.Workers, err)
	}
	vars["REGIA_WORKERS"] = "on"
	vars["REGIA_GITHUB_INTERVAL"] = "25s"
	c, _, err = loadTest(vars)
	if err != nil || c.Workers != (Workers{Enabled: true, GitHub: 25 * time.Second}) {
		t.Fatalf("attivazione: %+v, %v", c.Workers, err)
	}
	invalid := map[string]string{"REGIA_WORKERS": "maybe", "REGIA_WIKI_INTERVAL": "-1s", "REGIA_PROCESS_INTERVAL": "invalid", "REGIA_MAIL_INTERVAL": "1s"}
	_, _, err = loadTest(invalid)
	for k := range invalid {
		if err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s accettato: %v", k, err)
		}
	}
}

func TestWorkerTOML(t *testing.T) {
	path := testFile(t, `REGIA_WORKERS = false
REGIA_MAIL_INTERVAL = "0"
REGIA_GITHUB_INTERVAL = "6m"
REGIA_WIKI_INTERVAL = "5s"
`)
	c, src, err := loadTest(map[string]string{"REGIA_WIKI_INTERVAL": "12s"}, "--config", path)
	if err != nil || c.Workers.Enabled || c.Collab.MailInterval != 0 || c.Workers.GitHub != 6*time.Minute || c.Workers.Wiki != 12*time.Second || src["REGIA_WIKI_INTERVAL"] != "env" || src["REGIA_WORKERS"] != "toml" {
		t.Fatalf("configurazione dei lavori: %+v, %v", c.Workers, err)
	}
}
