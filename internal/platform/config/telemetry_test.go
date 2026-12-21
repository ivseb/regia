package config

import (
	"flag"
	"strings"
	"testing"
)

func TestValidateTelemetry(t *testing.T) {
	for _, v := range []string{"localhost:9150", ":9150", "0.0.0.0:9150", "127.0.0.1:0", "127.0.0.1:99999"} {
		if (Config{MetricsAddr: v}).validateTelemetry() == nil {
			t.Errorf("accettato %s", v)
		}
	}
	if err := (Config{MetricsAddr: "127.0.0.1:9150", OTLPEndpoint: "https://collector.test"}).validateTelemetry(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REGIA_METRICS_ADDR", "127.0.0.1:9150")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://private-marker@collector.test")
	if _, err := Load(flag.NewFlagSet("serve", flag.ContinueOnError), nil); err == nil || strings.Contains(err.Error(), "private-marker") {
		t.Fatal("l'errore non deve contenere credenziali")
	}
}
