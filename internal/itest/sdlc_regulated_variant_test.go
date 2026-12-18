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
	"regia/internal/modules/regulated"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Un progetto nato con la variante standard che diventa correttivo: le valutazioni ancora aperte che il correttivo
// non chiede si chiudono come «non più necessarie» (con motivazione, attività e audit); le concluse restano.
func TestSdlcRegolatoCorrettivoDopoLaNascita(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcv-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato variante", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, regulated.ModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	var tid string
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}

	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Correzione del calcolo degli interessi"}, http.StatusCreated)
	stages := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		l, _ := admin.do("GET", "/api/v1/elements/"+prj["key"].(string)+"/reviews", nil, http.StatusOK)["items"].([]any)
		for _, it := range l {
			m := obj(it)
			out[m["type_key"].(string)] = m["stage"].(string)
		}
		return out
	}
	prima := stages()
	if len(prima) < 2 {
		t.Fatalf("il progetto standard doveva aprire almeno due valutazioni: %v", prima)
	}
	// Una delle valutazioni è già conclusa: non si tocca.
	var conclusa string
	for k := range prima {
		if k != "sicurezza_progetto" {
			conclusa = k
			break
		}
	}
	if _, err := d.Owner.Exec(ctx, `update ext_review set stage = 'concluded' where tenant_id = $1 and review_type_id = (select id from review_types where tenant_id = $1 and key = $2)
		and coalesce(project_id, request_id)::text = $3`, tid, conclusa, prj["id"]); err != nil {
		t.Fatal(err)
	}

	el := admin.do("GET", "/api/v1/elements/"+prj["id"].(string), nil, http.StatusOK)
	// Con ask (il clic sulla scheda) la modifica non si salva: si dice il processo nuovo e che cosa si chiuderebbe.
	chiesta := admin.do("PATCH", "/api/v1/elements/"+prj["id"].(string), map[string]any{"version": obj(el["element"])["version"], "ask": true, "fields": map[string]any{"metodologia": "Correttiva"}}, http.StatusConflict)
	eff := obj(chiesta["effects"])
	if chiesta["code"] != "element.confirm_change" || eff["process_to"] == nil || eff["process_from"] == eff["process_to"] {
		t.Fatalf("effetti da confermare: %v", chiesta)
	}
	if l, _ := eff["reviews"].([]any); len(l) == 0 {
		t.Errorf("la conferma non elenca le valutazioni che si chiudono: %v", eff)
	}
	ancora := admin.do("GET", "/api/v1/elements/"+prj["id"].(string), nil, http.StatusOK)
	if obj(ancora["element"])["version"] != obj(el["element"])["version"] {
		t.Errorf("la modifica chiesta e non confermata è rimasta scritta")
	}
	for k, st := range stages() {
		if st == "cancelled" {
			t.Errorf("«%s» si è chiusa senza conferma", k)
		}
	}
	// Un campo che non cambia strada si salva subito anche con ask.
	el = admin.do("PATCH", "/api/v1/elements/"+prj["id"].(string), map[string]any{"version": obj(el["element"])["version"], "ask": true, "title": "Correzione degli interessi"}, http.StatusOK)
	el = map[string]any{"element": el}
	admin.do("PATCH", "/api/v1/elements/"+prj["id"].(string), map[string]any{"version": obj(el["element"])["version"], "fields": map[string]any{"metodologia": "Correttiva"}}, http.StatusOK)

	dopo := stages()
	t.Logf("prima %v, dopo %v", prima, dopo)
	for k, st := range prima {
		switch {
		case k == conclusa:
			if dopo[k] != "concluded" {
				t.Errorf("«%s» era conclusa e non si tocca: ora %s", k, dopo[k])
			}
		case k == "sicurezza_progetto":
			if dopo[k] == "cancelled" {
				t.Errorf("la sicurezza è chiesta dal correttivo: non doveva chiudersi (%s)", dopo[k])
			}
		case st != "concluded" && st != "cancelled" && dopo[k] != "cancelled":
			t.Errorf("«%s» non è chiesta dal correttivo: attesa «cancelled», trovata «%s»", k, dopo[k])
		}
	}
	if dopo["sicurezza_progetto"] == "" || dopo["sicurezza_progetto"] == "cancelled" {
		t.Errorf("manca la valutazione di sicurezza aperta: %v", dopo)
	}
	// Attività sul progetto e audit.
	var attivita, audit int
	if err := d.Owner.QueryRow(ctx, `select count(*) from activities where tenant_id = $1 and element_id::text = $2 and kind = 'review' and field_key = 'not_needed'`, tid, prj["id"]).Scan(&attivita); err != nil || attivita == 0 {
		t.Errorf("attività «non più necessaria»: %d (%v)", attivita, err)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'review.not_needed'`, tid).Scan(&audit); err != nil || audit == 0 {
		t.Errorf("audit «non più necessaria»: %d (%v)", audit, err)
	}
}
