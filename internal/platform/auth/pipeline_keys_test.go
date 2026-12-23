package auth

import "testing"

func TestPipelineKeyAllows(t *testing.T) {
	key := &Principal{ApplicationID: "app"}
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"POST", "/api/v1/devsecops/deployments", true},
		{"POST", "/api/v1/devsecops/gate", true},
		{"POST", "/api/v1/devsecops/ops/requests/OP-4/status", true},
		{"POST", "/api/v1/devsecops/ops/requests", false},
		{"POST", "/api/v1/devsecops/ops/requests//status", false},
		{"POST", "/api/v1/devsecops/ops/requests/OP-4/cancel/status", false},
		{"POST", "/api/v1/devsecops/gate/preview", false},
		{"POST", "/api/v1/devsecops/services", false},
		{"POST", "/api/v1/devsecops/service-inventories", false},
		{"POST", "/api/v1/devsecops/deployments/", false},
		{"GET", "/api/v1/devsecops/signals", false},
		{"GET", "/api/v1/devsecops/deployments", false},
		{"POST", "/api/v1/me/tokens", false},
		{"POST", "/mcp", false},
	} {
		if got := key.PipelineKeyAllows(c.method, c.path); got != c.want {
			t.Errorf("%s %s: %v", c.method, c.path, got)
		}
	}
	if !(&Principal{}).PipelineKeyAllows("GET", "/api/v1/me") {
		t.Error("il limite vale solo per le chiavi")
	}
}
