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
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Editor dei ruoli nella scheda (verifica di usabilità, N1, G14): chi può cambiare quale ruolo,
// sostituzione e rimozione, il PM tramite SetManager, le richieste riservate, il progetto creato
// dalla richiesta con il PM scelto e «Prendi in carico» che assegna anche il Responsabile.
type ruoliEnv struct {
	t     *testing.T
	ten   tenant.Created
	slug  string
	srv   *httptest.Server
	users map[string]*user
}

// extra: altri moduli da attivare (con i loro ruoli), per esempio rischi e conformità.
func newRuoliEnv(t *testing.T, prefix string, extra ...tenant.Provisioner) *ruoliEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	prov := append([]tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}, extra...)
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ruoli", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	people := map[string]tenant.MemberInput{
		"sponsor": {Roles: []string{"viewer"}},
		"dm":      {Roles: []string{"viewer"}, Groups: []string{"Demand management"}},
		"pmo":     {Roles: []string{"viewer"}, Groups: []string{"PMO"}},
		"pm":      {Roles: []string{"viewer"}},
		"altro":   {Roles: []string{"viewer"}},
		"editor":  {Roles: []string{"editor"}},
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &ruoliEnv{t: t, ten: ten, slug: slug, srv: srv, users: map[string]*user{}}
	for _, n := range []string{"admin", "sponsor", "dm", "pmo", "pm", "altro", "editor"} {
		e.users[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	return e
}

// holders restituisce i titolari del ruolo nel modello dell'editor (id della persona o del gruppo).
func holders(roles map[string]any, role string) []string {
	out := []string{}
	for _, r := range roles["roles"].([]any) {
		m := r.(map[string]any)
		if m["key"] != role {
			continue
		}
		for _, h := range m["holders"].([]any) {
			hm := h.(map[string]any)
			if id, _ := hm["member_id"].(string); id != "" {
				out = append(out, id)
			} else if id, _ := hm["group_id"].(string); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func slotOf(roles map[string]any, role string) map[string]any {
	for _, r := range roles["roles"].([]any) {
		if m := r.(map[string]any); m["key"] == role {
			return m
		}
	}
	return nil
}

func (e *ruoliEnv) auditCount(action, entityID string) int {
	e.t.Helper()
	var n int
	if err := needDB(e.t).Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2 and entity_id::text = $3`,
		e.ten.TenantID, action, entityID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestRuoliEditorRichiesta(t *testing.T) {
	e := newRuoliEnv(t, "ruo")
	u := e.users
	br := u["admin"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale fornitori", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	base := "/api/v1/elements/" + key
	// Con la motivazione, che serve quando qualcuno perde il ruolo (TestRuoliMotivazione).
	put := func(who, role string, body map[string]any, status int) map[string]any {
		body["reason"] = "prova"
		return u[who].do("PUT", base+"/stakeholders/"+role, body, status)
	}
	del := func(who, role, member string, status int) map[string]any {
		return u[who].do("DELETE", base+"/stakeholders/"+role+"?member_id="+member+"&reason=prova", nil, status)
	}

	// Chi non ha ruoli né element.write vede i ruoli ma non li cambia.
	r := u["altro"].do("GET", base+"/roles", nil, http.StatusOK)
	if r["can_edit"] != false || slotOf(r, "sponsor") == nil || slotOf(r, "business_owner") == nil {
		t.Fatalf("modello per chi non può: %v", r)
	}
	put("altro", "business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusForbidden)

	// Il demand manager (tramite il gruppo) cambia i ruoli della richiesta, sponsor compreso.
	if r := u["dm"].do("GET", base+"/roles", nil, http.StatusOK); r["can_edit"] != true || slotOf(r, "sponsor")["can_edit"] != true {
		t.Fatalf("il demand manager deve poter cambiare i ruoli: %v", r)
	}
	r = put("dm", "business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	if h := holders(r, "business_owner"); len(h) != 1 || h[0] != u["altro"].member {
		t.Fatalf("referente di business: %v", h)
	}
	// Sostituzione: lo sponsor è un ruolo a titolare unico.
	r = put("dm", "sponsor", map[string]any{"member_id": u["editor"].member}, http.StatusOK)
	if h := holders(r, "sponsor"); len(h) != 1 || h[0] != u["editor"].member {
		t.Fatalf("sponsor sostituito: %v", h)
	}
	// Lo sponsor non cambia sé stesso, neanche con element.write; il resto sì.
	if s := slotOf(u["editor"].do("GET", base+"/roles", nil, http.StatusOK), "sponsor"); s["can_edit"] != false {
		t.Fatalf("lo sponsor non deve poter cambiare lo sponsor: %v", s)
	}
	put("editor", "sponsor", map[string]any{"member_id": u["sponsor"].member}, http.StatusForbidden)
	put("editor", "business_owner", map[string]any{"member_id": u["pm"].member}, http.StatusOK)
	// Il PMO (tramite il gruppo) rimette lo sponsor.
	put("pmo", "sponsor", map[string]any{"member_id": u["sponsor"].member}, http.StatusOK)
	// Lo sponsor (sola lettura) non tocca i ruoli della richiesta.
	put("sponsor", "business_owner", map[string]any{"member_id": u["sponsor"].member}, http.StatusForbidden)

	// Ruoli con più titolari: persona e gruppo insieme, poi la rimozione di uno solo.
	var grp string
	if err := needDB(t).Owner.QueryRow(context.Background(), `select id::text from groups where tenant_id = $1 and name = 'PMO'`, e.ten.TenantID).Scan(&grp); err != nil {
		t.Fatal(err)
	}
	put("dm", "architect", map[string]any{"member_id": u["pm"].member}, http.StatusOK)
	r = put("dm", "architect", map[string]any{"group_id": grp}, http.StatusOK)
	if h := holders(r, "architect"); len(h) != 2 {
		t.Fatalf("architetti (persona e gruppo): %v", h)
	}
	r = del("dm", "architect", u["pm"].member, http.StatusOK)
	if h := holders(r, "architect"); len(h) != 1 || h[0] != grp {
		t.Fatalf("dopo la rimozione: %v", h)
	}
	del("dm", "architect", u["pm"].member, http.StatusNotFound)
	del("altro", "architect", u["pm"].member, http.StatusForbidden)
	put("dm", "architect", map[string]any{}, http.StatusUnprocessableEntity)
	put("dm", "ruolo_inventato", map[string]any{"member_id": u["pm"].member}, http.StatusUnprocessableEntity)

	if e.auditCount("element.stakeholder.set", id) < 5 || e.auditCount("element.stakeholder.remove", id) != 1 {
		t.Fatalf("audit: set %d, remove %d", e.auditCount("element.stakeholder.set", id), e.auditCount("element.stakeholder.remove", id))
	}

	// G14: «Prendi in carico» (Inviata → Triage) assegna anche il Responsabile a chi lo fa.
	u["admin"].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	u["dm"].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	el := u["admin"].do("GET", base, nil, http.StatusOK)["element"].(map[string]any)
	if el["state"] != "Triage" || el["assignee_id"] != u["dm"].member {
		t.Fatalf("presa in carico: fase %v, responsabile %v", el["state"], el["assignee_id"])
	}
}

func TestRuoliEditorRiservata(t *testing.T) {
	e := newRuoliEnv(t, "ruor")
	u := e.users
	br := u["admin"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Acquisizione riservata", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	base := "/api/v1/elements/" + key
	u["admin"].do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{u["pm"].member}}, http.StatusOK)
	// Chi non la vede non la trova, neanche nell'editor.
	u["altro"].do("GET", base+"/roles", nil, http.StatusNotFound)
	u["altro"].do("PUT", base+"/stakeholders/business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusNotFound)
	// Un ruolo non apre la richiesta a chi non la vede: prima «Chi la vede».
	r := u["admin"].do("PUT", base+"/stakeholders/business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholder_confidential" {
		t.Fatalf("errore sulla riservata: %v", r)
	}
	u["altro"].do("GET", base, nil, http.StatusNotFound)
	if r := u["admin"].do("GET", base+"/roles", nil, http.StatusOK); r["confidential"] != true {
		t.Fatalf("il modello deve dire che è riservata: %v", r)
	}
	// Chi è nell'elenco può avere il ruolo.
	r = u["admin"].do("PUT", base+"/stakeholders/business_owner", map[string]any{"member_id": u["pm"].member}, http.StatusOK)
	if h := holders(r, "business_owner"); len(h) != 1 || h[0] != u["pm"].member {
		t.Fatalf("referente sulla riservata: %v", h)
	}
}

func TestRuoliEditorProgetto(t *testing.T) {
	e := newRuoliEnv(t, "ruop")
	u := e.users
	pr := u["admin"].do("POST", "/api/v1/projects", map[string]any{"title": "Migrazione del data center"}, http.StatusCreated)
	key, id := pr["key"].(string), pr["id"].(string)
	base := "/api/v1/elements/" + key
	r := u["admin"].do("GET", base+"/roles", nil, http.StatusOK)
	pmSlot := slotOf(r, "project_manager")
	if pmSlot == nil || pmSlot["required"] != true || pmSlot["person_only"] != true || slotOf(r, "business_owner")["required"] != true {
		t.Fatalf("ruoli obbligatori del progetto: %v", r)
	}
	if h := holders(r, "project_manager"); len(h) != 1 || h[0] != e.ten.AdminMemberID {
		t.Fatalf("PM iniziale (chi crea): %v", h)
	}
	// Chi non pianifica il progetto non cambia il PM.
	u["pm"].do("PUT", base+"/stakeholders/project_manager", map[string]any{"member_id": u["pm"].member}, http.StatusForbidden)
	// Il PM passa da projects.SetManager: audit «projects.manager»; la voce dell'editor c'è solo per la
	// motivazione della sostituzione (chi aveva il ruolo lo perde).
	u["admin"].do("PUT", base+"/stakeholders/project_manager", map[string]any{"member_id": u["pm"].member}, http.StatusUnprocessableEntity)
	r = u["admin"].do("PUT", base+"/stakeholders/project_manager", map[string]any{"member_id": u["pm"].member, "reason": "passa al PMO"}, http.StatusOK)
	if h := holders(r, "project_manager"); len(h) != 1 || h[0] != u["pm"].member {
		t.Fatalf("PM cambiato: %v", h)
	}
	if e.auditCount("projects.manager", id) != 1 || e.auditCount("element.stakeholder.set", id) != 1 {
		t.Fatalf("audit del PM: manager %d, set %d", e.auditCount("projects.manager", id), e.auditCount("element.stakeholder.set", id))
	}
	// Il PM è una persona, non un gruppo.
	var grp string
	if err := needDB(t).Owner.QueryRow(context.Background(), `select id::text from groups where tenant_id = $1 and name = 'PMO'`, e.ten.TenantID).Scan(&grp); err != nil {
		t.Fatal(err)
	}
	u["admin"].do("PUT", base+"/stakeholders/project_manager", map[string]any{"group_id": grp}, http.StatusUnprocessableEntity)
	// Il nuovo PM pianifica: assegna il PMO e il referente, ma non lo sponsor.
	u["pm"].do("PUT", base+"/stakeholders/pmo", map[string]any{"member_id": u["pmo"].member}, http.StatusOK)
	u["pm"].do("PUT", base+"/stakeholders/business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	u["pm"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["sponsor"].member}, http.StatusForbidden)
	// Il PMO del progetto assegna lo sponsor; ora non manca più nessun ruolo obbligatorio.
	u["pmo"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["sponsor"].member}, http.StatusOK)
	ov := u["pm"].do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)
	if m := ov["numbers"].(map[string]any)["missing_roles"].([]any); len(m) != 0 {
		t.Fatalf("ruoli ancora mancanti: %v", m)
	}
	// Togliere il referente lo fa tornare tra i mancanti.
	u["pm"].do("DELETE", base+"/stakeholders/business_owner?member_id="+u["altro"].member, nil, http.StatusUnprocessableEntity)
	u["pm"].do("DELETE", base+"/stakeholders/business_owner?member_id="+u["altro"].member, map[string]any{"reason": "lascia l'azienda"}, http.StatusOK)
	ov = u["pm"].do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)
	if m := ov["numbers"].(map[string]any)["missing_roles"].([]any); len(m) != 1 || m[0].(map[string]any)["key"] != "business_owner" {
		t.Fatalf("referente tolto: %v", m)
	}
}

func TestRuoliProgettoDaRichiesta(t *testing.T) {
	e := newRuoliEnv(t, "ruoc")
	u := e.users
	admin := u["admin"]
	// La nascita automatica è spenta: il progetto si crea con «Crea il progetto».
	admin.do("PUT", "/api/v1/projects/settings", map[string]any{"auto_from_request": false}, http.StatusOK)
	approve := func(title string, extra map[string]any) string {
		body := map[string]any{"title": title, "sponsor_id": u["sponsor"].member, "estimate_high_cents": 500000}
		for k, v := range extra {
			body[k] = v
		}
		br := admin.do("POST", "/api/v1/demand/requests", body, http.StatusCreated)
		budgetApprovato(t, br["id"].(string)) // il processo di partenza chiede il budget approvato prima dell'approvazione
		for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
			admin.do("POST", "/api/v1/elements/"+br["id"].(string)+"/transitions", map[string]any{"to": to}, http.StatusOK)
		}
		inbox := u["sponsor"].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)
		for _, it := range inbox {
			m := it.(map[string]any)
			if m["key"] == br["key"] || m["element_key"] == br["key"] || len(inbox) == 1 {
				u["sponsor"].do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
				break
			}
		}
		key := br["key"].(string)
		if got := admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK); got["project"] != nil || got["approved"] != true {
			t.Fatalf("richiesta approvata senza progetto attesa: %v", got)
		}
		return key
	}

	// PM e referente scelti nel modulo.
	k1 := approve("Firma digitale", nil)
	res := admin.do("POST", "/api/v1/demand/requests/"+k1+"/project", map[string]any{"manager_id": u["pm"].member, "business_owner_id": u["altro"].member}, http.StatusOK)
	p1 := res["project"].(map[string]any)
	if res["created"] != true {
		t.Fatalf("progetto non creato: %v", res)
	}
	r := admin.do("GET", "/api/v1/elements/"+p1["key"].(string)+"/roles", nil, http.StatusOK)
	if h := holders(r, "project_manager"); len(h) != 1 || h[0] != u["pm"].member {
		t.Fatalf("PM scelto: %v", h)
	}
	if h := holders(r, "business_owner"); len(h) != 1 || h[0] != u["altro"].member {
		t.Fatalf("referente scelto: %v", h)
	}
	if h := holders(r, "sponsor"); len(h) != 1 || h[0] != u["sponsor"].member {
		t.Fatalf("sponsor ereditato: %v", h)
	}
	if e.auditCount("projects.manager", p1["id"].(string)) != 1 {
		t.Fatal("il PM scelto deve passare da SetManager")
	}

	// Senza scelte: PM chi crea; il referente si eredita dalla richiesta e non si sovrascrive.
	k2 := approve("Conservazione sostitutiva", map[string]any{"business_owner_id": u["editor"].member})
	res = admin.do("POST", "/api/v1/demand/requests/"+k2+"/project", map[string]any{"business_owner_id": u["altro"].member}, http.StatusOK)
	r = admin.do("GET", "/api/v1/elements/"+res["project"].(map[string]any)["key"].(string)+"/roles", nil, http.StatusOK)
	if h := holders(r, "project_manager"); len(h) != 1 || h[0] != e.ten.AdminMemberID {
		t.Fatalf("PM predefinito: %v", h)
	}
	if h := holders(r, "business_owner"); len(h) != 1 || h[0] != u["editor"].member {
		t.Fatalf("referente ereditato: %v", h)
	}
	// Una seconda chiamata restituisce lo stesso progetto e non tocca i ruoli.
	again := admin.do("POST", "/api/v1/demand/requests/"+k2+"/project", map[string]any{"manager_id": u["pm"].member}, http.StatusOK)
	if again["created"] != false {
		t.Fatalf("seconda creazione: %v", again)
	}
}

// Un tipo che non prevede ruoli: quelli di sistema (la story ha l'assegnatario) non ne offrono, quelli
// creati dall'organizzazione offrono tutti gli altri, anche dopo averne assegnato uno. Prima il menu non si
// apriva mai, nemmeno a chi amministra.
func TestRuoliEditorTipoSenzaRuoli(t *testing.T) {
	e := newRuoliEnv(t, "ruot")
	admin := e.users["admin"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	st := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Senza ruoli"}, http.StatusCreated)
	base := "/api/v1/elements/" + st["key"].(string)
	if r := admin.do("GET", base+"/roles", nil, http.StatusOK); r["can_edit"] != false || len(r["others"].([]any)) != 0 {
		t.Fatalf("tipo di sistema senza ruoli: %v", r)
	}
	if _, err := needDB(t).Owner.Exec(context.Background(), `update element_types set is_system = false where tenant_id = $1 and key = 'story'`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	r := admin.do("GET", base+"/roles", nil, http.StatusOK)
	n := len(r["others"].([]any))
	if r["can_edit"] != true || n == 0 {
		t.Fatalf("tipo dell'organizzazione senza ruoli: %v", r)
	}
	admin.do("PUT", base+"/stakeholders/team_lead", map[string]any{"member_id": e.users["altro"].member}, http.StatusOK)
	r = admin.do("GET", base+"/roles", nil, http.StatusOK)
	if len(holders(r, "team_lead")) != 1 || len(r["others"].([]any)) != n-1 {
		t.Fatalf("dopo il primo ruolo se ne aggiunge un altro: %v", r)
	}
	if len(e.users["sponsor"].do("GET", base+"/roles", nil, http.StatusOK)["others"].([]any)) != 0 {
		t.Fatal("chi legge soltanto non vede ruoli da assegnare")
	}
}
