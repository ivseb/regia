//go:build devtools

// Ambiente, tabelle e aiuti per le prove di regressione di budget e finanza.

package itest

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"

	"regia/internal/platform/tenant"
)

// financeRegressionNoWrite sono le persone della stessa organizzazione che non scrivono la finanza: chi non ha
// finance.read (modifica elementi, sola lettura, sponsor) e chi la legge soltanto (auditor).
func financeRegressionNoWrite() []financeRegressionDenial {
	return []financeRegressionDenial{{who: "team"}, {who: "sponsor"}, {who: "auditor"}}
}

// nodeAmount legge lo stanziato di un nodo come la finanza.
func (f *financeRegressionEnv) nodeAmount(id string) int64 {
	f.t.Helper()
	return i64(f.a.fin.do("GET", "/api/v1/budget/allocations/"+id, nil, http.StatusOK)["allocated_cents"])
}

// year crea un esercizio nuovo e distinto da quelli già creati (nel futuro, quindi con i periodi in pianificazione) e
// restituisce l'esercizio e il suo primo periodo.
func (f *financeRegressionEnv) year() (fy string, period map[string]any) {
	f.t.Helper()
	f.seq++
	y := 2040 + f.seq
	fy = f.a.fiscalYear(fmt.Sprint(y), fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y), 90_000_000)
	return fy, f.a.periods(fy)[0]
}

// requestKey crea una richiesta nuova e ne restituisce la chiave.
func (f *financeRegressionEnv) requestKey() string {
	f.t.Helper()
	f.base()
	key, _ := f.a.request(f.name("Richiesta dei costi"))
	return key
}

// approvedLine crea un budget approvato e restituisce l'id di una sua riga (per i trasferimenti fra righe).
func (f *financeRegressionEnv) approvedLine(amount int64) string {
	f.t.Helper()
	f.base()
	key := f.a.approvaBudget(f.name("Budget approvato"), f.a.categories()["CONS"], amount)
	items := f.a.fin.do("GET", "/api/v1/finance/budgets?element="+key, nil, http.StatusOK)["items"].([]any)
	b := f.budgetOf(items[0].(map[string]any)["id"].(string))
	return b["lines"].([]any)[0].(map[string]any)["id"].(string)
}

func (f *financeRegressionEnv) unitNames() map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for _, u := range f.a.fin.do("GET", "/api/v1/org/units?archived=1", nil, http.StatusOK)["items"].([]any) {
		m := u.(map[string]any)
		out[m["id"].(string)] = m["name"].(string) + "|" + fmt.Sprint(m["parent_id"])
	}
	return out
}

// periodStatus rilegge lo stato di un periodo come la finanza.
func (f *financeRegressionEnv) periodStatus(fy, id string) string {
	f.t.Helper()
	for _, p := range f.a.periods(fy) {
		if p["id"] == id {
			return p["status"].(string)
		}
	}
	f.t.Fatalf("periodo %s non trovato", id)
	return ""
}

// costBody è una voce di costo valida su una richiesta.
func (f *financeRegressionEnv) costBody(key string) map[string]any {
	return map[string]any{"element": key, "cost_category_id": f.a.categories()["LIC"], "entry_date": "2026-03-01", "amount_cents": 123_400,
		"source": "invoice", "description": "Licenze"}
}

// financeRegressionEnv riunisce due organizzazioni di prova (a e b) e l'albero del budget della prima.
type financeRegressionEnv struct {
	t       *testing.T
	a, b    *budgetEnv
	auditor *user // della prima organizzazione: legge la finanza (finance.read) ma non la scrive
	// albero base di a (creato alla prima richiesta)
	period string
	ids    map[string]string
	next   string // il periodo del 2027, creato alla prima promessa da confermare
	seq    int
}

func (f *financeRegressionEnv) costCount(key string) int {
	f.t.Helper()
	return int(i64(f.a.fin.do("GET", "/api/v1/finance/costs?element="+key, nil, http.StatusOK)["count"]))
}

func (f *financeRegressionEnv) unitMembers(unit string) []any {
	f.t.Helper()
	return f.a.fin.do("GET", "/api/v1/org/units/"+unit+"/members", nil, http.StatusOK)["items"].([]any)
}

func (f *financeRegressionEnv) workLogCount(key string) int {
	f.t.Helper()
	return len(f.a.fin.do("GET", "/api/v1/finance/work-logs?element="+key, nil, http.StatusOK)["items"].([]any))
}

// orgCSV propone una sola unità nuova, con codice e nome distinti a ogni chiamata.
func (f *financeRegressionEnv) orgCSV() string {
	f.seq++
	return fmt.Sprintf("codice;nome;padre;tipo\nIT-N%d;Unità importata %d;IT;reparto\n", f.seq, f.seq)
}

func (f *financeRegressionEnv) openYear() (fy string, period map[string]any) {
	f.t.Helper()
	fy, period = f.year()
	f.a.fin.do("POST", "/api/v1/budget/periods/"+period["id"].(string)+"/open", nil, http.StatusOK)
	return fy, period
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

// roleKey dà una chiave di ruolo nuova: le tariffe dello stesso ruolo non si sovrappongono.
func (f *financeRegressionEnv) roleKey() string {
	return strings.ToLower(strings.ReplaceAll(f.name("ruolo"), " ", "-"))
}

func (f *financeRegressionEnv) projectEV(key string) map[string]any {
	f.t.Helper()
	return f.a.fin.do("GET", "/api/v1/demand/requests/"+key+"/ev", nil, http.StatusOK)
}

func (f *financeRegressionEnv) rateCount() int {
	f.t.Helper()
	return len(f.a.fin.do("GET", "/api/v1/finance/rates", nil, http.StatusOK)["items"].([]any))
}

// base crea una sola volta l'esercizio 2026 con l'albero di partenza della prima organizzazione.
func (f *financeRegressionEnv) base() (string, map[string]string) {
	f.t.Helper()
	if f.ids == nil {
		f.period, f.ids = f.a.baseTree()
	}
	return f.period, f.ids
}

func (f *financeRegressionEnv) newRate() string {
	f.t.Helper()
	f.base()
	return f.a.fin.do("POST", "/api/v1/finance/rates", map[string]any{"role_key": f.roleKey(), "hourly_cents": 5000, "valid_from": "2026-01-01"},
		http.StatusCreated)["id"].(string)
}

// name restituisce un titolo nuovo: le richieste e i budget di prova non si scontrano.
func (f *financeRegressionEnv) name(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s %d", prefix, f.seq)
}

func (f *financeRegressionEnv) newProfile() string {
	f.t.Helper()
	f.base()
	return f.a.fin.do("POST", "/api/v1/finance/import-profiles", map[string]any{"name": f.name("Fatture"), "mapping": financeRegressionImportMapping()},
		http.StatusCreated)["id"].(string)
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

// importCSV ha due righe valide con numeri di fattura nuovi (l'importazione scarta i duplicati).
func (f *financeRegressionEnv) importCSV(key string) string {
	f.seq++
	return fmt.Sprintf("Data;Elemento;Importo;Categoria;Fornitore;Numero\n15/03/2026;%s;1.234,56;CONS;Studio Alfa;F-%d-1\n16/03/2026;%s;500,00;LIC;Beta srl;F-%d-2\n",
		key, f.seq, key, f.seq)
}

// importPreview prepara la prova di un'importazione e restituisce l'identificativo, il file e la richiesta.
func (f *financeRegressionEnv) importPreview() (run, csv, key string) {
	f.t.Helper()
	key = f.requestKey()
	csv = f.importCSV(key)
	run = f.a.fin.do("POST", "/api/v1/finance/imports", map[string]any{"profile_id": f.newProfile(), "file_name": "fatture.csv", "csv": csv},
		http.StatusCreated)["id"].(string)
	return run, csv, key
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

// allocatedIn restituisce lo stanziato del primo nodo del periodo la cui etichetta contiene label.
func (f *financeRegressionEnv) allocatedIn(period, label string) int64 {
	f.t.Helper()
	return f.a.allocated(period, label)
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

// importMapping è la mappatura dei costi con le colonne di un CSV di prova.
func financeRegressionImportMapping() map[string]any {
	return map[string]any{"columns": map[string]string{"Data": "entry_date", "Elemento": "element", "Importo": "amount",
		"Categoria": "category", "Fornitore": "supplier", "Numero": "source_ref"}, "date_format": "GG/MM/AAAA", "decimal": ","}
}

// financeFingerprintTables sono le tabelle con tenant_id che la finanza può toccare, direttamente o per effetto
// (richieste di approvazione, elementi, registro, notifiche): lette una volta dal catalogo del database.
var (
	financeFingerprintOnce   sync.Once
	financeFingerprintTables []string
)

const financeFingerprintPattern = `^(org_unit|allocation_|budget_|budgets$|cost_|exchange_|fiscal_|funding_|import_|rates$|work_logs$|finance_|ev_|approval_|audit_log$|elements$|ext_demand$|activities$|notifications$|project_budget)`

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
