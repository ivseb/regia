//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/projects"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Ambiente comune alle prove di regressione di richieste e progetti: un solo server con due
// organizzazioni, ciascuna con una persona per ruolo. Le prove di diniego guardano la prima
// organizzazione, quelle di isolamento usano le persone della seconda con gli identificativi della prima.

// demandRegressionRoles: chiave della persona → ruoli di sistema e gruppi. Le chiavi sono quelle
// usate nelle tabelle dei casi.
var demandRegressionRoles = map[string]tenant.MemberInput{
	"dm":        {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
	"editor":    {Roles: []string{"editor"}},
	"viewer":    {Roles: []string{"viewer"}},
	"requester": {MemberType: "requester", Roles: []string{"requester"}},
	"pa":        {Roles: []string{"process_admin"}},
	"pf":        {Roles: []string{"portfolio_manager"}},
	"finance":   {Roles: []string{"finance"}},
	"pm":        {Roles: []string{"viewer"}}, // diventa project manager dei progetti di prova con un ruolo sul progetto
	"vendor":    {},                          // contatto del fornitore di un work package, senza ruoli d'organizzazione
}

type demandRegressionOrg struct {
	slug     string
	tenantID string
	people   map[string]*user
}

// u restituisce la persona con quella chiave ("admin" è l'amministratore dell'organizzazione).
func (o *demandRegressionOrg) u(key string) *user {
	if p := o.people[key]; p != nil {
		return p
	}
	panic("persona di prova inesistente: " + key)
}

type demandRegressionEnv struct {
	base string
	a, b *demandRegressionOrg
}

var demandRegressionSeq int

func newDemandRegressionEnv(t *testing.T) *demandRegressionEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, risk.Provision, projects.Provision, reviews.Provision, portfolio.Provision, knowledge.Provision}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Arch: architecture.Register(eng), Work: work.Register(eng), Risk: risk.Register(eng, ap), Reviews: reviews.Register(eng), Knowledge: knowledge.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	e := &demandRegressionEnv{base: hs.URL}
	mk := func(tag string) *demandRegressionOrg {
		demandRegressionSeq++
		slug := fmt.Sprintf("dr%s%d-%s", tag, demandRegressionSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Regressione " + slug, AdminEmail: "admin@" + slug + ".test",
			AdminPassword: testPassword, Provision: prov})
		if err != nil {
			t.Fatal(err)
		}
		o := &demandRegressionOrg{slug: slug, tenantID: ten.TenantID, people: map[string]*user{}}
		o.people["admin"] = login(t, hs.URL, "admin@"+slug+".test", testPassword)
		keys := make([]string, 0, len(demandRegressionRoles))
		for k := range demandRegressionRoles {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			in := demandRegressionRoles[k]
			in.TenantSlug, in.Email, in.Name, in.Password = slug, k+"@"+slug+".test", k, testPassword
			if _, err := tenant.AddMember(ctx, d, in); err != nil {
				t.Fatal(err)
			}
			o.people[k] = login(t, hs.URL, in.Email, testPassword)
		}
		return o
	}
	e.a, e.b = mk("a"), mk("b")
	return e
}

// bind lega le sessioni delle persone alla prova in corso: un errore di preparazione fa fallire
// la prova giusta, anche dentro un sotto-test.
func (e *demandRegressionEnv) bind(t *testing.T) {
	t.Helper()
	for _, o := range []*demandRegressionOrg{e.a, e.b} {
		for _, p := range o.people {
			p.t = t
		}
	}
}

// demandRegressionJSON decodifica il corpo di una risposta in un oggetto (vuoto se non lo è).
func demandRegressionJSON(body string) map[string]any {
	out := map[string]any{}
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		_ = json.Unmarshal([]byte(body), &out)
	}
	return out
}

// demandRegressionGet legge un percorso come la persona indicata e restituisce il corpo così com'è:
// serve a confrontare lo stato prima e dopo una richiesta rifiutata.
func demandRegressionGet(t *testing.T, who *user, path string) string {
	t.Helper()
	r := who.doRaw("GET", path, nil)
	if r.status != http.StatusOK {
		t.Fatalf("lettura di %s: stato %d: %s", path, r.status, r.body)
	}
	return r.body
}

// demandRegressionSnapshot unisce la lettura di più percorsi in un solo testo da confrontare.
func demandRegressionSnapshot(t *testing.T, who *user, paths ...string) string {
	t.Helper()
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p + "\n" + demandRegressionGet(t, who, p) + "\n")
	}
	return b.String()
}

// demandRegressionNumber conta le righe di una query nel database del tenant (per gli effetti che
// l'API non rilegge).
func demandRegressionCount(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := needDB(t).Owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%v: %s", err, query)
	}
	return n
}

// demandRegressionRoutes estrae da una cartella di gestori ogni rotta che scrive registrata sul
// mux, anche quando il percorso è composto con costanti o variabili locali di prefisso
// (per esempio "POST "+base+"/{id}/open"): le variabili si risolvono con i valori letti dallo stesso file.
func demandRegressionRoutes(t *testing.T, dirs ...string) map[string]bool {
	t.Helper()
	assign := regexp.MustCompile(`(?m)^\s*(?:const\s+)?((?:\w+, )*\w+) :?= ((?:"[^"\n]*", )*"[^"\n]*")\s*$`)
	literal := regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) [^"]+)"`)
	composed := regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE)) "\+(\w+)(?:\+"([^"]*)")?`)
	routes := map[string]bool{}
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
				continue
			}
			raw, err := os.ReadFile(dir + "/" + f.Name())
			if err != nil {
				t.Fatal(err)
			}
			src := string(raw)
			vars := map[string]string{}
			for _, m := range assign.FindAllStringSubmatch(src, -1) {
				names := strings.Split(m[1], ", ")
				vals := regexp.MustCompile(`"([^"\n]*)"`).FindAllStringSubmatch(m[2], -1)
				if len(names) != len(vals) {
					continue
				}
				for i, n := range names {
					vars[n] = vals[i][1]
				}
			}
			for _, m := range literal.FindAllStringSubmatch(src, -1) {
				routes[m[1]] = true
			}
			for _, m := range composed.FindAllStringSubmatch(src, -1) {
				prefix, ok := vars[m[2]]
				if !ok {
					t.Fatalf("%s: prefisso %q delle rotte non risolvibile", f.Name(), m[2])
				}
				routes[m[1]+" "+prefix+m[3]] = true
			}
		}
	}
	return routes
}

// demandRegressionCheckCoverage fallisce se una rotta che scrive non compare né nella tabella dei
// casi né tra le eccezioni motivate, o se un'eccezione non serve più.
func demandRegressionCheckCoverage(t *testing.T, routes map[string]bool, covered map[string]bool, exceptions map[string]string) {
	t.Helper()
	var missing, stale []string
	for r := range routes {
		if !covered[r] && exceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	for r := range covered {
		if !routes[r] {
			stale = append(stale, "caso senza rotta: "+r)
		}
	}
	for r := range exceptions {
		if !routes[r] {
			stale = append(stale, "eccezione senza rotta: "+r)
		}
		if covered[r] {
			stale = append(stale, "eccezione già coperta: "+r)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("rotte che scrivono senza le tre prove né un'eccezione motivata:\n  %s", strings.Join(missing, "\n  "))
	}
	if len(stale) > 0 {
		t.Errorf("tabella dei casi non allineata alle rotte:\n  %s", strings.Join(stale, "\n  "))
	}
}
