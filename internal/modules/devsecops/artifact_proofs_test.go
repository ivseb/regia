package devsecops

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestArtifactSpecification(t *testing.T) {
	raw := json.RawMessage(`{"openapi":"3.0.0","info":{"version":"1"},"paths":{"/items":{"get":{"operationId":"list"}}}}`)
	hash, verdict, _, err := evaluateSpec(raw, "1", "design", "2")
	if err != nil || verdict != "passed" {
		t.Fatalf("progettazione %v %v", verdict, err)
	}
	for _, rule := range []string{"1", "2"} {
		same, result, issues, err := evaluateSpec(raw, "1", "delivery", rule)
		if err != nil || same != hash || !slices.Contains(issues, "responses") || (rule == "2") != slices.Contains(issues, "summary") || rule == "1" && result != "warning" || rule == "2" && result != "failed" {
			t.Fatalf("v%s %q %v %v", rule, result, issues, err)
		}
	}
	if _, _, _, err := evaluateSpec(raw, "1", "design", "3"); err == nil {
		t.Fatal("regola sconosciuta")
	}
	if _, _, _, err := evaluateSpec(raw, "1.0", "design", "2"); err == nil {
		t.Fatal("versioni diverse")
	}
}

func TestArtifactRepeatedSpecification(t *testing.T) {
	v := ArtifactView{Key: ArtifactKey{Digest: "sha-1"}, Items: []ArtifactProof{
		{Kind: "security", Source: "A", Digest: "sha-2", Outcome: "received"},
		{Kind: "api", Phase: "validation", Digest: "sha-1", SpecHash: "A", RuleVersion: "1", Outcome: "passed"},
		{Kind: "api", Phase: "design", Digest: "sha-1", SpecHash: "B", RuleVersion: "1", Outcome: "passed"},
		{Kind: "api", Phase: "design", Digest: "sha-1", SpecHash: "A", RuleVersion: "1", Outcome: "passed"},
	}}
	summarizeArtifact(&v)
	if v.Items[0].State != "different" || v.Items[3].State != "superseded" || !slices.Contains(v.Missing, "design") || !slices.Contains(v.Missing, "security") || v.Summary.Valid != 1 {
		t.Fatalf("stato delle prove %v", v)
	}
}
