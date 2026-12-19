//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Revisore esterno: una persona esterna con il ruolo di sola lettura legge gli oggetti di tutta l'organizzazione, non
// scrive, non firma; il ruolo vuole una scadenza entro 90 giorni; scaduto, non legge più. Un altro ruolo
// d'organizzazione a un esterno resta rifiutato, come il tetto degli esterni vuole.
func TestExternalReviewer(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	dept := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	_, key1 := teamStory(t, e, "Team uno", dept("Reparto uno"), "Lavoro del reparto uno")
	space2, key2 := teamStory(t, e, "Team due", dept("Reparto due"), "Lavoro del reparto due")
	roleID := func(key string) string {
		var id string
		if err := testDB.Owner.QueryRow(ctx, `select id::text from roles where tenant_id = $1 and key = $2`, e.tenantID, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	reviewer, viewer := roleID("external_reviewer"), roleID("viewer")
	external := func(name string) (*user, string) {
		email := name + "@" + e.slug + ".test"
		id, err := tenant.AddMember(ctx, testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: name, Password: testPassword, MemberType: "supplier"})
		if err != nil {
			t.Fatal(err)
		}
		u := anonClient(t, e.url)
		u.member = id
		u.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, http.StatusOK)
		setup := u.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
		u.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
		return u, id
	}
	rev, revID := external("revisore")
	assign := func(role, member string, days int, want int) map[string]any {
		body := map[string]any{"member_id": member}
		if days > 0 {
			body["expires_at"] = time.Now().AddDate(0, 0, days).Format(time.RFC3339)
		}
		return e.admin.do("POST", "/api/v1/admin/roles/"+role+"/assignments", body, want)
	}

	// Senza il ruolo l'esterno non legge nulla; la scadenza è obbligatoria e al più 90 giorni.
	rev.do("GET", "/api/v1/elements/"+key1, nil, http.StatusNotFound)
	if c, _ := assign(reviewer, revID, 0, http.StatusUnprocessableEntity)["code"].(string); c != "validation.role.expiry_required" {
		t.Fatalf("senza scadenza: %s", c)
	}
	if c, _ := assign(reviewer, revID, 120, http.StatusUnprocessableEntity)["code"].(string); c != "validation.role.expiry_too_long" {
		t.Fatalf("oltre 90 giorni: %s", c)
	}
	if c, _ := assign(viewer, revID, 21, http.StatusUnprocessableEntity)["code"].(string); c != "validation.supplier_no_roles" {
		t.Fatalf("un altro ruolo a un esterno: %s", c)
	}
	asg := assign(reviewer, revID, 21, http.StatusCreated)["id"].(string)
	var clear int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from role_assignments where id = $1 and expires_at is not null`, asg).Scan(&clear); err != nil || clear != 1 {
		t.Fatalf("scadenza registrata: %d (%v)", clear, err)
	}
	if c, _ := e.admin.do("PUT", "/api/v1/admin/role-assignments/"+asg+"/expiry", map[string]any{"expires_at": nil}, http.StatusUnprocessableEntity)["code"].(string); c != "validation.role.expiry_required" {
		t.Fatalf("scadenza tolta: %s", c)
	}

	// Legge gli oggetti di tutta l'organizzazione, non scrive.
	rev.do("GET", "/api/v1/elements/"+key1, nil, http.StatusOK)
	rev.do("GET", "/api/v1/elements/"+key2, nil, http.StatusOK)
	rev.do("POST", "/api/v1/work/spaces/"+space2+"/items", map[string]any{"type": "story", "title": "Intrusione"}, http.StatusForbidden)
	rev.do("POST", "/api/v1/elements/"+key2+"/comments", map[string]any{"body": "Intrusione"}, http.StatusForbidden)

	// Non firma: il ruolo vale solo sull'organizzazione, non si dà su un oggetto e non può essere il ruolo di un passo.
	var onObject int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from roles where id = $1 and 'object' = any(scopes)`, reviewer).Scan(&onObject); err != nil || onObject != 0 {
		t.Fatalf("il revisore esterno è un ruolo sugli oggetti: %d (%v)", onObject, err)
	}
	e.admin.do("PUT", "/api/v1/elements/"+key2+"/stakeholders/external_reviewer", map[string]any{"reason": "Prova", "member_id": revID}, http.StatusUnprocessableEntity)

	// Un esterno con un altro ruolo d'organizzazione (arrivato per altra via) resta fuori, come oggi.
	other, otherID := external("altro")
	tx, err := testDB.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // dopo il commit non fa nulla
	for _, q := range []string{"set local session_replication_role = replica", "insert into role_assignments (tenant_id, role_id, member_id) values ($1, $2, $3)"} {
		args := []any{}
		if strings.HasPrefix(q, "insert") {
			args = []any{e.tenantID, viewer, otherID}
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	other.do("GET", "/api/v1/elements/"+key1, nil, http.StatusNotFound)

	// Dopo la scadenza non legge più.
	if _, err := testDB.Owner.Exec(ctx, `update role_assignments set valid_from = now() - interval '30 days', expires_at = now() - interval '1 day' where id = $1`, asg); err != nil {
		t.Fatal(err)
	}
	rev.do("GET", "/api/v1/elements/"+key1, nil, http.StatusNotFound)
}
