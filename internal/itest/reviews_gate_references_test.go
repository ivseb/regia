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
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// La traduzione dei codici ha rinominato il controllo «valutazioni» in «assessments» senza toccare i passaggi
// che lo citano: progetti e work package non partivano. La migrazione ricollega i passaggi in ogni versione,
// si può ripetere e lascia stare un controllo «valutazioni» scritto dall'organizzazione.
func TestAssessmentsGateReferencesMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("gref-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Controlli ricollegati", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModel(ctx, tx, adminID, api.LeanModelKey)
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
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo portale", "template": "mixed"}, http.StatusCreated)
	wp := admin.do("POST", "/api/v1/projects/"+prj["key"].(string)+"/items", map[string]any{"kind": "work_package", "title": "Portale",
		"delivery_mode": "agile", "estimate_effort_days": 5}, http.StatusCreated)
	move := func(el map[string]any, to string, status int) string {
		t.Helper()
		detail, _ := admin.do("POST", "/api/v1/elements/"+el["id"].(string)+"/transitions", map[string]any{"to": to}, status)["detail"].(string)
		return detail
	}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// rewrite cambia le definizioni salvate dell'organizzazione, anche quelle già pubblicate.
	rewrite := func(process, expr string) {
		t.Helper()
		exec(`alter table process_versions disable trigger process_versions_immutable`)
		exec(`update process_versions v set definition = `+expr+` from process_definitions p
			where p.id = v.process_id and v.tenant_id = $1 and p.key like $2`, ten.TenantID, process)
		exec(`alter table process_versions enable trigger process_versions_immutable`)
	}
	definitions := func(where string) string {
		t.Helper()
		var s string
		if err := d.Owner.QueryRow(ctx, `select coalesce(string_agg(p.key || ' ' || v.number || ' ' || v.definition::text, E'\n' order by p.key, v.number), '')
			from process_versions v join process_definitions p on p.id = v.process_id where v.tenant_id = $1 and `+where, ten.TenantID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	migrate := func() {
		t.Helper()
		sql, err := migrations.FS.ReadFile("0602_assessments_gate_references.sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}

	const renamed = `jsonb_set(v.definition, '{transitions}', replace((v.definition -> 'transitions')::text, '"assessments"', '"valutazioni"')::jsonb)`
	const own = `v.definition || '{"gates": [{"key": "assessments", "name": "A", "condition": "x: 1"}, {"key": "valutazioni", "name": "V", "condition": "y: 1"}],
		"transitions": [{"from": ["Attivo"], "to": "Chiuso", "gates": ["valutazioni"]}]}'::jsonb`
	rewrite("program_standard", own)
	want := definitions("true")
	rewrite("%", `case when p.key = 'program_standard' then v.definition else `+renamed+` end`)
	broken := definitions("true")
	if broken == want {
		t.Fatal("nessun passaggio citava il controllo delle valutazioni")
	}

	for el, to := range map[*map[string]any]string{&wp: "In corso", &prj: "In esecuzione"} {
		if got := move(*el, to, http.StatusUnprocessableEntity); !strings.Contains(got, "gate non definito") {
			t.Fatalf("passaggio a %s con il controllo mancante: %q", to, got)
		}
	}
	migrate()
	if got := definitions("true"); got != want {
		t.Fatalf("definizioni dopo la migrazione:\n%s\nattese:\n%s", got, want)
	}
	migrate()
	if got := definitions("true"); got != want {
		t.Fatal("la seconda esecuzione cambia le definizioni")
	}
	move(wp, "In corso", http.StatusOK)
	move(prj, "In esecuzione", http.StatusOK)

	// Un passaggio che cita già tutti e due i nomi ne tiene uno solo.
	rewrite("work_package_standard", `jsonb_set(v.definition, '{transitions}', replace((v.definition -> 'transitions')::text, '"assessments"', '"valutazioni", "assessments"')::jsonb)`)
	migrate()
	if got := definitions("true"); got != want {
		t.Fatal("il controllo citato due volte non torna uno solo")
	}
}
