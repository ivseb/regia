//go:build devtools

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
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// dsoPipelineRegressionTenant è un'organizzazione con le persone e le credenziali che servono alle
// prove: chi configura, chi legge soltanto, chi lavora sulle vulnerabilità e le pipeline.
type dsoPipelineRegressionTenant struct {
	id, slug string
	admin    *user
	// dso è il responsabile DevSecOps (devsecops.admin); arch un architetto (legge, non configura);
	// viewer legge soltanto; sec è la sicurezza operativa; rel chi gestisce i rilasci.
	dso, arch, viewer, sec, rel *user
	// lead guida il team Ordini, che possiede le applicazioni ORD e PAG: può avviare le operazioni sui loro servizi.
	lead *user
	// write è un token con devsecops.write, read uno con la sola lettura degli elementi, revoked un
	// token con devsecops.write già revocato.
	write, read, revoked string
	app, appKey, app2Key string
}

// dsoPipelineRegressionWorld ha un solo server con due organizzazioni distinte, entrambe con il
// modulo DevSecOps attivo.
type dsoPipelineRegressionWorld struct {
	t    *testing.T
	d    *db.DB
	base string
	a, b *dsoPipelineRegressionTenant
}

func newDsoPipelineRegressionWorld(t *testing.T) *dsoPipelineRegressionWorld {
	t.Helper()
	d := needDB(t)
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	srv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	w := &dsoPipelineRegressionWorld{t: t, d: d, base: hs.URL}
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	w.a = w.newTenant("dpra-"+stamp, provision)
	w.b = w.newTenant("dprb-"+stamp, provision)
	return w
}

func (w *dsoPipelineRegressionWorld) newTenant(slug string, provision []tenant.Provisioner) *dsoPipelineRegressionTenant {
	w.t.Helper()
	ctx := context.Background()
	ten, err := tenant.Create(ctx, w.d, tenant.CreateInput{Slug: slug, Name: "Pipeline " + slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		w.t.Fatal(err)
	}
	x := &dsoPipelineRegressionTenant{id: ten.TenantID, slug: slug}
	add := func(name string, roles ...string) *user {
		if _, err := tenant.AddMember(ctx, w.d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			w.t.Fatal(err)
		}
		return login(w.t, w.base, name+"@"+slug+".test", testPassword)
	}
	x.dso, x.arch, x.viewer = add("dso", "devsecops_admin"), add("arch", "architect"), add("viewer", "viewer")
	x.sec, x.rel = add("sec", "security_ops"), add("rel", "release_manager")
	x.lead = add("lead", "editor")
	x.admin = login(w.t, w.base, "admin@"+slug+".test", testPassword)
	x.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": x.lead.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"PAG;Pagamenti;alta;no;pubblici;Ordini;Commercio elettronico\n"
	x.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	keys := map[string]string{}
	for _, it := range x.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		a := it.(map[string]any)
		keys[a["code"].(string)] = a["key"].(string)
	}
	x.app, x.appKey, x.app2Key = "ORD", keys["ORD"], keys["PAG"]
	mint := func(scopes ...string) (string, string) {
		out := x.admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "prova", "scopes": scopes}, http.StatusCreated)
		item, _ := out["item"].(map[string]any)
		id, _ := item["id"].(string)
		return out["token"].(string), id
	}
	x.write, _ = mint("devsecops.write")
	x.read, _ = mint("element.read")
	var revokedID string
	x.revoked, revokedID = mint("devsecops.write")
	x.admin.do("DELETE", "/api/v1/me/tokens/"+revokedID, nil, http.StatusNoContent)
	return x
}

// bearer è un client che si presenta con un token API, come una pipeline.
func (w *dsoPipelineRegressionWorld) bearer(token string) *user {
	return &user{t: w.t, base: w.base, c: &http.Client{Transport: bearerTransport(token)}}
}

// anon è un client senza alcuna credenziale.
func (w *dsoPipelineRegressionWorld) anon() *user { return anonClient(w.t, w.base) }

// count conta le righe di una tabella dell'organizzazione leggendo il database come proprietario,
// così le prove non dipendono da ciò che l'API sceglie di mostrare.
func (w *dsoPipelineRegressionWorld) count(tenantID, table string) int {
	w.t.Helper()
	var n int
	if err := w.d.Owner.QueryRow(context.Background(), fmt.Sprintf("select count(*) from %s where tenant_id = $1", table), tenantID).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// dsoPipelineRegressionService è il servizio che le prove nominano: stesso nome in entrambe le
// organizzazioni, perché un'organizzazione non deve poter scrivere in quella dell'altra nemmeno
// quando i nomi coincidono.
func dsoPipelineRegressionService(app string) map[string]any {
	return map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": app}
}
