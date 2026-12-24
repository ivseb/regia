//go:build devtools

// Ambiente e aiuti per le prove dell'amministrazione dell'organizzazione, usati anche da altre aree.

package itest

import (
	"context"
	"fmt"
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
	"regia/internal/engine/webhooks"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

type adminEnv struct {
	t     *testing.T
	base  string
	slug  string
	ten   tenant.Created
	auth  *auth.Service
	hooks *webhooks.Service
	eng   *engine.Service
	box   *secretbox.Box
	admin *user
}

var adminSeq int

func newAdminEnv(t *testing.T) *adminEnv { return newAdminEnvBox(t, secretbox.Random()) }

// newAdminEnvBox usa la chiave applicativa indicata (il test del backup la vuole su disco).
func newAdminEnvBox(t *testing.T, box *secretbox.Box) *adminEnv {
	return newAdminEnvWith(t, box, []tenant.Provisioner{demand.Provision, architecture.Provision})
}

// newAdminEnvWith crea l'organizzazione con le configurazioni iniziali indicate.
func newAdminEnvWith(t *testing.T, box *secretbox.Box, provision []tenant.Provisioner) *adminEnv {
	d := needDB(t)
	ctx := context.Background()
	adminSeq++
	slug := fmt.Sprintf("adm%d-%s", adminSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Admin " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice", AdminPassword: testPassword,
		Provision: provision,
	})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	svc := auth.NewService(d, time.Hour)
	svc.SetSecretBox(box)
	// I destinatari dei test sono su 127.0.0.1: qui la protezione SSRF è spenta (la si
	// prova a parte con un servizio senza AllowPrivate).
	hooks := webhooks.New(webhooks.Options{DB: d, Eng: eng, Box: box, AllowPrivate: true, Timeout: 3 * time.Second})
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
		SecretBox: box, Webhooks: hooks,
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	e := &adminEnv{t: t, base: hs.URL, slug: slug, ten: ten, auth: svc, hooks: hooks, eng: eng, box: box}
	e.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	return e
}

func (e *adminEnv) email(name string) string { return name + "@" + e.slug + ".test" }

// roleID cerca un ruolo per chiave (sistema) o per nome.
func (e *adminEnv) roleID(keyOrName string) string {
	e.t.Helper()
	for _, it := range e.admin.do("GET", "/api/v1/admin/roles", nil, http.StatusOK)["items"].([]any) {
		r := it.(map[string]any)
		if k, _ := r["key"].(string); k == keyOrName || r["name"] == keyOrName {
			return r["id"].(string)
		}
	}
	e.t.Fatalf("ruolo %q non trovato", keyOrName)
	return ""
}

func (e *adminEnv) groupID(name string) string {
	e.t.Helper()
	for _, it := range e.admin.do("GET", "/api/v1/admin/groups", nil, http.StatusOK)["items"].([]any) {
		g := it.(map[string]any)
		if g["name"] == name {
			return g["id"].(string)
		}
	}
	e.t.Fatalf("gruppo %q non trovato", name)
	return ""
}

// createMember crea direttamente una persona, le fa scegliere la password con il link e
// restituisce la sua sessione.
func (e *adminEnv) createMember(name string, roleKeys ...string) *user {
	e.t.Helper()
	var roles []string
	for _, k := range roleKeys {
		roles = append(roles, e.roleID(k))
	}
	res := e.admin.do("POST", "/api/v1/admin/members", map[string]any{
		"email": e.email(name), "display_name": strings.ToUpper(name[:1]) + name[1:], "mode": "create", "role_ids": roles,
	}, http.StatusCreated)
	link := res["link"].(map[string]any)
	if link["kind"] != "password" {
		e.t.Fatalf("link della creazione diretta: %v", link)
	}
	token := strings.TrimPrefix(link["path"].(string), "/password/")
	anonClient(e.t, e.base).do("POST", "/api/v1/auth/password-reset/"+token, map[string]any{"password": testPassword}, http.StatusNoContent)
	return login(e.t, e.base, e.email(name), testPassword)
}

func (e *adminEnv) memberDetail(id string) map[string]any {
	return e.admin.do("GET", "/api/v1/admin/members/"+id, nil, http.StatusOK)
}

// reorgSetup: reparti Pagamenti e Sinistri, il team Mobile sotto Pagamenti con una story, Mario editor su
// Pagamenti e Laura editor su Sinistri.
func reorgSetup(t *testing.T) (e *tracEnv, payments, claims, mobile, key string, mario, laura *user) {
	t.Helper()
	e = newTracEnv(t)
	unit := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims = unit("Reparto pagamenti"), unit("Reparto sinistri")
	space, key := teamStory(t, e, "Mobile", payments, "Pagamento con il telefono")
	mobile = teamOf(t, e, space)
	editor := func(name, unitID string) *user {
		u := unitMember(t, e, name)
		if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id, unit_id)
			select m.tenant_id, r.id, m.id, $2 from members m join roles r on r.tenant_id = m.tenant_id and r.key = 'editor'
			where m.id = $1`, u.member, unitID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	return e, payments, claims, mobile, key, editor("mario", payments), editor("laura", claims)
}
