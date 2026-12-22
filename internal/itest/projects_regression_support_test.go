//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
)

// Aiuti delle prove di regressione dei progetti: il progetto di prova, il suo piano e le sonde.

// projectsRegressionProject apre un progetto con il project manager «pm» e restituisce chiave e identificativo.
func projectsRegressionProject(o *demandRegressionOrg) (key, id string) {
	admin := o.u("admin")
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": demandRegressionName("Progetto"), "template": "contract", "no_phases": true,
		"start": "2027-01-04", "end": "2027-06-30"}, http.StatusCreated)
	key, id = pj["key"].(string), pj["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+key+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": o.u("pm").member, "replace": true}, http.StatusOK)
	// Le chiavi (PRJ-1) sono per organizzazione: nelle rotte si usa l'identificativo, che è unico.
	return id, id
}

// projectsRegressionItem aggiunge una voce al piano come amministratore e restituisce chiave e identificativo.
func projectsRegressionItem(o *demandRegressionOrg, project string, fields map[string]any) (key, id string) {
	body := map[string]any{"kind": "work_package", "title": demandRegressionName("Voce"), "delivery_mode": "waterfall", "start": "2027-02-01", "end": "2027-03-26"}
	for k, v := range fields {
		body[k] = v
	}
	it := o.u("admin").do("POST", "/api/v1/projects/"+project+"/items", body, http.StatusCreated)
	return it["id"].(string), it["id"].(string)
}

// projectsRegressionProbe legge il piano del progetto (e i percorsi indicati) come amministratore.
func projectsRegressionProbe(o *demandRegressionOrg, project string, extra ...string) func(t *testing.T) string {
	paths := append([]string{"/api/v1/projects/" + project + "/plan"}, extra...)
	return func(t *testing.T) string { return demandRegressionSnapshot(t, o.u("admin"), paths...) }
}

// projectsRegressionSupplierItem crea un work package a fornitore con il contatto «vendor» e gli aggiornamenti del fornitore accesi.
func projectsRegressionSupplierItem(o *demandRegressionOrg, project string) (key, id string) {
	key, id = projectsRegressionItem(o, project, map[string]any{"delivery_mode": "supplier"})
	o.u("admin").do("PUT", "/api/v1/plan-items/"+id+"/supplier", map[string]any{"contract_amount_cents": 4000000, "contact_id": o.u("vendor").member,
		"supplier_updates": true}, http.StatusOK)
	return key, id
}

func projectsRegressionSupplierProbe(o *demandRegressionOrg, project, item string) func(t *testing.T) string {
	return projectsRegressionProbe(o, project, "/api/v1/plan-items/"+item+"/supplier")
}

var _ = fmt.Sprint
