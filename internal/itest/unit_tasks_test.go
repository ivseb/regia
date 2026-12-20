//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Ogni compito d'unità dato su un reparto (non solo su un programma) fa leggere il lavoro del reparto e
// niente fuori: chi ha solo il compito apre la story del reparto, non quella di un altro reparto. Sviluppo
// modifica, Business e Collaudo commentano (e allegano), Lettura legge soltanto.
func TestUnitTasksReadTheirUnitOnly(t *testing.T) {
	e := newTracEnv(t)
	payments, marketing := spUnit(t, e, "Reparto pagamenti", "department", "", ""), spUnit(t, e, "Reparto marketing", "department", "", "")
	_, inside := teamStory(t, e, "Core", payments, "Bonifico istantaneo")
	_, outside := teamStory(t, e, "Campagne", marketing, "Newsletter")

	cases := []struct {
		task           string
		write, comment bool
	}{
		{"unit_read", false, false},
		{"unit_business", false, true},
		{"unit_test", false, true},
		{"unit_delivery", true, true},
		{"unit_coordinate", false, false},
	}
	for _, c := range cases {
		u := unitMember(t, e, strings.ReplaceAll(c.task, "_", ""))
		spGrant(t, e, u.member, payments, c.task)

		story := cObj(u.do("GET", "/api/v1/elements/"+inside, nil, http.StatusOK)["element"])
		u.do("GET", "/api/v1/elements/"+outside, nil, http.StatusNotFound)
		if body := u.doRaw("GET", "/api/v1/elements?q=type:story", nil).body; !strings.Contains(body, inside) || strings.Contains(body, outside) {
			t.Fatalf("%s: la ricerca mostra solo il lavoro del reparto: %s", c.task, body)
		}

		edit := u.doRaw("PATCH", "/api/v1/elements/"+story["id"].(string), map[string]any{"title": "Bonifico " + c.task, "version": story["version"]})
		if got := edit.status == http.StatusOK; got != c.write {
			t.Fatalf("%s: modifica della story %d %s", c.task, edit.status, edit.body)
		}
		comment := u.doRaw("POST", "/api/v1/elements/"+inside+"/comments", map[string]any{"body": "Domanda di " + c.task})
		if got := comment.status == http.StatusCreated; got != c.comment {
			t.Fatalf("%s: commento %d %s", c.task, comment.status, comment.body)
		}
		// Allega chi commenta o modifica, con il permesso sull'unità come sull'organizzazione.
		want := http.StatusForbidden
		if c.comment || c.write {
			want = http.StatusCreated
		}
		u.upload("/api/v1/elements/"+inside+"/attachments", "nota-"+c.task+".txt", []byte("Nota"), "", want)
	}

	// La pagina dei ruoli conta gli incarichi dati sulle unità: senza, il compito sembra non averlo nessuno.
	for _, it := range cList(e.admin.do("GET", "/api/v1/admin/roles", nil, http.StatusOK)["items"]) {
		if r := cObj(it); r["key"] == "unit_read" && r["scoped_count"] != float64(1) {
			t.Fatalf("incarichi su unità del compito Lettura: %v, atteso 1", r["scoped_count"])
		}
	}
}

// Chi legge solo il suo reparto apre la configurazione che serve alle pagine di richieste, progetti e
// lavoro (impostazioni, modelli, valutazioni, contesto delle modifiche in blocco); i dati che contano tutta
// l'organizzazione (ore di tutti, rilasci, graduatoria) restano a chi legge l'organizzazione.
func TestUnitReaderOpensConfigurationNotOrgData(t *testing.T) {
	e := newTracEnv(t)
	dept := spUnit(t, e, "Reparto pagamenti", "department", "", "")
	teamStory(t, e, "Core", dept, "Bonifico istantaneo")
	reader := unitMember(t, e, "lettrice")
	spGrant(t, e, reader.member, dept, "unit_read")

	for _, path := range []string{"/plan-templates", "/projects/settings", "/projects/document-plan", "/projects/document-plan/history",
		"/report/settings", "/review-config", "/review-config/dossier-fields", "/work/bulk/context"} {
		if r := reader.doRaw("GET", "/api/v1"+path, nil); r.status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, r.status, r.body)
		}
	}
	for _, path := range []string{"/work/time/report", "/devsecops/releases", "/portfolio/ranking"} {
		if r := reader.doRaw("GET", "/api/v1"+path, nil); r.status != http.StatusForbidden {
			t.Fatalf("%s resta a chi legge l'organizzazione: %d %s", path, r.status, r.body)
		}
	}
}

// «Da fare» propone la prossima seduta di un organo di cui non si fa parte solo a chi legge tutta
// l'organizzazione: chi legge solo il suo reparto non apre le sedute degli altri organi.
func TestNextMeetingOfOtherBodiesOnlyForOrgReaders(t *testing.T) {
	e := newTracEnv(t)
	dept := spUnit(t, e, "Reparto pagamenti", "department", "", "")
	reader, viewer := unitMember(t, e, "lettrice"), unitMember(t, e, "lettoreorg")
	spGrant(t, e, reader.member, dept, "unit_read")
	spExec(t, `insert into role_assignments (tenant_id, role_id, member_id) values ($1, $2, $3)`, e.tenantID, spRole(t, e, "viewer"), viewer.member)
	body := e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Comitato prova", "kind": "steering", "chair_id": e.admin.member}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body["id"], "title": "Seduta prova", "scheduled_at": "2031-03-10T10:00:00Z"}, http.StatusCreated)

	if m := viewer.do("GET", "/api/v1/todo", nil, http.StatusOK)["next_meeting"]; m == nil {
		t.Fatal("chi legge l'organizzazione vede la prossima seduta")
	}
	if m := reader.do("GET", "/api/v1/todo", nil, http.StatusOK)["next_meeting"]; m != nil {
		t.Fatalf("chi legge solo il reparto non riceve la seduta di un altro organo: %v", m)
	}
}

// Chi modifica in una divisione apre richieste nella sua divisione: /me gliela propone, la richiesta nasce
// con quell'unità responsabile (e richiedente) e lui la ritrova. Non senza unità, non in un'altra divisione,
// non in un team: lì si lavora sugli elementi che ci sono.
func TestDirectorOpensRequestsInDivision(t *testing.T) {
	e := newTracEnv(t)
	retail := spUnit(t, e, "Divisione retail", "division", "", "")
	corporate := spUnit(t, e, "Divisione corporate", "division", "", "")
	team := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "App retail", "parent_id": retail}, http.StatusCreated)["id"].(string)
	director := unitMember(t, e, "direttrice")
	spGrant(t, e, director.member, retail, "unit_delivery")

	units := cList(cObj(director.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["request_units"])
	if len(units) != 1 || cObj(units[0])["id"] != retail {
		t.Fatalf("unità in cui la direttrice apre richieste: %v", units)
	}
	director.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Senza unità"}, http.StatusForbidden)
	director.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Altra divisione", "unit_id": corporate}, http.StatusForbidden)
	director.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nel team", "unit_id": team}, http.StatusUnprocessableEntity)

	r := director.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Carta prepagata per i giovani", "unit_id": retail}, http.StatusCreated)
	el := cObj(director.do("GET", "/api/v1/elements/"+r["key"].(string), nil, http.StatusOK)["element"])
	if el["unit_id"] != retail {
		t.Fatalf("unità responsabile della richiesta: %v, attesa la divisione", el["unit_id"])
	}
	var requesting string
	if err := testDB.Owner.QueryRow(context.Background(), `select requesting_unit_id::text from ext_demand where element_id = $1`, el["id"]).Scan(&requesting); err != nil || requesting != retail {
		t.Fatalf("unità richiedente: %q %v", requesting, err)
	}
	// Chi modifica sull'organizzazione continua a crearle senza scegliere l'unità.
	e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Dall'organizzazione"}, http.StatusCreated)
}
