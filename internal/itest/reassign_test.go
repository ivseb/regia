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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Riassegnare un passo di approvazione fermo: lo sponsor non risponde, chi amministra i processi
// sposta il passo su una persona precisa con una motivazione. Il passo passa dalla casella dello
// sponsor a quella della persona nuova, che decide e fa avanzare la richiesta; storia e audit
// registrano la riassegnazione. Chi amministra solo la finanza non tocca uno stage-gate, chi non
// amministra non vede il pulsante, la motivazione è obbligatoria e un passo deciso non si sposta.
func TestRiassegnaPassoFermo(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ria-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Riassegna", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":   {MemberType: "requester", Roles: []string{"requester"}},
		"dm":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"spo":   {Roles: []string{"viewer"}},
		"nuova": {Roles: []string{"viewer"}},
		"pa":    {Roles: []string{"process_admin"}},
		"fin":   {Roles: []string{"editor", "finance"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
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
	as := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	req, man, spo, nuova, pa, fin := as("req"), as("dm"), as("spo"), as("nuova"), as("pa"), as("fin")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Una richiesta da 30 k€: basta lo sponsor, che non risponde.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Sponsor uscito", "sponsor_id": spo.member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	for _, to := range []string{"Triage", "Valutazione"} {
		man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	man.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 3_000_000}, http.StatusNoContent)
	budgetApprovato(t, id) // si chiede l'approvazione con il budget approvato (N2)
	for _, to := range []string{"Prioritizzazione", "Approvazione"} {
		man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	step := func(u *user) map[string]any {
		reqs := list(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"])
		if len(reqs) != 1 || len(list(obj(reqs[0])["steps"])) != 1 {
			t.Fatalf("approvazioni attese: una richiesta con un passo, trovate %v", reqs)
		}
		return obj(list(obj(reqs[0])["steps"])[0])
	}
	inbox := func(u *user) int {
		return len(list(u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]))
	}
	st := step(pa)
	stepID := st["id"].(string)
	if st["can_reassign"] != true || st["reassigned_from"] != nil {
		t.Fatalf("chi amministra i processi deve poter riassegnare il passo aperto: %v", st)
	}
	if inbox(spo) != 1 || inbox(nuova) != 0 {
		t.Fatalf("prima: casella dello sponsor %d, della persona nuova %d", inbox(spo), inbox(nuova))
	}

	// Chi non amministra l'iter non vede il pulsante e non riassegna; la finanza non tocca uno stage-gate.
	for _, u := range []*user{man, spo, fin} {
		if step(u)["can_reassign"] != false {
			t.Fatalf("%s non amministra l'iter e non deve vedere can_reassign", u.member)
		}
	}
	path := "/api/v1/approvals/steps/" + stepID + "/reassign"
	body := map[string]any{"member_id": nuova.member, "reason": "Lo sponsor ha lasciato l'azienda"}
	for _, u := range []*user{man, spo, fin} {
		u.do("POST", path, body, http.StatusForbidden)
	}

	// Motivazione obbligatoria, persona valida e diversa da quella che ha già il passo.
	code := func(b map[string]any, want string) {
		t.Helper()
		if e := pa.do("POST", path, b, http.StatusUnprocessableEntity); e["code"] != want {
			t.Fatalf("%v: code %v, atteso %s", b, e["code"], want)
		}
	}
	code(map[string]any{"member_id": nuova.member, "reason": "  "}, "validation.approval.reassign_reason")
	code(map[string]any{"member_id": "", "reason": "x"}, "validation.approval.reassign_member")
	code(map[string]any{"member_id": req.member, "reason": "x"}, "validation.approval.reassign_member") // solo portale
	code(map[string]any{"member_id": spo.member, "reason": "x"}, "validation.approval.reassign_same")
	pa.do("POST", "/api/v1/approvals/steps/00000000-0000-0000-0000-000000000000/reassign", body, http.StatusNotFound)

	// La riassegnazione: il passo esce dalla casella dello sponsor ed entra in quella della persona nuova.
	pa.do("POST", path, body, http.StatusNoContent)
	if inbox(spo) != 0 || inbox(nuova) != 1 {
		t.Fatalf("dopo: casella dello sponsor %d (attesa 0), della persona nuova %d (attesa 1)", inbox(spo), inbox(nuova))
	}
	st = step(pa)
	if st["approver"] != "nuova" || st["reassigned_by"] != "pa" || st["reassign_reason"] != body["reason"] || st["reassigned_at"] == nil {
		t.Fatalf("passo riassegnato: %v", st)
	}
	if from, _ := st["reassigned_from"].(string); !strings.Contains(from, "Sponsor") || !strings.Contains(from, "spo") {
		t.Fatalf("da chi: %q (atteso il ruolo con il nome dello sponsor)", from)
	}
	if step(nuova)["can_decide"] != true || step(spo)["can_decide"] != false {
		t.Fatal("decide la persona nuova, non più lo sponsor")
	}
	spo.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	var notified bool
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from notifications n join members m on m.id = n.member_id
		where n.element_id = $1 and n.kind = 'approval' and m.display_name = 'nuova' and (n.payload->>'reassigned')::boolean)`, id).Scan(&notified); err != nil || !notified {
		t.Fatalf("la persona nuova non ha ricevuto l'avviso (%v)", err)
	}

	// La persona nuova decide e la richiesta avanza.
	nuova.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "approved", "comment": "Subentro allo sponsor"}, http.StatusNoContent)
	if s := state(t, man, key); s != "Pianificazione" {
		t.Fatalf("dopo l'approvazione della persona nuova la richiesta è in %q", s)
	}
	if st := step(pa); st["can_reassign"] != false || st["decision"] != "approved" {
		t.Fatalf("passo deciso: %v", st)
	}
	code(map[string]any{"member_id": spo.member, "reason": "ripensamento"}, "validation.approval.reassign_closed")

	// Storia e audit.
	var history, audited bool
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from activities where element_id = $1 and kind = 'approval' and field_key = 'reassigned'
		and added->>'to' = 'nuova' and added->>'from' like 'Sponsor%' and added->>'reason' = $2)`, id, body["reason"]).Scan(&history); err != nil || !history {
		t.Fatalf("la storia non registra la riassegnazione (%v)", err)
	}
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from audit_log where action = 'approval.step.reassign' and entity_id = $1
		and payload->>'reason' = $2 and payload->'before'->>'role_key' = 'sponsor' and payload->'after'->>'member_id' = $3)`,
		stepID, body["reason"], nuova.member).Scan(&audited); err != nil || !audited {
		t.Fatalf("manca l'audit approval.step.reassign con prima e dopo (%v)", err)
	}
	if n := len(list(pa.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"])); n == 0 {
		t.Fatal("storia vuota")
	}
}
