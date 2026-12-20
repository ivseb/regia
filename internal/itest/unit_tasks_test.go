//go:build devtools

package itest

import (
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
