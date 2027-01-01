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
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/responsibilities"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Il mandato di pianificazione non permette di rimuovere i vincoli del modello.
func TestGovernanceOwnership(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("mandati-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Fasi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sponsor@" + slug + ".test", Name: "Sara Sponsor",
		Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)

	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fasi e cancelli", "template": "mixed"}, http.StatusCreated)
	key := prj["key"].(string)

	path := "/api/v1/admin/responsibilities"
	sponsor.do("GET", path, nil, 403)
	opt := map[string]any{"action": "rules", "rules": map[string]bool{"mandates": true, "coverage": true, "controlled_docs": true, "independent_reviews": true, "independent_bia": true, "benefits": true}, "note": "Test delle separazioni"}
	requireSQLDocument[responsibilities.OrganizationView](t, admin.doRaw("GET", path, nil))
	saved := requireSQLDocument[responsibilities.OrganizationView](t, admin.doRaw("POST", path, opt))
	admin.do("POST", path, opt, 422)
	reviews := saved.Reviews
	if len(reviews) == 0 {
		t.Fatal("manca il riesame")
	}
	admin.do("POST", path, map[string]any{"action": "review", "note": "controllo personale", "id": reviews[0].ID}, 422)
	if x := admin.do("POST", path, map[string]any{"action": "tom", "note": "matrice incarichi"}, 200); x["tom"] != true {
		t.Fatal(x)
	}
	plan := "/api/v1/projects/" + key + "/plan"
	phase := admin.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": "Obbligatoria", "gate_enabled": true}, 201)
	pid := phase["id"].(string)
	url := "/api/v1/plan-phases/" + pid
	set := func(role string) {
		t.Helper()
		err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			if _, e := tx.Exec(ctx, "update plan_phases set gate_from_model=true where id=$1", pid); e != nil {
				return e
			}
			id := sponsor.member
			if role == "sponsor" {
				id = admin.member
			}
			return engine.SetStakeholder(ctx, tx, engine.Actor{MemberID: admin.member, Permissions: []string{"*"}}, prj["id"].(string), role, id, "", false)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	set("business_owner")
	sponsor.do("PATCH", url, map[string]any{"name": "Cambio struttura"}, 403)
	set("project_manager")
	set("sponsor")
	sponsor.do("PATCH", url, map[string]any{"gate_enabled": false, "reason": "motivazione"}, 422)
	sponsor.do("DELETE", url, nil, 422)
	sponsor.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": "Prima", "ordinal": 0}, 422)
	if !strings.Contains(jsonString(sponsor.do("GET", plan, nil, 200)), "structure_locked") {
		t.Fatal("manca il vincolo")
	}
	sponsor.do("POST", url+"/waiver", map[string]any{"reason": ""}, 422)
	v := sponsor.do("POST", url+"/waiver", map[string]any{"reason": "Deroga una tantum per la prova"}, 200)
	if v["gate_status"] != "pending" || v["gate_enabled"] != true {
		t.Fatal(v)
	}
	admin.do("PATCH", url, map[string]any{"gate_enabled": false, "reason": "Eccezione"}, 200)
}
