//go:build devtools

package itest

import (
	"context"
	"testing"
)

func TestDemandEstimateRange(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/demand/requests"
	const code = "validation.demand.estimate_range"
	if r := e.admin.do("POST", path, map[string]any{"title": "Fuori limite", "estimate_low_cents": 20, "estimate_high_cents": 10}, 422); r["code"] != code {
		t.Fatal(r["code"])
	}
	id := e.admin.do("POST", path, map[string]any{"title": "Preventivo", "estimate_low_cents": 10, "estimate_high_cents": 20}, 201)["id"].(string)
	url := path + "/" + id
	for _, input := range []map[string]any{{"estimate_low_cents": 21}, {"estimate_high_cents": 9}, {"estimate_low_cents": 30, "estimate_high_cents": 29}} {
		if r := e.admin.do("PATCH", url, input, 422); r["code"] != code {
			t.Fatal(r["code"])
		}
	}
	var low, high int
	err := testDB.Owner.QueryRow(context.Background(), "select estimate_low_cents,estimate_high_cents from ext_demand where tenant_id=$1 and element_id=$2", e.tenantID, id).Scan(&low, &high)
	if err != nil || low != 10 || high != 20 {
		t.Fatalf("stima dopo il rifiuto: %d..%d, %v", low, high, err)
	}
	e.admin.do("PATCH", url, map[string]any{"estimate_low_cents": 20}, 204)
	e.admin.do("PATCH", url, map[string]any{"estimate_low_cents": 21, "clear": []string{"estimate_high_cents"}}, 204)
}
