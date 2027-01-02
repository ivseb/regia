//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
)

const startPath = "/api/v1/setup/start"

func setupStepOf(t *testing.T, st map[string]any, key string) map[string]any {
	t.Helper()
	for _, raw := range st["steps"].([]any) {
		if s := raw.(map[string]any); s["key"] == key {
			return s
		}
	}
	t.Fatalf("passo %s mancante", key)
	return nil
}

func doraApplies(t *testing.T, tenantID string) bool {
	t.Helper()
	var on bool
	if err := needDB(t).Owner.QueryRow(context.Background(), `select coalesce((select dora_applies from tenant_regulations where tenant_id=$1), false)
 and exists(select from incident_schemes where tenant_id=$1 and key='dora' and active)`, tenantID).Scan(&on); err != nil {
		t.Fatal(err)
	}
	return on
}

// Un'assicurazione sceglie «con controlli»: l'anteprima non scrive niente, l'applicazione combina i due modelli, porta
// DORA e NIS2 e DORA resta accesa.
func TestSetupStartRegulatedFinance(t *testing.T) {
	a := newAdminEnv(t)
	st := a.admin.do("GET", "/api/v1/setup", nil, 200)
	if st["fresh"] != true || st["start"] != "" || setupStepOf(t, st, "start")["done"] != false {
		t.Fatalf("organizzazione nuova: %v", st)
	}
	a.admin.do("GET", startPath+"?choice=boh", nil, 422)
	a.admin.do("GET", startPath+"?choice=team&finance=true", nil, 422)

	pre := a.admin.do("GET", startPath+"?choice=regulated&finance=true", nil, 200)
	if pre["applied"] != false || pre["new"].(float64) == 0 {
		t.Fatalf("anteprima: %v", pre)
	}
	if st = a.admin.do("GET", "/api/v1/setup", nil, 200); st["fresh"] != true || st["model"] != "" {
		t.Fatalf("l'anteprima ha scritto: %v", st)
	}

	res := a.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, 201)
	if res["applied"] != true || res["new"] != pre["new"] {
		t.Fatalf("applicazione diversa dall'anteprima: %v e %v", res["new"], pre["new"])
	}
	catalogs := map[string]bool{}
	for _, raw := range res["items"].([]any) {
		if it := raw.(map[string]any); it["kind"] == "catalog" {
			catalogs[it["key"].(string)] = it["state"] == "new"
		}
	}
	if !catalogs["dora"] || !catalogs["nis2"] {
		t.Fatalf("norme: %v", catalogs)
	}
	if !doraApplies(t, a.ten.TenantID) {
		t.Fatal("DORA spenta per un'assicurazione")
	}
	models := map[string]bool{}
	for _, raw := range a.admin.do("GET", "/api/v1/setup/applied", nil, 200)["models"].([]any) {
		models[raw.(map[string]any)["key"].(string)] = true
	}
	if !models["regulated_sdlc"] || !models["demand_project"] {
		t.Fatalf("modelli: %v", models)
	}
	st = a.admin.do("GET", "/api/v1/setup", nil, 200)
	// I processi adattati dalla partenza sono la partenza: niente «Modificato», e niente da ripristinare.
	for _, raw := range a.admin.do("GET", "/api/v1/setup/applied", nil, 200)["processes"].([]any) {
		if o := raw.(map[string]any); o["state"] == "modified" {
			t.Errorf("il processo %v risulta modificato subito dopo la partenza", o["key"])
		}
	}
	if st["fresh"] != false || st["start"] != "regulated" || setupStepOf(t, st, "start")["done"] != true || setupStepOf(t, st, "modules")["done"] != true {
		t.Fatalf("dopo la scelta: %v", st)
	}
	if again := a.admin.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, 201); again["new"] != float64(0) {
		t.Fatalf("la seconda volta crea ancora: %v", again["new"])
	}
}

// «Con controlli» unisce due modelli: sicurezza, architettura e privacy si valutano una volta sul progetto, e nessuno
// dei due le riapre per ogni applicazione toccata.
func TestSetupStartRegulatedReviewsOncePerProject(t *testing.T) {
	a := newAdminEnv(t)
	a.admin.do("POST", startPath, map[string]any{"choice": "regulated"}, 201)
	rules := func(process string) string {
		cur := a.admin.do("GET", "/api/v1/processes/"+process, nil, 200)["current"].(map[string]any)
		return jsonString(cur["rules"])
	}
	for _, process := range []string{"project_standard", "work_package_standard"} {
		for _, review := range []string{"security_review_wp", "design_review_wp", "application_dpia"} {
			if strings.Contains(rules(process), review) {
				t.Errorf("%s opens %s on every application", process, review)
			}
		}
	}
	if !strings.Contains(rules("project_standard"), "project_security") {
		t.Fatal("the project no longer opens its security assessment")
	}
}

// Un modello che non porta DORA non la spegne a chi l'ha già.
func TestSetupModelKeepsChosenDora(t *testing.T) {
	a := newAdminEnv(t)
	a.admin.do("POST", "/api/v1/setup/models/bank_insurance", nil, 201)
	if !doraApplies(t, a.ten.TenantID) {
		t.Fatal("la banca deve avere DORA")
	}
	a.admin.do("POST", "/api/v1/setup/models/demand_project", nil, 201)
	if !doraApplies(t, a.ten.TenantID) {
		t.Fatal("il secondo modello ha spento DORA")
	}
	b := newAdminEnv(t)
	b.admin.do("POST", startPath, map[string]any{"choice": "standard"}, 201)
	if doraApplies(t, b.ten.TenantID) {
		t.Fatal("DORA accesa senza averla chiesta")
	}
}

// «Parto da vuoto» non crea niente ma si ricorda; un editor non può scegliere.
func TestSetupStartEmpty(t *testing.T) {
	a := newAdminEnv(t)
	res := a.admin.do("POST", startPath, map[string]any{"choice": "empty"}, 201)
	if res["new"] != float64(0) {
		t.Fatalf("da vuoto: %v", res)
	}
	st := a.admin.do("GET", "/api/v1/setup", nil, 200)
	if st["fresh"] != false || st["start"] != "empty" || st["model"] != "" || setupStepOf(t, st, "start")["done"] != true {
		t.Fatalf("scelta non ricordata: %v", st)
	}
	ed := a.createMember("editor", "editor")
	ed.do("GET", startPath+"?choice=standard", nil, 403)
	ed.do("POST", startPath, map[string]any{"choice": "standard"}, 403)
}
