//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// Ciò che si vedeva e non si poteva gestire: applicazioni del change, change di un rilascio già uscito,
// registrazione a mano annullata. Ogni comando risponde a chi lo può usare e a nessun altro.
func TestChangeGestibili(t *testing.T) {
	e := newAvantiEnv(t, "chgest")
	ctx := context.Background()

	// --- Nuovo change: la finestra deve avere la fine dopo l'inizio.
	r := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Finestra al contrario", "class": "Normale",
		"window_start": "2026-12-20T10:00:00Z", "window_end": "2026-12-20T09:00:00Z"}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.change.window_order" {
		t.Fatalf("finestra al contrario: %v", r)
	}
	e.reader.do("POST", "/api/v1/changes", map[string]any{"title": "Non deve passare", "class": "Normale"}, http.StatusForbidden)

	// --- Applicazioni del change: chi può modificare le aggiunge e le toglie, il lettore no.
	chg := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Cambio delle applicazioni", "class": "Normale", "applications": []string{"SIN"}}, http.StatusCreated)
	num := chg["number"].(string)
	if len(chgList(chg["applications"])) != 1 || chg["can_edit_links"] != true {
		t.Fatalf("change nuovo: %v %v", chg["applications"], chg["can_edit_links"])
	}
	if v := e.reader.do("GET", "/api/v1/changes/"+num, nil, http.StatusOK); v["can_edit_links"] == true {
		t.Fatalf("il lettore vede il comando: %v", v["can_edit_links"])
	}
	appPath := "/api/v1/changes/" + num + "/applications"
	e.reader.do("PUT", appPath, map[string]any{"add": []string{"POL"}}, http.StatusForbidden)
	v := e.rm.do("PUT", appPath, map[string]any{"add": []string{"POL"}}, http.StatusOK)
	if len(chgList(v["applications"])) != 2 {
		t.Fatalf("dopo l'aggiunta: %v", v["applications"])
	}
	v = e.rm.do("PUT", appPath, map[string]any{"remove": []string{"SIN"}}, http.StatusOK)
	if apps := chgList(v["applications"]); len(apps) != 1 || chgObj(apps[0])["code"] != "POL" {
		t.Fatalf("dopo la rimozione: %v", v["applications"])
	}
	if n := e.audits("devsecops.change.applications"); n != 2 {
		t.Fatalf("registro delle applicazioni: %d", n)
	}

	// --- Rilascio uscito senza change: chi gestisce i rilasci lo collega, il lettore no.
	e.release("prod", "7.0.0", "")
	var relID string
	if err := e.d.Owner.QueryRow(ctx, "select id::text from releases where tenant_id = $1 and version = '7.0.0'", e.ten.TenantID).Scan(&relID); err != nil {
		t.Fatal(err)
	}
	chgPath := "/api/v1/devsecops/releases/" + relID + "/change"
	e.reader.do("PUT", chgPath, map[string]any{"change": num}, http.StatusForbidden)
	e.rm.do("PUT", chgPath, map[string]any{"change": num}, http.StatusOK)
	var got string
	if err := e.d.Owner.QueryRow(ctx, "select coalesce(change_number,'') from releases where id = $1", relID).Scan(&got); err != nil || got != num {
		t.Fatalf("change del rilascio: %q %v", got, err)
	}
	if n := e.audits("devsecops.release.change"); n != 1 {
		t.Fatalf("registro del collegamento: %d", n)
	}
	// Un rilascio della pipeline non si annulla.
	if r := e.rm.do("POST", "/api/v1/devsecops/releases/"+relID+"/void", map[string]any{"reason": "prova"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.release_not_manual" {
		t.Fatalf("annullare un rilascio della pipeline: %v", r)
	}

	// --- Registrazione a mano: si annulla con il motivo e il piano torna «pianificato».
	p := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "MyRelease", "application": "SIN", "change": "CHG-MAN-2", "planned_for": "2026-12-17"}, http.StatusCreated)
	planID := chgObj(p["plan"])["id"].(string)
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, "CHG-MAN-2")
		if err != nil || ca == nil {
			t.Fatalf("change del piano: %+v %v", ca, err)
		}
		return devsecops.SetChangeAuthorized(ctx, tx, engine.Actor{MemberID: e.admin.member}, ca.ID, devsecops.ChangeViaResponsabile, "")
	})
	d := e.rm.do("POST", "/api/v1/devsecops/release-plans/"+planID+"/declare", map[string]any{"reason": "Installata dal fornitore",
		"at": time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339)}, http.StatusCreated)
	manualID := chgObj(d["release"])["id"].(string)
	voidPath := "/api/v1/devsecops/releases/" + manualID + "/void"
	e.reader.do("POST", voidPath, map[string]any{"reason": "errore"}, http.StatusForbidden)
	if r := e.rm.do("POST", voidPath, map[string]any{"reason": " "}, http.StatusUnprocessableEntity); r["code"] != "validation.reason_required" {
		t.Fatalf("senza motivo: %v", r)
	}
	e.rm.do("POST", voidPath, map[string]any{"reason": "Registrata per sbaglio"}, http.StatusOK)
	var status string
	if err := e.d.Owner.QueryRow(ctx, "select status from release_plans where id = $1", planID).Scan(&status); err != nil || status != "planned" {
		t.Fatalf("stato del piano dopo l'annullamento: %q %v", status, err)
	}
	if n := e.count("select count(*) from deployments where tenant_id = '" + e.ten.TenantID + "' and release_id = '" + manualID + "'"); n != 0 {
		t.Fatalf("deploy rimasti: %d", n)
	}
	if n := e.audits("devsecops.release.void"); n != 1 {
		t.Fatalf("registro dell'annullamento: %d", n)
	}
	if r := e.rm.do("POST", voidPath, map[string]any{"reason": "ancora"}, http.StatusUnprocessableEntity); !strings.HasPrefix(r["code"].(string), "validation.devsecops.") {
		t.Fatalf("annullare due volte: %v", r)
	}
}
