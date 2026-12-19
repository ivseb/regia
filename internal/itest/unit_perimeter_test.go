//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// unitMember aggiunge una persona senza alcun incarico d'organizzazione.
func unitMember(t *testing.T, e *tracEnv, name string) *user {
	t.Helper()
	email := name + "@" + e.slug + ".test"
	if _, err := tenant.AddMember(context.Background(), testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: name, Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	return login(t, e.url, email, testPassword)
}

// teamStory crea un team sotto l'unità e una story nel suo spazio; dà la chiave della story.
func teamStory(t *testing.T, e *tracEnv, team, parent, title string) (space, key string) {
	t.Helper()
	id := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": team, "parent_id": parent}, http.StatusCreated)["id"].(string)
	if err := testDB.Owner.QueryRow(context.Background(), `select s.key from spaces s join org_units t on t.space_id = s.id where t.id = $1`, id).Scan(&space); err != nil {
		t.Fatal(err)
	}
	key = e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string)
	return space, key
}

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
