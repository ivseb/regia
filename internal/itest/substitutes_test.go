//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Sostituti per assenza (docs/development/substitutes.md): il sostituto decide i passi di chi si assenta
// solo nel periodo. Prima dell'inizio e dopo la fine il passo non è nella sua casella e la decisione
// è negata; nel periodo la casella dice chi sostituisce e l'audit ha on_behalf_of. Più le regole di
// nomina (niente deleghe a se stessi, sovrapposizioni, catene e cicli), i permessi, l'avviso al
// sostituto e la revoca.
func TestSubstitutesForAbsence(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sost-"+time.Now().Format("150405.000"), ".", "")
	created, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Sostituti", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, name := range []string{"anna", "bruno", "carla"} {
		id, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name,
			Password: testPassword, Roles: []string{"viewer"}})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	in := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, anna, bruno, carla := in("admin"), in("anna"), in("bruno"), in("carla")
	run := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, created.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Due richieste ferme in «Approvazione», con Anna sponsor: il passo è suo.
	sysAdmin := engine.Actor{MemberID: created.AdminMemberID, Permissions: []string{"*"}}
	var reqs []string
	run(func(tx pgx.Tx) error {
		for _, title := range []string{"Prima richiesta", "Seconda richiesta"} {
			high := int64(1_000_000)
			el, err := dm.Create(ctx, tx, sysAdmin, demand.NewRequest{Title: title, SponsorID: ids["anna"], Data: demand.Data{EstimateHighCents: &high}})
			if err != nil {
				return err
			}
			if err := insertApprovedBudget(ctx, tx, el.ID); err != nil { // con il budget approvato
				return err
			}
			for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
				if _, err := eng.Transition(ctx, tx, sysAdmin, el.ID, to, "", engine.TransitionOpts{}); err != nil {
					return err
				}
			}
			reqs = append(reqs, el.ID)
		}
		return nil
	})
	inbox := func(u *user) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range list(u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
			out[obj(it)["element_id"].(string)] = obj(it)
		}
		return out
	}
	stepOf := func(el string) string {
		it, ok := inbox(anna)[el]
		if !ok {
			t.Fatalf("il passo di %s non è nella casella di Anna", el)
		}
		return it["step_id"].(string)
	}
	step1, step2 := stepOf(reqs[0]), stepOf(reqs[1])
	code := func(e map[string]any) string { s, _ := e["code"].(string); return s }
	nomina := func(to string, from, until int) map[string]any {
		return map[string]any{"to_member_id": ids[to], "scope": "approvals", "from": day(from), "to": day(until), "note": "ferie"}
	}

	// Regole di nomina.
	if e := anna.do("POST", "/api/v1/me/delegations", nomina("anna", 1, 3), http.StatusUnprocessableEntity); code(e) != "validation.delegation.self" {
		t.Fatalf("auto-delega: %v", e)
	}
	if e := anna.do("POST", "/api/v1/me/delegations", nomina("bruno", -5, -1), http.StatusUnprocessableEntity); code(e) != "validation.delegation.past" {
		t.Fatalf("periodo passato: %v", e)
	}
	if e := anna.do("POST", "/api/v1/me/delegations", nomina("bruno", 3, 1), http.StatusUnprocessableEntity); code(e) != "validation.delegation.dates" {
		t.Fatalf("fine prima dell'inizio: %v", e)
	}
	if e := anna.do("POST", "/api/v1/me/delegations", nomina("bruno", 1, 400), http.StatusUnprocessableEntity); code(e) != "validation.delegation.too_long" {
		t.Fatalf("più di un anno: %v", e)
	}

	// Permessi: Carla non nomina il sostituto di Anna; chi amministra sì (sostituzione futura).
	carla.do("POST", "/api/v1/members/"+ids["anna"]+"/delegations", nomina("bruno", 2, 6), http.StatusForbidden)
	carla.do("GET", "/api/v1/members/"+ids["anna"]+"/delegations", nil, http.StatusForbidden)
	fut := admin.do("POST", "/api/v1/members/"+ids["anna"]+"/delegations", nomina("bruno", 2, 6), http.StatusCreated)
	futID := obj(fut["delegation"])["id"].(string)
	if s := obj(fut["delegation"])["status"]; s != "future" || obj(fut["delegation"])["created_by"] == nil {
		t.Fatalf("sostituzione futura: %v", fut)
	}

	// Avviso al sostituto.
	var named bool
	for _, n := range list(bruno.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		p := obj(obj(n)["payload"])
		if obj(n)["kind"] == "delegation" && p["event"] == "named_by" && p["member"] == "anna" && p["from"] == day(2) && p["to"] == day(6) {
			named = true
		}
	}
	if !named {
		t.Fatal("Bruno non ha ricevuto l'avviso della nomina")
	}

	// Sovrapposizione, catena e ciclo nello stesso periodo.
	if e := anna.do("POST", "/api/v1/me/delegations", nomina("carla", 5, 8), http.StatusUnprocessableEntity); code(e) != "validation.delegation.overlap" {
		t.Fatalf("sovrapposizione: %v", e)
	}
	if e := carla.do("POST", "/api/v1/me/delegations", nomina("anna", 4, 4), http.StatusUnprocessableEntity); code(e) != "validation.delegation.chain" || obj(e["params"])["substitute"] != "bruno" {
		t.Fatalf("catena: %v", e)
	}
	if e := bruno.do("POST", "/api/v1/me/delegations", nomina("anna", 6, 9), http.StatusUnprocessableEntity); code(e) != "validation.delegation.cycle" {
		t.Fatalf("ciclo: %v", e)
	}
	// Bruno si assenta mentre sostituisce Anna: accettato, con l'avviso.
	warn := bruno.do("POST", "/api/v1/me/delegations", nomina("carla", 5, 7), http.StatusCreated)
	if w := list(warn["warnings"]); len(w) != 1 || obj(w[0])["code"] != "absent_is_substitute" || obj(obj(w[0])["params"])["name"] != "anna" {
		t.Fatalf("avviso della catena: %v", warn)
	}
	bruno.do("DELETE", "/api/v1/me/delegations/"+obj(warn["delegation"])["id"].(string), nil, http.StatusNoContent)

	// Prima dell'inizio: niente casella, niente decisione.
	if _, ok := inbox(bruno)[reqs[0]]; ok {
		t.Fatal("con una sostituzione futura il passo non deve essere nella casella del sostituto")
	}
	bruno.do("POST", "/api/v1/approvals/steps/"+step1+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)

	// Revoca di una futura: si cancella, e Bruno lo sa. Le liste di Anna e Bruno sono vuote.
	anna.do("DELETE", "/api/v1/me/delegations/"+futID, nil, http.StatusNoContent)
	if l := anna.do("GET", "/api/v1/me/delegations", nil, http.StatusOK); len(list(l["absences"])) != 0 {
		t.Fatalf("dopo la revoca di una futura: %v", l)
	}
	var revoked bool
	for _, n := range list(bruno.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if obj(n)["kind"] == "delegation" && obj(obj(n)["payload"])["event"] == "revoked" {
			revoked = true
		}
	}
	if !revoked {
		t.Fatal("Bruno non ha ricevuto l'avviso della revoca")
	}

	// La diagnosi segue l'incarico effettivo, senza mantenere una delega scaduta.
	checkSign := func(u *user, allowed bool, reason string) {
		t.Helper()
		x := admin.do("GET", "/api/v1/admin/object-access/"+reqs[1]+"?member_id="+u.member, nil, http.StatusOK)
		sign := obj(obj(list(x["items"])[0])["sign"])
		if sign["allowed"] != allowed || sign["reason"] != reason || reason == "delegation" && sign["detail"] != "anna" {
			t.Fatalf("diagnosi firma di %s: %v", u.member, sign)
		}
	}
	checkSign(anna, true, "assigned")
	checkSign(bruno, false, "notYourTurn")
	// Nel periodo: da oggi. La casella dice chi sostituisce, la scheda pure, e Bruno decide.
	cur := anna.do("POST", "/api/v1/me/delegations", nomina("bruno", 0, 2), http.StatusCreated)
	curID := obj(cur["delegation"])["id"].(string)
	checkSign(bruno, true, "delegation")
	if obj(cur["delegation"])["status"] != "active" {
		t.Fatalf("sostituzione da oggi: %v", cur)
	}
	if l := bruno.do("GET", "/api/v1/me/delegations", nil, http.StatusOK); len(list(l["substituting"])) != 1 {
		t.Fatalf("Bruno sostituisce Anna: %v", l)
	}
	it, ok := inbox(bruno)[reqs[0]]
	if !ok || it["on_behalf_of"] != "anna" {
		t.Fatalf("casella del sostituto nel periodo: %v", it)
	}
	if it := inbox(anna)[reqs[0]]; it["on_behalf_of"] != nil {
		t.Fatalf("per Anna il passo è suo: %v", it)
	}
	var onBehalf any
	for _, rq := range list(bruno.do("GET", "/api/v1/elements/"+reqs[0], nil, http.StatusOK)["approvals"]) {
		for _, st := range list(obj(rq)["steps"]) {
			if obj(st)["id"] == step1 {
				onBehalf = obj(st)["on_behalf_of"]
			}
		}
	}
	if onBehalf != "anna" {
		t.Fatalf("passo nella scheda: on_behalf_of = %v", onBehalf)
	}
	bruno.do("POST", "/api/v1/approvals/steps/"+step1+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	var auditFor string
	if err := d.Owner.QueryRow(ctx, `select coalesce(payload->>'on_behalf_of', '') from audit_log
		where tenant_id = $1 and action = 'approval.decision' and entity_id = $2`, created.TenantID, step1).Scan(&auditFor); err != nil {
		t.Fatal(err)
	}
	if auditFor != ids["anna"] {
		t.Fatalf("audit della decisione: on_behalf_of = %q", auditFor)
	}
	var creates, revokes int
	if err := d.Owner.QueryRow(ctx, `select count(*) filter (where action = 'delegation.create'), count(*) filter (where action = 'delegation.revoke')
		from audit_log where tenant_id = $1`, created.TenantID).Scan(&creates, &revokes); err != nil {
		t.Fatal(err)
	}
	if creates != 3 || revokes != 2 {
		t.Fatalf("audit delle sostituzioni: %d nomine, %d revoche", creates, revokes)
	}

	// Dopo la fine (date scritte nel database: l'API rifiuta il passato): niente casella, niente decisione.
	run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update delegations set valid_from = now() - interval '5 days', valid_to = now() - interval '1 day' where id = $1`, curID)
		return err
	})
	checkSign(bruno, false, "notYourTurn")
	if _, ok := inbox(bruno)[reqs[1]]; ok {
		t.Fatal("a sostituzione finita il passo non deve essere nella casella del sostituto")
	}
	bruno.do("POST", "/api/v1/approvals/steps/"+step2+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	if e := anna.do("DELETE", "/api/v1/me/delegations/"+curID, nil, http.StatusUnprocessableEntity); code(e) != "validation.delegation.ended" {
		t.Fatalf("revoca di una finita: %v", e)
	}

	// Revoca di una in corso: si chiude adesso e resta nell'elenco come finita.
	again := anna.do("POST", "/api/v1/me/delegations", nomina("carla", 0, 1), http.StatusCreated)
	againID := obj(again["delegation"])["id"].(string)
	if _, ok := inbox(carla)[reqs[1]]; !ok {
		t.Fatal("Carla, sostituta da oggi, deve vedere il passo")
	}
	checkSign(carla, true, "delegation")
	anna.do("DELETE", "/api/v1/members/"+ids["anna"]+"/delegations/"+againID, nil, http.StatusNoContent)
	checkSign(carla, false, "notYourTurn")
	checkSign(anna, true, "assigned")
	checkSign(carla, false, "notYourTurn")
	if _, ok := inbox(carla)[reqs[1]]; ok {
		t.Fatal("dopo la revoca Carla non deve più vedere il passo")
	}
	var status string
	for _, x := range list(anna.do("GET", "/api/v1/me/delegations", nil, http.StatusOK)["absences"]) {
		if obj(x)["id"] == againID {
			status, _ = obj(x)["status"].(string)
		}
	}
	if status != "past" {
		t.Fatalf("sostituzione revocata in corso: stato %q", status)
	}
	// Chi amministra vede quelle degli altri; Carla le sue, Bruno non revoca quelle di Anna.
	if l := admin.do("GET", "/api/v1/members/"+ids["anna"]+"/delegations", nil, http.StatusOK); len(list(l["absences"])) != 2 {
		t.Fatalf("elenco di Anna per chi amministra: %v", l)
	}
	bruno.do("DELETE", "/api/v1/members/"+ids["anna"]+"/delegations/"+curID, nil, http.StatusForbidden)
}
