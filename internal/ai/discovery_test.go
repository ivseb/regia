package ai

import (
	"strings"
	"testing"
	"time"
)

func TestDiscoveryUsesCurrentUTCDate(t *testing.T) {
	clock := time.Date(2026, 12, 20, 0, 30, 0, 0, time.FixedZone("UTC+1", 3600))
	service := New(Options{Now: func() time.Time { return clock }})
	for _, day := range []string{"2026-12-19", "2026-12-20"} {
		prompt := service.discoverySystem()
		if !strings.HasPrefix(prompt, "REGIA_DISCOVERY_1") || !strings.Contains(prompt, day+" (UTC)") {
			t.Fatalf("missing UTC date %s", day)
		}
		clock = clock.Add(time.Hour)
	}
}
