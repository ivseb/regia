package main

import (
	"net/http"
	"testing"
)

// Nella stessa area ci sono salvataggi diretti, un risultato generico,
// un Apply passato come parametro e una cancellazione senza contenuto.
func TestSubmissionResponses(t *testing.T) {
	s, err := load("../..", "internal/api/devsecops")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"gateSavePolicy":          "GatePolicy",
		"gateSaveApprovers":       "approversOut_GateApprover",
		"gateSaveEvidenceMap":     "EvidenceConfig",
		"vulnSaveExceptionPolicy": "ExceptionPolicy",
		"gateDeletePolicy":        "",
	}
	for _, r := range findRoutes(s) {
		if r.decl == nil {
			continue
		}
		name := r.decl.Name.Name
		result, ok := want[name]
		if !ok {
			continue
		}
		delete(want, name)
		t.Run(name, func(t *testing.T) {
			op := analyzeHandler(r.owner, r)
			if len(op.todo) != 0 {
				t.Fatalf("diagnostica inattesa: %+v", op.todo)
			}
			accepted := op.responses[http.StatusAccepted]
			if len(accepted) != 1 || accepted[0] == nil || shortName(accepted[0]) != "proposedOut" {
				t.Errorf("proposta: risposta 202 %v", accepted)
			}
			if result == "" {
				if empty := op.responses[http.StatusNoContent]; len(empty) != 1 || empty[0] != nil {
					t.Errorf("cancellazione: risposta 204 %v", empty)
				}
				return
			}
			applied := op.responses[http.StatusOK]
			if len(applied) != 1 || applied[0] == nil || shortName(applied[0]) != result {
				t.Errorf("modifica immediata: risposta 200 %v, atteso %s", applied, result)
			}
		})
	}
	if len(want) != 0 {
		t.Errorf("gestori non trovati: %v", want)
	}
}
