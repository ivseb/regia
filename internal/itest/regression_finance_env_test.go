//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"regia/internal/platform/tenant"
)

// Prove di regressione sulle rotte che scrivono dell'area finanza: chi ha il permesso riesce e l'effetto si rilegge;
// chi non ce l'ha riceve il diniego e nel database non cambia nulla; chi è di un'altra organizzazione, con lo stesso
// ruolo, non tocca niente della prima. Qui si muovono importi: «niente è cambiato» si verifica con l'impronta di tutte
// le tabelle della finanza dell'organizzazione, non solo con il codice di stato.

// financeRegressionEnv riunisce due organizzazioni di prova (a e b) e l'albero del budget della prima.
type financeRegressionEnv struct {
	t       *testing.T
	a, b    *budgetEnv
	auditor *user // della prima organizzazione: legge la finanza (finance.read) ma non la scrive
	// albero base di a (creato alla prima richiesta)
	period string
	ids    map[string]string
	seq    int
}

func newFinanceRegressionEnv(t *testing.T) *financeRegressionEnv {
	t.Helper()
	f := &financeRegressionEnv{t: t, a: newBudgetEnv(t, "fra"), b: newBudgetEnv(t, "frb")}
	if _, err := tenant.AddMember(context.Background(), f.a.d, tenant.MemberInput{TenantSlug: f.a.slug,
		Email: "auditor@" + f.a.slug + ".test", Name: "auditor", Password: testPassword, Roles: []string{"auditor"}}); err != nil {
		t.Fatal(err)
	}
	f.auditor = login(t, f.a.url, "auditor@"+f.a.slug+".test", testPassword)
	return f
}

// base crea una sola volta l'esercizio 2026 con l'albero di partenza della prima organizzazione.
func (f *financeRegressionEnv) base() (string, map[string]string) {
	f.t.Helper()
	if f.ids == nil {
		f.period, f.ids = f.a.baseTree()
	}
	return f.period, f.ids
}

// name restituisce un titolo nuovo: le richieste e i budget di prova non si scontrano.
func (f *financeRegressionEnv) name(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s %d", prefix, f.seq)
}

// user cerca per nome la persona della prima organizzazione o, con foreign, quella dell'altra.
func (f *financeRegressionEnv) user(name string, foreign bool) *user {
	f.t.Helper()
	e := f.a
	if foreign {
		e = f.b
	}
	switch name {
	case "admin":
		return e.admin
	case "fin":
		return e.fin
	case "area":
		return e.area
	case "dev":
		return e.dev
	case "infra":
		return e.infra
	case "mk":
		return e.mk
	case "pm":
		return e.pm
	case "sponsor":
		return e.sponsor
	case "team":
		return e.team
	case "auditor":
		if foreign {
			f.t.Fatal("l'auditor c'è solo nella prima organizzazione")
		}
		return f.auditor
	}
	f.t.Fatalf("persona sconosciuta %q", name)
	return nil
}

// draftBudget crea una richiesta e un budget in bozza (10.000 €, un solo passo di approvazione).
func (f *financeRegressionEnv) draftBudget() (key, id string) {
	f.t.Helper()
	f.base()
	key, _ = f.a.request(f.name("Richiesta di prova"))
	b := f.a.newBudget(key, f.a.categories()["CONS"], 1_000_000, nil)
	return key, b["id"].(string)
}

// budgetOf rilegge un budget come la finanza.
func (f *financeRegressionEnv) budgetOf(id string) map[string]any {
	f.t.Helper()
	return f.a.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)
}

// financeFingerprintTables sono le tabelle con tenant_id che la finanza può toccare, direttamente o per effetto
// (richieste di approvazione, elementi, registro, notifiche): lette una volta dal catalogo del database.
var (
	financeFingerprintOnce   sync.Once
	financeFingerprintTables []string
)

const financeFingerprintPattern = `^(org_unit|allocation_|budget_|budgets$|cost_|exchange_|fiscal_|funding_|import_|rates$|work_logs$|finance_|ev_|approval_|audit_log$|elements$|ext_demand$|activities$|notifications$|project_budget)`

func (f *financeRegressionEnv) tables() []string {
	f.t.Helper()
	financeFingerprintOnce.Do(func() {
		rows, err := f.a.d.Owner.Query(context.Background(), `select c.table_name from information_schema.columns c
			join information_schema.tables t on t.table_schema = c.table_schema and t.table_name = c.table_name
			where c.table_schema = 'public' and c.column_name = 'tenant_id' and t.table_type = 'BASE TABLE'
			  and c.table_name ~ $1 order by 1`, financeFingerprintPattern)
		if err != nil {
			f.t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				f.t.Fatal(err)
			}
			financeFingerprintTables = append(financeFingerprintTables, n)
		}
	})
	if len(financeFingerprintTables) < 15 {
		f.t.Fatalf("tabelle dell'impronta troppo poche: %v", financeFingerprintTables)
	}
	return financeFingerprintTables
}

// fingerprint è l'impronta (righe e contenuto) di tutte le tabelle della finanza di un'organizzazione.
func (f *financeRegressionEnv) fingerprint(e *budgetEnv) map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for _, tb := range f.tables() {
		var v string
		if err := e.d.Owner.QueryRow(context.Background(), fmt.Sprintf(
			`select count(*)::text || ':' || coalesce(md5(string_agg(t::text, '|' order by t::text)), '') from public.%s t where tenant_id = $1`, tb),
			e.tenantID).Scan(&v); err != nil {
			f.t.Fatalf("impronta di %s: %v", tb, err)
		}
		out[tb] = v
	}
	return out
}

// diff elenca le tabelle che differiscono fra due impronte.
func financeRegressionDiff(before, after map[string]string) []string {
	var out []string
	for tb, v := range before {
		if after[tb] != v {
			out = append(out, tb+" ("+strings.SplitN(v, ":", 2)[0]+" → "+strings.SplitN(after[tb], ":", 2)[0]+" righe)")
		}
	}
	sort.Strings(out)
	return out
}

func (f *financeRegressionEnv) mustSame(label string, e *budgetEnv, before map[string]string) {
	f.t.Helper()
	if d := financeRegressionDiff(before, f.fingerprint(e)); len(d) > 0 {
		f.t.Fatalf("%s: il database è cambiato: %v", label, d)
	}
}

// expect fa la chiamata e segnala (senza fermare la prova padre) uno stato diverso da quello atteso.
func (f *financeRegressionEnv) expect(label string, u *user, method, path string, body any, want int) bool {
	f.t.Helper()
	r := u.doRaw(method, path, body)
	if r.status != want {
		f.t.Errorf("%s: %s %s: stato %d, atteso %d: %s", label, method, path, r.status, want, r.body)
		return false
	}
	return true
}

// financeRegressionDenial è una persona senza permesso e lo stato che deve ricevere (403 se non indicato).
type financeRegressionDenial struct {
	who    string
	status int
}

// financeRegressionCall è una rotta che scrive, già preparata con i dati della prima organizzazione.
type financeRegressionCall struct {
	method, path string
	body         any
	status       int                       // esito di chi può
	who          string                    // chi può (predefinito: fin)
	denied       []financeRegressionDenial // persone della stessa organizzazione senza il permesso
	// foreign è lo stato che riceve la stessa persona dell'altra organizzazione (404 se non indicato). Un 2xx vale per le
	// rotte che non citano nulla della prima organizzazione: la prova guarda che la prima non cambi.
	foreign     int
	foreignBody any
	readOnly    bool // anteprima: nemmeno chi può cambia qualcosa
	verify      func()
}

type financeRegressionCase struct {
	route   string
	prepare func(f *financeRegressionEnv) financeRegressionCall
}

func (c *financeRegressionCall) defaults() {
	if c.who == "" {
		c.who = "fin"
	}
	if c.foreign == 0 {
		c.foreign = http.StatusNotFound
	}
	if c.foreignBody == nil {
		c.foreignBody = c.body
	}
}

// financeRegressionAllowed: chi ha il permesso riesce, l'effetto si rilegge e il database cambia (o no, per le anteprime).
func financeRegressionAllowed(t *testing.T, cases []financeRegressionCase) {
	f := newFinanceRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			f.t = t
			call := c.prepare(f)
			call.defaults()
			before := f.fingerprint(f.a)
			if !f.expect(call.who, f.user(call.who, false), call.method, call.path, call.body, call.status) {
				return
			}
			after := f.fingerprint(f.a)
			changed := len(financeRegressionDiff(before, after)) > 0
			if call.readOnly && changed {
				t.Fatalf("l'anteprima ha scritto: %v", financeRegressionDiff(before, after))
			}
			if !call.readOnly && !changed {
				t.Fatal("la rotta ha risposto bene ma il database non è cambiato")
			}
			if call.verify != nil {
				call.verify()
			}
		})
	}
}

// financeRegressionDenied: chi non ha il permesso riceve il diniego e il database non cambia.
func financeRegressionDenied(t *testing.T, cases []financeRegressionCase) {
	f := newFinanceRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			f.t = t
			call := c.prepare(f)
			call.defaults()
			if len(call.denied) == 0 {
				t.Fatal("nessuna persona senza permesso indicata")
			}
			for _, d := range call.denied {
				if d.status == 0 {
					d.status = http.StatusForbidden
				}
				before := f.fingerprint(f.a)
				f.expect(d.who, f.user(d.who, false), call.method, call.path, call.body, d.status)
				f.mustSame(d.who, f.a, before)
			}
		})
	}
}

// financeRegressionIsolated: la stessa persona dell'altra organizzazione, con gli identificativi della prima, non
// tocca niente nella prima.
func financeRegressionIsolated(t *testing.T, cases []financeRegressionCase) {
	f := newFinanceRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			f.t = t
			call := c.prepare(f)
			call.defaults()
			beforeA, beforeB := f.fingerprint(f.a), f.fingerprint(f.b)
			f.expect("altra organizzazione, "+call.who, f.user(call.who, true), call.method, call.path, call.foreignBody, call.foreign)
			f.mustSame("prima organizzazione", f.a, beforeA)
			if call.foreign >= 300 {
				f.mustSame("seconda organizzazione", f.b, beforeB)
			}
		})
	}
}

var financeRegressionRoute = regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /[^"]+)"`)

// financeRegressionCovered elenca i casi delle tabelle e le eccezioni motivate.
func financeRegressionCovered(groups ...[]financeRegressionCase) map[string]bool {
	out := map[string]bool{}
	for _, g := range groups {
		for _, c := range g {
			out[c.route] = true
		}
	}
	return out
}

// financeRegressionExceptions sono le rotte che scrivono senza le tre prove, con il motivo.
var financeRegressionExceptions = map[string]string{}

// TestRegressionFinanceCoversWritingRoutes: ogni rotta che scrive di internal/api/finance ha le tre prove o
// un'eccezione motivata; una rotta nuova senza prove fa fallire la suite.
func TestRegressionFinanceCoversWritingRoutes(t *testing.T) {
	covered := financeRegressionCovered(financeRegressionBudgetCases, financeRegressionAllocationCases,
		financeRegressionClosingCases, financeRegressionCostCases, financeRegressionStructureCases)
	root := filepath.Join("..", "api", "finance")
	routes := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range financeRegressionRoute.FindAllStringSubmatch(string(src), -1) {
			routes[m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) < 40 {
		t.Fatalf("rotte trovate troppo poche (%d): la lettura dei sorgenti non funziona", len(routes))
	}
	var missing []string
	for r := range routes {
		if !covered[r] && financeRegressionExceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza le tre prove né un'eccezione motivata:\n  %s", strings.Join(missing, "\n  "))
	}
	for r := range covered {
		if !routes[r] {
			t.Errorf("il caso %q non corrisponde a nessuna rotta registrata", r)
		}
		if financeRegressionExceptions[r] != "" {
			t.Errorf("la rotta %q è sia nei casi sia nelle eccezioni", r)
		}
	}
	for r := range financeRegressionExceptions {
		if !routes[r] {
			t.Errorf("l'eccezione %q non corrisponde a nessuna rotta registrata", r)
		}
	}
}
