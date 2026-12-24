//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Il PM di un reparto lavora sulle story dei team del reparto e aiuta il collega con lo stesso
// incarico; il PM di un altro reparto non le vede, né dalla scheda né dalla ricerca né dalla board.
func TestUnitAssignmentCoversItsSubtreeOnly(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	unit := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := unit("Reparto pagamenti"), unit("Reparto sinistri")
	core, key := teamStory(t, e, "Core", payments, "Bonifico istantaneo")
	teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	pm := func(name, unitID string) *user {
		u := unitMember(t, e, name)
		exec(`insert into role_assignments (tenant_id, role_id, member_id, unit_id)
			select m.tenant_id, r.id, m.id, $2 from members m join roles r on r.tenant_id = m.tenant_id and r.key = 'editor'
			where m.id = $1`, u.member, unitID)
		return u
	}
	mario, anna, laura := pm("mario", payments), pm("anna", payments), pm("laura", claims)

	el := mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
	el = mario.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Bonifico istantaneo v2"}, http.StatusOK)
	anna.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Bonifico istantaneo v3"}, http.StatusOK)

	laura.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	laura.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"].(float64) + 1, "title": "Intrusione"}, http.StatusNotFound)
	if found := laura.doRaw("GET", "/api/v1/elements?q=bonifico", nil).body; strings.Contains(found, key) {
		t.Fatalf("la ricerca mostra una story di un altro reparto: %s", found)
	}
	if found := laura.doRaw("GET", "/api/v1/elements?q=perizia", nil).body; !strings.Contains(found, "Perizia online") {
		t.Fatalf("la ricerca non mostra le story del proprio reparto: %s", found)
	}
	if board := laura.doRaw("GET", "/api/v1/work/spaces/"+core+"/board", nil).body; strings.Contains(board, key) {
		t.Fatalf("la board di un altro reparto mostra le sue story: %s", board)
	}
	if board := mario.doRaw("GET", "/api/v1/work/spaces/"+core+"/board", nil).body; !strings.Contains(board, key) {
		t.Fatalf("la board del proprio team non mostra le sue story: %s", board)
	}
	// Il PM del reparto organizza il lavoro dei team del reparto: crea story e sprint; l'altro no.
	mario.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": "story", "title": "Bonifico ricorrente"}, http.StatusCreated)
	laura.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": "story", "title": "Intrusione"}, http.StatusForbidden)
	today := time.Now().Format(time.DateOnly)
	end := time.Now().AddDate(0, 0, 14).Format(time.DateOnly)
	mario.do("POST", "/api/v1/work/spaces/"+core+"/sprints", map[string]any{"title": "Sprint 1", "start": today, "end": end}, http.StatusCreated)
	laura.do("POST", "/api/v1/work/spaces/"+core+"/sprints", map[string]any{"title": "Sprint 2", "start": today, "end": end}, http.StatusForbidden)
	// Una richiesta di cui il reparto è responsabile la modifica chi scrive sul reparto, non l'altro.
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Pagamenti istantanei", "sponsor_id": e.admin.member}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+req+"/unit", map[string]any{"unit_id": payments, "reason": "Richiesta del reparto"}, http.StatusNoContent)
	mario.do("PATCH", "/api/v1/demand/requests/"+req, map[string]any{"estimate_low_cents": 1_000_000, "estimate_high_cents": 2_000_000}, http.StatusNoContent)
	laura.do("PATCH", "/api/v1/demand/requests/"+req, map[string]any{"estimate_low_cents": 1_000_000}, http.StatusNotFound)
}

// Il responsabile di un reparto dà a un collega un ruolo delegabile sul suo reparto, con motivo e
// registro; non sul reparto accanto, non un ruolo che non è delegabile, non a sé stesso. Chi
// amministra assegna ogni ruolo, mai quelli d'amministrazione su un'unità. La revoca vale subito.
func TestUnitManagerAssignsDelegableRoles(t *testing.T) {
	e := newTracEnv(t)
	unit := func(name string, manager string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "manager_id": manager}, http.StatusCreated)["id"].(string)
	}
	head, giulia := unitMember(t, e, "capo"), unitMember(t, e, "giulia")
	claims, payments := unit("Reparto sinistri", head.member), unit("Reparto pagamenti", "")
	_, key := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	roleID := func(key string) string {
		var id string
		if err := testDB.Owner.QueryRow(context.Background(), `select id::text from roles where tenant_id = $1 and key = $2`, e.tenantID, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	editor, finance, admin := roleID("editor"), roleID("finance"), roleID("tenant_admin")
	assign := func(u *user, unitID, role, member, reason string, want int) map[string]any {
		return u.do("POST", "/api/v1/org/units/"+unitID+"/assignments", map[string]any{"role_id": role, "member_id": member, "reason": reason}, want)
	}

	giulia.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	view := head.do("GET", "/api/v1/org/units/"+claims+"/assignments", nil, http.StatusOK)
	for _, r := range cList(view["roles"]) {
		if cObj(r)["delegable"] != true {
			t.Fatalf("il responsabile vede un ruolo non delegabile fra quelli da assegnare: %v", r)
		}
	}
	assign(head, claims, editor, giulia.member, "", http.StatusUnprocessableEntity)
	assign(head, claims, editor, head.member, "Mi aiuto da solo", http.StatusUnprocessableEntity)
	assign(head, payments, editor, giulia.member, "Aiuto ai pagamenti", http.StatusForbidden)
	assign(head, claims, finance, giulia.member, "Conti del reparto", http.StatusForbidden)
	id := assign(head, claims, editor, giulia.member, "Copre le ferie del PM", http.StatusCreated)["id"].(string)
	giulia.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	assign(e.admin, claims, admin, giulia.member, "Prova", http.StatusUnprocessableEntity)
	assign(e.admin, payments, finance, giulia.member, "Conti dei pagamenti", http.StatusCreated)

	var created, origin string
	if err := testDB.Owner.QueryRow(context.Background(), `select (select origin from role_assignments where id = $1),
		(select payload->>'reason' from audit_log where entity_id = $1::uuid and action = 'assignment.create')`, id).Scan(&origin, &created); err != nil {
		t.Fatal(err)
	}
	if origin != "manager" || created != "Copre le ferie del PM" {
		t.Fatalf("origine o registro dell'incarico: %q %q", origin, created)
	}
	mine := cList(giulia.do("GET", "/api/v1/members/"+giulia.member+"/assignments", nil, http.StatusOK)["items"])
	if len(mine) != 2 {
		t.Fatalf("la persona non vede i suoi due incarichi: %v", mine)
	}

	head.do("POST", "/api/v1/assignments/"+id+"/revoke", map[string]any{"reason": "Rientro del PM"}, http.StatusNoContent)
	giulia.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	head.do("POST", "/api/v1/assignments/"+id+"/revoke", map[string]any{"reason": "Di nuovo"}, http.StatusNotFound)
}

// Incarichi impliciti: chi sta in un team lavora sulle sue story (ruolo d'appartenenza
// «Collaboratore»), il responsabile del reparto su quelle di tutti i suoi team; chi sta solo nel
// reparto (nessun ruolo d'appartenenza) non le vede. Chi sostituisce per «tutto» il responsabile ha,
// per il periodo, anche gli incarichi dati di persona sul reparto.
func TestImplicitUnitRoles(t *testing.T) {
	e := newTracEnv(t)
	head, inTeam, inDept, other, sub := unitMember(t, e, "capo"), unitMember(t, e, "dev"), unitMember(t, e, "reparto"), unitMember(t, e, "altro"), unitMember(t, e, "vice")
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto sinistri", "kind": "department", "manager_id": head.member}, http.StatusCreated)["id"].(string)
	plain := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto pagamenti", "kind": "department"}, http.StatusCreated)["id"].(string)
	space, key := teamStory(t, e, "Liquidazioni", dept, "Perizia online")
	team := teamOf(t, e, space)
	e.admin.do("PUT", "/api/v1/org/units/"+team+"/members/"+inTeam.member, map[string]any{"role": "member"}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/org/units/"+dept+"/members/"+inDept.member, map[string]any{"role": "member"}, http.StatusOK)

	edit := func(u *user, title string, want int) {
		t.Helper()
		el := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
		u.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": title}, want)
	}
	edit(inTeam, "Perizia online (team)", http.StatusOK)
	edit(head, "Perizia online (responsabile)", http.StatusOK)
	inDept.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	other.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	// Il sostituto «tutto» di chi ha Editor sul reparto pagamenti lavora lì per il periodo; la guida
	// del reparto sinistri non passa (non è un incarico dato di persona).
	paySpace, payKey := teamStory(t, e, "Bonifici", plain, "Bonifico istantaneo")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id, unit_id)
		select tenant_id, id, $1, $2 from roles where tenant_id = $3 and key = 'editor'`, head.member, plain, e.tenantID); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format(time.DateOnly)
	head.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": sub.member, "scope": "all", "from": today, "to": time.Now().AddDate(0, 0, 7).Format(time.DateOnly)}, http.StatusCreated)
	sub.do("GET", "/api/v1/elements/"+payKey, nil, http.StatusOK)
	sub.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	// Il ruolo d'appartenenza del reparto e la visibilità si cambiano dalla scheda dell'unità.
	var contributor string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from roles where tenant_id = $1 and key = 'contributor'`, e.tenantID).Scan(&contributor); err != nil {
		t.Fatal(err)
	}
	u := e.admin.do("PATCH", "/api/v1/org/units/"+dept, map[string]any{"member_role_id": contributor}, http.StatusOK)
	if u["member_role_id"] != contributor || u["visibility"] != "summary" {
		t.Fatalf("ruolo d'appartenenza o visibilità dell'unità: %v", u)
	}
	inDept.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	e.admin.do("PATCH", "/api/v1/org/units/"+dept, map[string]any{"member_role_id": ""}, http.StatusOK)
	inDept.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	// La visibilità vale per l'unità: aprire il reparto non apre i suoi team.
	e.admin.do("PATCH", "/api/v1/org/units/"+plain, map[string]any{"visibility": "open"}, http.StatusOK)
	other.do("GET", "/api/v1/elements/"+payKey, nil, http.StatusNotFound)
	e.admin.do("PATCH", "/api/v1/org/units/"+teamOf(t, e, paySpace), map[string]any{"visibility": "open"}, http.StatusOK)
	other.do("GET", "/api/v1/elements/"+payKey, nil, http.StatusOK)
	email := "fornitore@" + e.slug + ".test"
	supplierID, err := tenant.AddMember(context.Background(), testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "fornitore", Password: testPassword, MemberType: "supplier"})
	if err != nil {
		t.Fatal(err)
	}
	supID := e.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Nordsoft"}, http.StatusCreated)["id"].(string)
	if _, err := testDB.Owner.Exec(context.Background(), "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", e.tenantID, supID, supplierID); err != nil {
		t.Fatal(err)
	}
	supplier := anonClient(t, e.url)
	supplier.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, http.StatusOK)
	setup := supplier.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	supplier.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
	supplier.do("GET", "/api/v1/elements/"+payKey, nil, http.StatusNotFound)
	e.admin.do("PATCH", "/api/v1/org/units/"+plain, map[string]any{"visibility": "ovunque"}, http.StatusUnprocessableEntity)
	var adminRole string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from roles where tenant_id = $1 and key = 'tenant_admin'`, e.tenantID).Scan(&adminRole); err != nil {
		t.Fatal(err)
	}
	e.admin.do("PATCH", "/api/v1/org/units/"+plain, map[string]any{"member_role_id": adminRole}, http.StatusUnprocessableEntity)
}

// Il perimetro in testata può essere un'unità: gli elenchi mostrano il lavoro della sua parte di albero,
// sotto-unità comprese, e non quello delle unità accanto. La scheda aperta dall'indirizzo resta leggibile:
// il perimetro restringe gli elenchi, non i permessi. La persona trova fra le scelte le unità di cui fa parte.
func TestUnitFocusNarrowsLists(t *testing.T) {
	e := newTracEnv(t)
	unit := func(name, parent string) string {
		body := map[string]any{"name": name, "kind": "department"}
		if parent != "" {
			body["parent_id"] = parent
		}
		return e.admin.do("POST", "/api/v1/org/units", body, http.StatusCreated)["id"].(string)
	}
	ops := unit("Direzione operazioni", "")
	claims, payments := unit("Reparto sinistri", ops), unit("Reparto pagamenti", "")
	_, inClaims := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	_, inPayments := teamStory(t, e, "Core", payments, "Bonifico istantaneo")
	search := func(u *user, focus string) string {
		return u.doRaw("GET", "/api/v1/elements?q=type:story&scope_id="+focus, nil).body
	}
	for focus, want := range map[string][2]bool{ops: {true, false}, claims: {true, false}, payments: {false, true}, "": {true, true}} {
		got := search(e.admin, focus)
		if strings.Contains(got, inClaims) != want[0] || strings.Contains(got, inPayments) != want[1] {
			t.Fatalf("perimetro %q: sinistri %v, pagamenti %v: %s", focus, strings.Contains(got, inClaims), strings.Contains(got, inPayments), got)
		}
	}
	e.admin.do("GET", "/api/v1/elements/"+inPayments+"?scope_id="+claims, nil, http.StatusOK)

	member := unitMember(t, e, "piera")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`,
		e.tenantID, claims, member.member); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, u := range cList(member.do("GET", "/api/v1/org/programs", nil, http.StatusOK)["units"]) {
		names = append(names, cObj(u)["name"].(string))
	}
	if strings.Join(names, ",") != "Reparto sinistri" {
		t.Fatalf("unità da scegliere come perimetro: %v", names)
	}
}

// Una persona del fornitore non riceve incarichi su un'unità: chi amministra se lo vede rifiutare, e se
// l'incarico arriva lo stesso (un import, una regola sbagliata) non ha effetto. Non entra nemmeno in un
// team dell'organizzazione: appartiene solo alla sua unità fornitore.
func TestExternalsCappedOnUnits(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	claims := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto sinistri", "kind": "department"}, http.StatusCreated)["id"].(string)
	space, key := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	email := "esterno@" + e.slug + ".test"
	external, err := tenant.AddMember(ctx, testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "esterno", Password: testPassword, MemberType: "supplier"})
	if err != nil {
		t.Fatal(err)
	}
	supID := e.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Nordsoft"}, http.StatusCreated)["id"].(string)
	if _, err := testDB.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", e.tenantID, supID, external); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", e.tenantID, teamOf(t, e, space), external); err == nil {
		t.Fatal("una persona del fornitore entra in un team dell'organizzazione")
	}
	var editor string
	if err := testDB.Owner.QueryRow(ctx, `select id::text from roles where tenant_id = $1 and key = 'editor'`, e.tenantID).Scan(&editor); err != nil {
		t.Fatal(err)
	}
	e.admin.do("POST", "/api/v1/org/units/"+claims+"/assignments", map[string]any{"role_id": editor, "member_id": external, "reason": "Aiuto"}, http.StatusUnprocessableEntity)

	tx, err := testDB.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // dopo il commit non fa nulla
	for _, q := range []string{"set local session_replication_role = replica",
		"insert into role_assignments (tenant_id, role_id, member_id, unit_id, origin) values ($1, $2, $3, $4, 'idp')"} {
		args := []any{}
		if strings.HasPrefix(q, "insert") {
			args = []any{e.tenantID, editor, external, claims}
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	supplier := anonClient(t, e.url)
	supplier.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, http.StatusOK)
	setup := supplier.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	supplier.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
	supplier.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	var granted int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from unit_grants($1)`, external).Scan(&granted); err != nil || granted != 0 {
		t.Fatalf("incarichi su unità della persona esterna: %d (%v)", granted, err)
	}
}

// Una parte di lavoro di Pagamenti è condivisa con il reparto Sinistri: chi lavora in un team di Sinistri la
// vede con quello che contiene, non vede le altre parti; collabora solo se il livello lo dice, e non decide
// lui le condivisioni. Tolta la condivisione torna invisibile. Spostata l'unità responsabile, il
// contenuto che la ereditava la segue.
func TestElementSharedWithUnit(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	dept := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := dept("Reparto pagamenti"), dept("Reparto sinistri")
	core, part := teamStory(t, e, "Core", payments, "Altra parte")
	liqSpace, _ := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	item := func(typ, title, parent string) string {
		return e.admin.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": typ, "title": title, "parent": parent}, http.StatusCreated)["key"].(string)
	}
	epic := item("epic", "Rimborsi veloci", "")
	story := item("story", "Calcolo del rimborso", epic)
	worker := unitMember(t, e, "piera")
	if _, err := testDB.Owner.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.tenantID, teamOf(t, e, liqSpace), worker.member); err != nil {
		t.Fatal(err)
	}
	worker.do("GET", "/api/v1/elements/"+epic, nil, http.StatusNotFound)

	share := func(u *user, level string, want int) {
		u.do("PUT", "/api/v1/elements/"+epic+"/shares/"+claims, map[string]any{"level": level, "reason": "Liquidazioni calcola i rimborsi"}, want)
	}
	e.admin.do("PUT", "/api/v1/elements/"+epic+"/shares/"+claims, map[string]any{"level": "read"}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", "/api/v1/elements/"+epic+"/shares/"+teamOf(t, e, core), map[string]any{"level": "read", "reason": "x"}, http.StatusUnprocessableEntity)
	share(e.admin, "read", http.StatusNoContent)
	el := worker.do("GET", "/api/v1/elements/"+story, nil, http.StatusOK)["element"].(map[string]any)
	worker.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Calcolo v2"}, http.StatusForbidden)
	worker.do("GET", "/api/v1/elements/"+part, nil, http.StatusNotFound)
	if found := worker.doRaw("GET", "/api/v1/elements?q=rimborso", nil).body; !strings.Contains(found, story) {
		t.Fatalf("la ricerca non mostra la parte condivisa: %s", found)
	}
	share(e.admin, "collaborate", http.StatusNoContent)
	worker.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Calcolo v2"}, http.StatusOK)
	share(worker, "read", http.StatusForbidden)
	sharing := e.admin.do("GET", "/api/v1/elements/"+story+"/sharing", nil, http.StatusOK)
	if inh := cList(sharing["inherited"]); len(inh) != 1 || inh[0] != "Reparto sinistri" || len(cList(sharing["shares"])) != 0 {
		t.Fatalf("condivisione ereditata dalla parte: %v", sharing)
	}

	e.admin.do("DELETE", "/api/v1/elements/"+epic+"/shares/"+claims, nil, http.StatusNoContent)
	worker.do("GET", "/api/v1/elements/"+story, nil, http.StatusNotFound)

	e.admin.do("PUT", "/api/v1/elements/"+epic+"/unit", map[string]any{"unit_id": teamOf(t, e, liqSpace), "reason": "Passa a Liquidazioni"}, http.StatusNoContent)
	worker.do("GET", "/api/v1/elements/"+story, nil, http.StatusOK)
	worker.do("GET", "/api/v1/elements/"+part, nil, http.StatusNotFound)
	var logged int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action in ('element.share', 'element.unshare', 'element.unit')`, e.tenantID).Scan(&logged); err != nil || logged != 4 {
		t.Fatalf("registro delle condivisioni: %d (%v)", logged, err)
	}
}

// Incarichi impliciti: chi è assegnatario di un compito o designato in un passo di firma aperto vede
// l'oggetto anche fuori dal suo perimetro, nella scheda e negli elenchi; chiuso il passo non lo vede più.
func TestImplicitAssigneeAndSigner(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto contabilità", "kind": "department"}, http.StatusCreated)["id"].(string)
	_, key := teamStory(t, e, "Contabili", dept, "Riconciliazione mensile")
	signer := unitMember(t, e, "firmataria")
	worker := unitMember(t, e, "esecutore")
	id := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	signer.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	worker.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	if _, err := testDB.Owner.Exec(ctx, `update elements set assignee_id = $1 where id = $2`, worker.member, id); err != nil {
		t.Fatal(err)
	}
	worker.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	if found := worker.doRaw("GET", "/api/v1/elements?q=Riconciliazione", nil).body; !strings.Contains(found, key) {
		t.Fatalf("l'assegnatario non trova il suo compito: %s", found)
	}

	var req string
	if err := testDB.Owner.QueryRow(ctx, `insert into approval_requests (tenant_id, element_id, stage, subject, status, requested_by)
		values ($1, $2, 'Prova', 'phase_gate', 'pending', $3) returning id::text`, e.tenantID, id, e.admin.member).Scan(&req); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, `insert into approval_steps (tenant_id, request_id, ordinal, approver_member_id, decision)
		values ($1, $2, 1, $3, 'pending')`, e.tenantID, req, signer.member); err != nil {
		t.Fatal(err)
	}
	signer.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	if found := signer.doRaw("GET", "/api/v1/elements?q=Riconciliazione", nil).body; !strings.Contains(found, key) {
		t.Fatalf("chi firma non trova l'oggetto da firmare: %s", found)
	}
	if _, err := testDB.Owner.Exec(ctx, `update approval_requests set status = 'approved', closed_at = now() where id = $1`, req); err != nil {
		t.Fatal(err)
	}
	signer.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
}

// Chi esce passa anche gli incarichi sulle unità: chi subentra lavora sul reparto, chi lascia non più, e
// l'incarico vecchio resta revocato con il motivo.
func TestHandoverMovesUnitAssignments(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto tesoreria", "kind": "department"}, http.StatusCreated)["id"].(string)
	_, key := teamStory(t, e, "Tesorieri", dept, "Chiusura di cassa")
	var editor string
	if err := testDB.Owner.QueryRow(ctx, `select id::text from roles where key = 'editor' and tenant_id = $1`, e.tenantID).Scan(&editor); err != nil {
		t.Fatal(err)
	}
	leaving, next := unitMember(t, e, "uscente"), unitMember(t, e, "subentrante")
	e.admin.do("POST", "/api/v1/org/units/"+dept+"/assignments", map[string]any{"role_id": editor, "member_id": leaving.member, "reason": "PM del reparto"}, http.StatusCreated)
	leaving.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	path := "/api/v1/admin/members/" + leaving.member + "/handover"
	items := cList(e.admin.do("GET", path, nil, http.StatusOK)["items"])
	if !slices.ContainsFunc(items, func(v any) bool { return cObj(v)["kind"] == "assignment" && cObj(v)["title"] == "Reparto tesoreria" }) {
		t.Fatalf("l'incarico sul reparto non è tra le consegne: %v", items)
	}
	moved := e.admin.do("POST", path, map[string]any{"to": next.member, "kinds": []string{"assignment"}, "reason": "Cambio di ruolo"}, http.StatusOK)
	if cObj(moved["moved"])["assignment"] != float64(1) {
		t.Fatalf("incarichi passati: %v", moved)
	}
	next.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	leaving.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	var reason string
	if err := testDB.Owner.QueryRow(ctx, `select revoke_reason from role_assignments where member_id = $1 and unit_id = $2`, leaving.member, dept).Scan(&reason); err != nil || reason != "Cambio di ruolo" {
		t.Fatalf("revoca dell'incarico vecchio: %q (%v)", reason, err)
	}

	// Anche l'incarico di gestore di un'area passa a chi subentra e resta revocato per chi lascia.
	e.admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "documents", "member_id": leaving.member}, http.StatusCreated)
	moved = e.admin.do("POST", path, map[string]any{"to": next.member, "kinds": []string{"config"}, "reason": "Cambio di ruolo"}, http.StatusOK)
	if cObj(moved["moved"])["config"] != float64(1) {
		t.Fatalf("incarichi di gestore passati: %v", moved)
	}
	var now, was int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) filter (where member_id = $1 and revoked_at is null), count(*) filter (where member_id = $2 and revoked_at is not null)
		from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.config_area = 'documents'
		where ra.tenant_id = $3`, next.member, leaving.member, e.tenantID).Scan(&now, &was); err != nil {
		t.Fatal(err)
	}
	if now != 1 || was != 1 {
		t.Fatalf("passaggio dell'incarico di gestore: subentrante %d, uscente revocato %d", now, was)
	}
}

// L'appartenenza che accompagna l'ingresso in azienda non autorizza il lavoro dei reparti.
func TestCompanyMembershipStopsAtCompany(t *testing.T) {
	e := newTracEnv(t)
	company := spUnit(t, e, "Società", "company", "", "")
	spExec(t, `update org_units u set member_role_id=(select id from roles r where r.tenant_id=u.tenant_id and r.key='contributor') where u.id=$1`, company)
	person := unitMember(t, e, "collaboratore")
	dept := spUnit(t, e, "Salute", "department", company, "")
	_, key := teamStory(t, e, "Team salute", dept, "Lavoro del team")
	var root, child bool
	if err := testDB.Owner.QueryRow(context.Background(), `select $2::uuid=any(perimeter_units($1,'element.write')), $3::uuid=any(perimeter_units($1,'element.write'))`, person.member, company, dept).Scan(&root, &child); err != nil || !root || child {
		t.Fatalf("accessi per appartenenza: società %v, reparto %v, errore %v", root, child, err)
	}
	person.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	spGrant(t, e, person.member, company, "viewer")
	person.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
}

// Un ruolo dato su un oggetto di configurazione vale lì: non apre il lavoro di tutta l'organizzazione.
func TestConfigAssignmentIsNotOrganizationWide(t *testing.T) {
	e := newTracEnv(t)
	person := unitMember(t, e, "gestore")
	holds := func() (ok bool) {
		if err := testDB.Owner.QueryRow(context.Background(), `select org_holds($1, 'element.read')`, person.member).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	const grant = `insert into role_assignments (tenant_id, role_id, member_id, config_kind, config_key)
		select tenant_id, id, $2, $3, $3 from roles where tenant_id = $1 and key = 'viewer'`
	spExec(t, grant, e.tenantID, person.member, "process")
	if holds() {
		t.Fatal("l'incarico su un processo dà la lettura di tutta l'organizzazione")
	}
	spExec(t, grant, e.tenantID, person.member, nil)
	if !holds() {
		t.Fatal("lo stesso ruolo sull'organizzazione deve dare la lettura")
	}
}

// Il reparto che arriva dall'identità aziendale trova il reparto, mai un programma con lo stesso nome.
func TestDepartmentNeverMatchesProgram(t *testing.T) {
	e := newTracEnv(t)
	const name = "Trasformazione omonima"
	match := func() (id *string) {
		if err := testDB.Owner.QueryRow(context.Background(), `select idp_match_unit($1)::text`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	spExec(t, `insert into org_units (tenant_id, name, kind) values ($1, $2, 'program')`, e.tenantID, name)
	if got := match(); got != nil {
		t.Fatalf("il reparto ha trovato il programma %s", *got)
	}
	dept := spUnit(t, e, name, "department", "", "")
	if got := match(); got == nil || *got != dept {
		t.Fatalf("il reparto omonimo non si trova: %v", got)
	}
}
