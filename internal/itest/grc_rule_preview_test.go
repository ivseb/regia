//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/sectest"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// namedReads conta le query per nome (il commento «-- name:» di sqlc).
type namedReads struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *namedReads) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	name := "testuale"
	if rest, ok := strings.CutPrefix(q.SQL, "-- name: "); ok {
		name, _, _ = strings.Cut(rest, " ")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n[name]++
	return ctx
}

func (c *namedReads) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// take dà i conteggi e riparte da zero.
func (c *namedReads) take() (total int, byName map[string]int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	byName, c.n = c.n, map[string]int{}
	for _, n := range byName {
		total += n
	}
	return total, byName
}

// L'anteprima di una regola di Conformità guarda tutte le applicazioni: non deve rileggere per ognuna ciò che è
// uguale per tutte, né interrogare i moduli che la condizione non nomina. I fatti restano quelli della scheda.
func TestGRCRulePreviewReads(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	reads := &namedReads{n: map[string]int{}}
	cfg := d.App.Config()
	cfg.ConnConfig.Tracer = reads
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	counted := *d
	counted.App = pool

	slug := strings.ReplaceAll("grp-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Anteprima", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, sectest.Provision,
			risk.Provision, grc.Provision, knowledge.Provision, continuity.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm, arc, rq := demand.Register(eng, ap), architecture.Register(eng), requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	risk.Register(eng, ap)
	gs := grc.Register(eng)
	continuity.Register(eng)
	sectest.Register(eng, rq, dso)
	assertFactKeysDescribed(t, eng)

	apiSrv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, GRC: gs,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	created := 0
	// add aggiunge applicazioni in catena: ognuna chiama le API della precedente.
	add := func(n int) {
		t.Helper()
		csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n"
		for i := created; i < created+n; i++ {
			csv += fmt.Sprintf("A%d;Applicazione %d;alta;%s;personali;Web;Area clienti\n", i, i, []string{"sì", "no"}[i%2])
		}
		admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
		for i := max(created, 1); i < created+n; i++ {
			admin.do("POST", "/api/v1/architecture/relations", map[string]any{"type": "calls_api", "source": fmt.Sprintf("A%d", i), "target": fmt.Sprintf("A%d", i-1)}, http.StatusCreated)
		}
		created += n
	}
	preview := func(condition string, matched int) (int, map[string]int) {
		t.Helper()
		reads.take()
		var items []coverage.PreviewItem
		err := counted.InTenant(ctx, ten.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
			items, err = gs.Preview(ctx, tx, engine.Actor{Permissions: []string{"*"}}, "application", condition)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, it := range items {
			if it.Matched {
				got++
			}
		}
		if len(items) != created || got != matched {
			t.Fatalf("%q: %d applicazioni su %d, attese %d su %d", condition, got, len(items), matched, created)
		}
		return reads.take()
	}

	add(4)
	few, _ := preview("critical_function: sì", 2)
	add(6)
	if many, by := preview("critical_function: sì", 5); many != few {
		t.Errorf("i dati del catalogo si leggono in blocco: %d letture con %d applicazioni, %d con 4 (%v)", many, created, few, by)
	}
	_, by := preview("dependents: >=3", created-3)
	if by["DependencyEdges"] != 1 {
		t.Errorf("la rete delle dipendenze si legge una volta, non %d", by["DependencyEdges"])
	}
	for _, other := range []string{"DoraDeploys", "DoraApplications", "FleetServices", "DueRows", "ApplicationCodeQuality", "ModelApplications"} {
		if by[other] != 0 {
			t.Errorf("%s non serve a questa condizione: %d letture", other, by[other])
		}
	}
	if _, by := preview("mttr_hours: >1", 0); by["DoraIncidents"] != 1 {
		t.Errorf("gli incidenti si leggono una volta, non %d", by["DoraIncidents"])
	}
	assertLimitedFactsMatch(t, d, eng, ten.TenantID)
}

// assertFactKeysDescribed controlla che i fornitori dell'applicazione dichiarino tutti e soli i fatti descritti
// all'editor: uno dimenticato farebbe sembrare falsa la condizione che lo nomina.
func assertFactKeysDescribed(t *testing.T, eng *engine.Service) {
	t.Helper()
	var declared, described []string
	for _, src := range eng.Hooks.Facts[architecture.AppType] {
		if len(src.Keys) == 0 {
			t.Error("un fornitore di fatti dell'applicazione non dice quali produce")
		}
		declared = append(declared, src.Keys...)
	}
	for _, f := range eng.Editor.Facts[architecture.AppType] {
		described = append(described, f.Key)
	}
	slices.Sort(declared)
	slices.Sort(described)
	if !slices.Equal(declared, described) {
		t.Errorf("fatti dichiarati e descritti diversi:\n%v\n%v", declared, described)
	}
}

// assertLimitedFactsMatch confronta ogni fatto delle applicazioni calcolato da solo, in un giro, con la lettura completa.
func assertLimitedFactsMatch(t *testing.T, d *db.DB, eng *engine.Service, tenantID string) {
	t.Helper()
	ctx := context.Background()
	err := d.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		shared := engine.WithSharedReads(ctx)
		for i := range 10 {
			el, err := eng.Get(ctx, tx, engine.Actor{Permissions: []string{"*"}}, fmt.Sprintf("A%d", i))
			if err != nil {
				return err
			}
			full, err := eng.ElementFacts(ctx, tx, el)
			if err != nil {
				return err
			}
			if len(full["dependents"]) != 1 || full["dependents"][0] != float64(9-i) {
				return fmt.Errorf("dipendenti di A%d: %v", i, full["dependents"])
			}
			for _, info := range eng.Editor.Facts[architecture.AppType] {
				one, err := eng.ElementFacts(engine.WithFactKeys(shared, []string{info.Key}), tx, el)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(one[info.Key], full[info.Key]) {
					return fmt.Errorf("%s di A%d: %v da solo, %v con gli altri", info.Key, i, one[info.Key], full[info.Key])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
