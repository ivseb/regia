package main

import "testing"

func TestGateFailureSchema(t *testing.T) {
	doc := generated(t, "devsecops", map[string]bool{})
	op := operations(doc)["POST /api/v1/devsecops/gate"]
	required := lookup(t, doc, "components", "schemas", "gateBody")["required"].([]any)
	if len(required) != 2 || required[0] != "environment" || required[1] != "format" {
		t.Errorf("campi obbligatori inattesi: %v", required)
	}
	fields := lookup(t, op, "responses", "409", "content", "application/problem+json", "schema", "properties")
	for _, name := range []string{"result", "reasons", "decision_id", "code"} {
		lookup(t, fields, name)
	}
}
