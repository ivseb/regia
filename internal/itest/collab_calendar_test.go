//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Calendario aziendale (docs/development/company-calendar.md): con il calendario predefinito i
// conti sono quelli di sempre; una chiusura e il santo patrono di una sede tolgono giorni alla
// capacità dei team e alle ore attese dei fogli ore di quella sede e non alle altre; una
// settimana con il sabato lavorativo; le scadenze in giorni lavorativi saltano la chiusura;
// permessi (amministratore e responsabile «Organizzazione» sì; chi gestisce i budget e gli altri no).
func TestCompanyCalendar(t *testing.T) {
	e := newRespEnv(t, viewers("uff:finance", "resp", "plain", "mil", "rom", "sab"))
	ctx := context.Background()
	obj := asObj
	items := func(v any) []any { return asList(v) }

	// --- Il predefinito: nessuno ha configurato niente, i conti sono quelli di oggi.
	plain := e.as("plain")
	l := plain.do("GET", "/api/v1/calendars", nil, http.StatusOK)
	if len(items(l["items"])) != 1 || l["can_edit"] != false {
		t.Fatalf("elenco di partenza: %v", l)
	}
	def := obj(items(l["items"])[0])
	if def["is_default"] != true || def["country"] != "IT" || def["national"] != true || len(items(def["week"])) != 5 || len(items(def["days"])) != 0 {
		t.Fatalf("calendario predefinito: %v", def)
	}

	// Due sedi con una persona ciascuna, due team con una persona a tempo pieno (uno nella sede di Milano, l'altro no).
	unit := func(name string) string {
		return e.adm.do("POST", "/api/v1/org/units", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
	}
	milano, roma := unit("Milano"), unit("Roma")
	e.adm.do("PUT", "/api/v1/org/units/"+milano+"/members/"+e.ids["mil"], map[string]any{"role": "member"}, http.StatusOK)
	e.adm.do("PUT", "/api/v1/org/units/"+roma+"/members/"+e.ids["rom"], map[string]any{"role": "member"}, http.StatusOK)
	teamMi := e.adm.do("POST", "/api/v1/teams", map[string]any{"name": "Team Milano", "parent_id": milano}, http.StatusCreated)["id"].(string)
	teamRm := e.adm.do("POST", "/api/v1/teams", map[string]any{"name": "Team Roma"}, http.StatusCreated)["id"].(string)
	e.adm.do("PUT", "/api/v1/work/teams/"+teamMi+"/members", map[string]any{"member_id": e.ids["mil"]}, http.StatusOK)
	e.adm.do("PUT", "/api/v1/work/teams/"+teamRm+"/members", map[string]any{"member_id": e.ids["rom"]}, http.StatusOK)
	capacity := func(from, to string) map[string][]float64 {
		out := map[string][]float64{}
		for _, it := range items(e.adm.do("GET", "/api/v1/teams/load?from="+from+"&to="+to, nil, http.StatusOK)["items"]) {
			team := obj(it)
			for _, w := range items(team["weeks"]) {
				out[team["name"].(string)] = append(out[team["name"].(string)], obj(w)["capacity_days"].(float64))
			}
		}
		return out
	}
	mil, rom := e.as("mil"), e.as("rom")
	week := func(u *user, w string) map[string]any {
		return u.do("GET", "/api/v1/work/timesheet?week="+w, nil, http.StatusOK)
	}
	// Settimana del 7 dicembre 2026: l'8 è festivo, restano 4 giorni.
	if c := capacity("2026-12-07", "2026-12-07"); c["Team Milano"][0] != 4 || c["Team Roma"][0] != 4 {
		t.Fatalf("capacità con il predefinito: %v", c)
	}
	if a, b := week(mil, "2026-12-07")["capacity"].(float64), week(rom, "2026-12-07")["capacity"].(float64); a != 4*480 || b != 4*480 {
		t.Fatalf("ore attese con il predefinito: %v %v", a, b)
	}

	// --- Chi configura: utente normale no; finance.write sì; responsabile «Organizzazione» sì.
	milan := map[string]any{
		"name": "Milano", "country": "IT", "national": true, "week": []int{1, 2, 3, 4, 5},
		"days": []map[string]any{
			{"kind": "patron", "name": "Sant'Ambrogio", "from": "2020-12-07", "to": "2020-12-07", "yearly": true},
			{"kind": "closure", "name": "Chiusura di fine anno", "from": "2026-12-28", "to": "2026-12-31", "yearly": false},
		},
		"links": []map[string]any{{"kind": "org_unit", "id": milano}},
	}
	plain.do("POST", "/api/v1/calendars", milan, http.StatusForbidden)
	plain.do("PUT", "/api/v1/calendars/default", map[string]any{"name": "x", "week": []int{1}}, http.StatusForbidden)
	plain.do("POST", "/api/v1/calendars/preview", map[string]any{"calendar": milan, "month": "2026-12"}, http.StatusOK) // l'anteprima non scrive niente
	resp := e.as("resp")
	resp.do("POST", "/api/v1/calendars", milan, http.StatusForbidden)
	own := e.assign("organization", "", "", map[string]any{"member_id": e.ids["resp"]})
	if !resp.do("GET", "/api/v1/calendars", nil, http.StatusOK)["can_edit"].(bool) {
		t.Fatal("il responsabile dell'area Organizzazione deve poter modificare")
	}
	// Una chiave d'oggetto in quest'area non esiste: solo l'area intera.
	e.adm.do("POST", "/api/v1/config-owners", map[string]any{"area": "organization", "kind": "process", "key": "x", "member_id": e.ids["resp"]}, http.StatusUnprocessableEntity)
	// Anteprima: dicembre 2026 con il patrono (7), l'Immacolata (8) e la chiusura (28-31).
	pv := resp.do("POST", "/api/v1/calendars/preview", map[string]any{"calendar": milan, "month": "2026-12"}, http.StatusOK)
	kinds := map[string]string{}
	for _, d := range items(pv["days"]) {
		kinds[obj(d)["date"].(string)] = obj(d)["kind"].(string)
	}
	if kinds["2026-12-07"] != "patron" || kinds["2026-12-08"] != "national" || kinds["2026-12-29"] != "closure" || kinds["2026-12-12"] != "weekend" || kinds["2026-12-09"] != "" {
		t.Fatalf("anteprima: %v", kinds)
	}
	// Dicembre 2026 ha 23 giorni feriali: meno il 7, l'8, il 25 e le quattro chiusure restano 16.
	if pv["workdays"].(float64) != 16 {
		t.Fatalf("giorni lavorativi di dicembre a Milano: %v", pv["workdays"])
	}
	created := resp.do("POST", "/api/v1/calendars", milan, http.StatusCreated)
	calMi := created["id"].(string)
	resp.do("POST", "/api/v1/calendars", milan, http.StatusUnprocessableEntity) // stesso nome
	e.revoke(own)
	resp.do("POST", "/api/v1/calendars", map[string]any{"name": "Altro", "week": []int{1}}, http.StatusForbidden)
	// Gestire i budget non basta: i calendari li cura chi risponde dell'organizzazione.
	e.as("uff").do("POST", "/api/v1/calendars", map[string]any{"name": "Altro", "week": []int{1}}, http.StatusForbidden)
	uff := e.as("admin")

	// --- La chiusura e il patrono tolgono giorni a Milano, non a Roma.
	if c := capacity("2026-12-07", "2026-12-07"); c["Team Milano"][0] != 3 || c["Team Roma"][0] != 4 {
		t.Fatalf("capacità dopo il patrono: %v", c)
	}
	if c := capacity("2026-12-28", "2026-12-28"); c["Team Milano"][0] != 0 || c["Team Roma"][0] != 4 {
		t.Fatalf("capacità nella settimana di chiusura: %v", c)
	}
	if a, b := week(mil, "2026-12-07")["capacity"].(float64), week(rom, "2026-12-07")["capacity"].(float64); a != 3*480 || b != 4*480 {
		t.Fatalf("ore attese dopo il patrono: Milano %v, Roma %v", a, b)
	}
	days := items(week(mil, "2026-12-28")["days"])
	if obj(days[1])["holiday"] != true || obj(days[1])["capacity"].(float64) != 0 || week(rom, "2026-12-28")["capacity"].(float64) != 4*480 {
		t.Fatalf("settimana di chiusura: %v", days[1])
	}

	// --- Sabato lavorativo: una persona con un calendario di sei giorni (40 ore su 6 giorni).
	sab := e.as("sab")
	ts := week(sab, "2026-12-14")
	if ts["capacity"].(float64) != 5*480 || obj(items(ts["days"])[5])["capacity"].(float64) != 0 {
		t.Fatalf("senza calendario proprio il sabato non è lavorativo: %v", ts["capacity"])
	}
	six := uff.do("POST", "/api/v1/calendars", map[string]any{"name": "Sei giorni", "country": "IT", "national": true, "week": []int{1, 2, 3, 4, 5, 6},
		"days": []any{}, "links": []map[string]any{{"kind": "member", "id": e.ids["sab"]}}}, http.StatusCreated)
	ts = week(sab, "2026-12-14")
	sd := obj(items(ts["days"])[5])
	if ts["capacity"].(float64) != 6*400 || sd["workday"] != true || sd["capacity"].(float64) != 400 {
		t.Fatalf("settimana con il sabato lavorativo: capacità %v, sabato %v", ts["capacity"], sd)
	}
	// Chi non è collegato resta sul predefinito.
	if week(rom, "2026-12-14")["capacity"].(float64) != 5*480 {
		t.Fatal("Roma non doveva cambiare")
	}

	// --- Un destinatario ha un solo calendario: assegnarlo a un altro lo sposta (e l'audit lo dice).
	uff.do("PUT", "/api/v1/calendars/"+six["id"].(string), map[string]any{"name": "Sei giorni", "country": "IT", "national": true, "week": []int{1, 2, 3, 4, 5, 6},
		"days": []any{}, "links": []map[string]any{{"kind": "member", "id": e.ids["sab"]}, {"kind": "org_unit", "id": milano}}}, http.StatusOK)
	got := e.adm.do("GET", "/api/v1/calendars", nil, http.StatusOK)
	for _, c := range items(got["items"]) {
		if obj(c)["id"] == calMi && len(items(obj(c)["links"])) != 0 {
			t.Fatalf("Milano doveva passare al calendario a sei giorni: %v", obj(c)["links"])
		}
	}
	// Torna a Milano.
	uff.do("PUT", "/api/v1/calendars/"+calMi, milan, http.StatusOK)

	// --- Scadenza in giorni lavorativi: il calendario predefinito con una chiusura (9 e 10 dicembre).
	// Da venerdì 4 dicembre 2026 + 5 giorni lavorativi: il 7, (8 festivo), 9, 10, 11, 14 = lunedì 14;
	// con la chiusura: 7, 11, 14, 15, 16.
	var tid string
	if err := testDB.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, e.slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	due := func() time.Time {
		var out time.Time
		err := testDB.InTenant(ctx, tid, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			set, err := calendar.Load(ctx, tx)
			if err != nil {
				return err
			}
			d0, _ := calendar.Parse("2026-12-04")
			out = set.Default().AddWorkdays(d0, 5)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := due(); got.Format(time.DateOnly) != "2026-12-14" {
		t.Fatalf("scadenza senza chiusura: %s", got.Format(time.DateOnly))
	}
	uff.do("PUT", "/api/v1/calendars/default", map[string]any{"name": "Calendario aziendale", "country": "IT", "national": true, "week": []int{1, 2, 3, 4, 5},
		"days": []map[string]any{{"kind": "closure", "name": "Ponte dell'Immacolata", "from": "2026-12-09", "to": "2026-12-10", "yearly": false}}}, http.StatusOK)
	if got := due(); got.Format(time.DateOnly) != "2026-12-16" {
		t.Fatalf("scadenza con la chiusura del 9 e 10 dicembre: %s", got.Format(time.DateOnly))
	}
	// Il predefinito vale per chi non ha un calendario: anche Roma perde 9 e 10 dicembre.
	if c := capacity("2026-12-07", "2026-12-07"); c["Team Roma"][0] != 2 || c["Team Milano"][0] != 3 {
		t.Fatalf("capacità con la chiusura nel predefinito: %v", c)
	}
	// Il predefinito non ha destinatari e non si elimina.
	uff.do("PUT", "/api/v1/calendars/default", map[string]any{"name": "Calendario aziendale", "country": "IT", "national": true, "week": []int{1, 2, 3, 4, 5},
		"links": []map[string]any{{"kind": "member", "id": e.ids["rom"]}}}, http.StatusUnprocessableEntity)
	for _, c := range items(uff.do("GET", "/api/v1/calendars", nil, http.StatusOK)["items"]) {
		if obj(c)["is_default"] == true {
			uff.do("DELETE", "/api/v1/calendars/"+obj(c)["id"].(string), nil, http.StatusUnprocessableEntity)
		}
	}
	// Validazioni.
	uff.do("POST", "/api/v1/calendars", map[string]any{"name": "Vuoto", "week": []int{}}, http.StatusUnprocessableEntity)
	uff.do("POST", "/api/v1/calendars", map[string]any{"name": "Data", "week": []int{1}, "days": []map[string]any{{"kind": "closure", "name": "x", "from": "2026-12-10", "to": "2026-12-01"}}}, http.StatusUnprocessableEntity)
	uff.do("POST", "/api/v1/calendars", map[string]any{"name": "Dest", "week": []int{1}, "links": []map[string]any{{"kind": "team", "id": "00000000-0000-4000-8000-000000000000"}}}, http.StatusUnprocessableEntity)

	// --- Audit: ogni salvataggio ha la versione prima e dopo.
	au := e.adm.do("GET", "/api/v1/audit?action=calendar.update&limit=50", nil, http.StatusOK)
	found := false
	for _, it := range items(au["items"]) {
		p := obj(obj(it)["payload"])
		if after := obj(p["after"]); after != nil && after["name"] == "Calendario aziendale" && p["before"] != nil && len(items(after["days"])) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit senza before e after completi: %v", au["items"])
	}

	// --- Eliminare un calendario: chi lo usava torna al predefinito.
	uff.do("DELETE", "/api/v1/calendars/"+six["id"].(string), nil, http.StatusNoContent)
	uff.do("DELETE", "/api/v1/calendars/"+six["id"].(string), nil, http.StatusNotFound)
	if week(sab, "2026-12-14")["capacity"].(float64) != 5*480 {
		t.Fatal("dopo l'eliminazione la persona torna al predefinito")
	}
	// Un'altra organizzazione non vede questi calendari.
	other := newRespEnv(t, viewers("x"))
	if n := len(items(other.as("x").do("GET", "/api/v1/calendars", nil, http.StatusOK)["items"])); n != 1 {
		t.Fatalf("calendari di un'altra organizzazione: %d", n)
	}
}

// Un'organizzazione nuova riceve il suo calendario predefinito dal provisioning.
func TestCalendarProvision(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("cal-"+time.Now().Format("150405.000000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Calendari", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{calendar.Provision}}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from work_calendars c join tenants t on t.id = c.tenant_id
		where t.slug = $1 and c.is_default and c.country = 'IT' and c.national and c.work_weekdays = '{1,2,3,4,5}'`, slug).Scan(&n); err != nil || n != 1 {
		t.Fatalf("calendario predefinito del nuovo tenant: %d %v", n, err)
	}
}
