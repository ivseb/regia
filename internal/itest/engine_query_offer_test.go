//go:build devtools

package itest

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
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
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Ciò che l'interfaccia offre contro ciò che il server accetta. L'interfaccia costruisce intestazioni
// ordinabili e filtri dall'elenco di GET /api/v1/query/fields: qui, per ogni tipo di elemento e ogni campo di
// quell'elenco, l'ordinamento e i filtri proposti devono funzionare e dare il risultato giusto.

const offerRows = 8 // elementi per tipo: più di due pagine da tre

// offerEnv è un'organizzazione completa con, per ogni tipo, righe dai valori sparsi e noti.
type offerEnv struct {
	t     *testing.T
	d     *db.DB
	tid   string
	admin *user
	rows  map[string][]*offerRow // per chiave del tipo
}

// offerRow è un elemento con il valore atteso di ogni campo ordinabile (assente = vuoto).
type offerRow struct {
	id, key string
	vals    map[string]float64
	opts    map[string]string // nome dell'opzione o della fase, per i filtri a elenco
}

type offerType struct {
	id, key, set string
	states       []offerOption
	fields       []offerField
}
type offerOption struct{ id, name string }
type offerField struct {
	id, key, dataType string
	options           []offerOption
}

// Testi in ordine alfabetico per una persona: maiuscole e accenti non contano.
var offerTexts = []string{"abete", "Àncora", "barca", "Cedro", "énergia", "Faro", "ùltimo", "Zeta"}

// offerOrder mescola i valori rispetto all'ordine di inserimento.
var offerOrder = []int{5, 0, 7, 2, 6, 1, 4, 3}

func newOfferEnv(t *testing.T) *offerEnv {
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	slug := strings.ReplaceAll("offer-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Ordinamenti e filtri", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: api.Provisioners(),
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &offerEnv{t: t, d: d, tid: ten.TenantID, rows: map[string][]*offerRow{}}
	if err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error { return e.seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	return e
}

func (e *offerEnv) seed(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", e.tid); err != nil {
		return err
	}
	if err := e.addFields(ctx, tx); err != nil {
		return err
	}
	types, err := e.types(ctx, tx)
	if err != nil {
		return err
	}
	var space string
	if err := tx.QueryRow(ctx, "select id::text from spaces where tenant_id = $1 order by key limit 1", e.tid).Scan(&space); err != nil {
		return err
	}
	for ti, ty := range types {
		for i := range offerRows {
			if err := e.addElement(ctx, tx, space, ty, ti, i); err != nil {
				return fmt.Errorf("%s, riga %d: %w", ty.key, i, err)
			}
		}
	}
	return e.addModuleDates(ctx, tx)
}

// addFields dà alle richieste un campo personalizzato per ogni tipo di dato, più due con la chiave che è già
// il nome di un altro campo: «scadenza» (di un modulo) e «stato» (di sistema).
func (e *offerEnv) addFields(ctx context.Context, tx pgx.Tx) error {
	set := db.NewID()
	if _, err := tx.Exec(ctx, "insert into option_sets (tenant_id, id, name, kind) values ($1, $2, 'Esiti di prova', 'enum')", e.tid, set); err != nil {
		return err
	}
	for i, n := range []string{"Positivo", "Nessuno", "Da rifare", "Chiuso"} {
		if _, err := tx.Exec(ctx, "insert into options (tenant_id, option_set_id, name, ordinal) values ($1, $2, $3, $4)", e.tid, set, n, i); err != nil {
			return err
		}
	}
	for i, f := range [][2]string{{"scadenza", "date"}, {"stato", "decimal"}, {"prova_testo", "string"}, {"prova_numero", "integer"}, {"prova_importo", "money"},
		{"prova_durata", "duration"}, {"prova_giorno", "date"}, {"prova_ora", "datetime"}, {"prova_conferma", "boolean"}, {"prova_esito", "enum"}} {
		var opt any
		if f[1] == "enum" {
			opt = set
		}
		id := db.NewID()
		if _, err := tx.Exec(ctx, "insert into field_defs (tenant_id, id, key, name, data_type, option_set_id) values ($1, $2, $3, $4, $5, $6)",
			e.tid, id, f[0], "Campo "+f[0], f[1], opt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into type_fields (tenant_id, type_id, field_id, ordinal)
			select $1, id, $2, $3 from element_types where tenant_id = $1 and key = 'business_request'`, e.tid, id, 100+i); err != nil {
			return err
		}
	}
	return nil
}

func (e *offerEnv) types(ctx context.Context, tx pgx.Tx) ([]offerType, error) {
	rows, err := tx.Query(ctx, "select id::text, key, coalesce(state_set_id::text, '') from element_types where tenant_id = $1 and archived_at is null order by key", e.tid)
	if err != nil {
		return nil, err
	}
	types, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (offerType, error) {
		var ty offerType
		return ty, r.Scan(&ty.id, &ty.key, &ty.set)
	})
	if err != nil {
		return nil, err
	}
	for i := range types {
		ty := &types[i]
		if ty.states, err = e.options(ctx, tx, ty.set); err != nil {
			return nil, err
		}
		frows, err := tx.Query(ctx, `select distinct f.id::text, f.key, f.data_type, coalesce(f.option_set_id::text, '') from type_fields tf
			join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
			where tf.tenant_id = $1 and tf.type_id = $2 and tf.space_id is null order by 2`, e.tid, ty.id)
		if err != nil {
			return nil, err
		}
		var sets []string
		ty.fields, err = pgx.CollectRows(frows, func(r pgx.CollectableRow) (offerField, error) {
			var f offerField
			var set string
			err := r.Scan(&f.id, &f.key, &f.dataType, &set)
			sets = append(sets, set)
			return f, err
		})
		if err != nil {
			return nil, err
		}
		for j := range ty.fields {
			if ty.fields[j].options, err = e.options(ctx, tx, sets[j]); err != nil {
				return nil, err
			}
		}
	}
	return types, nil
}

func (e *offerEnv) options(ctx context.Context, tx pgx.Tx, set string) ([]offerOption, error) {
	if set == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, "select id::text, name from options where option_set_id = $1 order by ordinal, lower(name), id", set)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (offerOption, error) {
		var o offerOption
		return o, r.Scan(&o.id, &o.name)
	})
}

// addElement inserisce la riga i del tipo: ogni terza riga è senza valori facoltativi.
func (e *offerEnv) addElement(ctx context.Context, tx pgx.Tx, space string, ty offerType, ti, i int) error {
	n := offerOrder[i]
	day := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC).AddDate(0, 0, n)
	r := &offerRow{id: db.NewID(), vals: map[string]float64{}, opts: map[string]string{}}
	var state, start, due, resolved any
	if i%3 != 2 {
		start, due, resolved = day, day.AddDate(0, 1, 0), day.AddDate(0, 2, 0)
		r.vals["start"], r.vals["end"], r.vals["resolved"] = float64(n), float64(n), float64(n)
		if len(ty.states) > 0 {
			k := n % len(ty.states)
			state, r.vals["state"], r.opts["state"] = ty.states[k].id, float64(k), ty.states[k].name
		}
	}
	// Numeri che in ordine alfabetico si mescolerebbero (9, 10, 11…); la chiave la assegna il database.
	err := tx.QueryRow(ctx, `insert into elements (tenant_id, id, space_id, type_id, number, title, state_id, start_at, due_at, resolved_at, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) returning ref`, e.tid, r.id, space, ty.id, 7000+ti*100+i, offerTexts[n], state, start, due, resolved,
		day.AddDate(0, 3, 0), day.AddDate(0, 4, 0)).Scan(&r.key)
	if err != nil {
		return err
	}
	r.vals["title"], r.vals["created"], r.vals["updated"] = float64(n), float64(n), float64(n)
	r.vals["key"], r.vals["number"] = float64(i), float64(i)
	e.rows[ty.key] = append(e.rows[ty.key], r)
	if i%3 == 2 {
		return nil
	}
	for _, f := range ty.fields {
		if err := e.addValue(ctx, tx, r, f, n, day); err != nil {
			return fmt.Errorf("campo %s: %w", f.key, err)
		}
	}
	return nil
}

func (e *offerEnv) addValue(ctx context.Context, tx pgx.Tx, r *offerRow, f offerField, n int, day time.Time) error {
	var col string
	var v any
	rank := float64(n)
	switch f.dataType {
	case "string", "text", "url":
		col, v = "v_text", offerTexts[n]
	case "integer", "decimal", "money", "duration":
		col, v = "v_num", n*15
	case "boolean":
		col, v, rank = "v_num", n%2, float64(n%2)
	case "date", "datetime":
		col, v = "v_ts", day
	case "enum", "version":
		if len(f.options) == 0 {
			return nil
		}
		o := f.options[n%len(f.options)]
		col, v, rank = "v_ref", o.id, float64(n%len(f.options))
		r.opts[customID(f.key)] = o.name
	default: // persone, gruppi, elementi e campi calcolati: non si ordinano, i filtri hanno le loro prove
		return nil
	}
	r.vals[customID(f.key)] = rank
	_, err := tx.Exec(ctx, "insert into element_values (tenant_id, element_id, field_id, ord, "+col+") values ($1, $2, $3, 0, $4)", e.tid, r.id, f.id, v)
	return err
}

// customID distingue un campo personalizzato da uno di sistema o di modulo con la stessa chiave.
func customID(key string) string { return "custom:" + key }

// addModuleDates riempie le date dei moduli; un'applicazione ha due vulnerabilità e conta la prima scadenza.
func (e *offerEnv) addModuleDates(ctx context.Context, tx pgx.Tx) error {
	// Solo le date contano: i legami con tipi di valutazione e modelli non servono.
	if _, err := tx.Exec(ctx, "set local session_replication_role = replica"); err != nil {
		return err
	}
	for _, m := range []struct {
		typeKey string
		fields  []string
		sql     string
	}{
		{"business_request", []string{"deadline", "desired"}, "insert into ext_demand (tenant_id, element_id, regulatory_deadline, desired_date) values ($1, $2, $3::date, $3::date)"},
		{"business_request", []string{"next_report"}, "insert into status_report_schedules (tenant_id, element_id, next_due) values ($1, $2, $3::date)"},
		{"review", []string{"sla_due"}, `insert into ext_review (tenant_id, element_id, review_type_id, unit_id, template_id, request_id, mandatory, stage, due_on)
			values ($1, $2, gen_random_uuid(), gen_random_uuid(), gen_random_uuid(), gen_random_uuid(), true, 'exam', $3::date)`},
		{"application", []string{"vuln_due"}, `insert into findings (tenant_id, fingerprint, source, severity, application_element_id, due_at)
			values ($1, gen_random_uuid()::text, 'prova', 'high', $2, $3::date), ($1, gen_random_uuid()::text, 'prova', 'high', $2, $3::date + 90)`},
		{"page", []string{"revisione"}, "insert into kb_pages (tenant_id, element_id, controlled, next_review) values ($1, $2, true, $3::date)"},
	} {
		if len(e.rows[m.typeKey]) == 0 {
			return fmt.Errorf("il tipo %s non c'è: la prova non copre %v", m.typeKey, m.fields)
		}
		for i, r := range e.rows[m.typeKey] {
			if i%3 == 2 {
				continue
			}
			if _, err := tx.Exec(ctx, m.sql, e.tid, r.id, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, offerOrder[i])); err != nil {
				return fmt.Errorf("%v: %w", m.fields, err)
			}
			for _, f := range m.fields {
				r.vals[f] = float64(offerOrder[i])
			}
		}
	}
	return nil
}

// offered legge l'elenco da cui l'interfaccia costruisce intestazioni e filtri.
func (e *offerEnv) offered() []map[string]any {
	var out []map[string]any
	for _, f := range e.admin.do("GET", "/api/v1/query/fields", nil, http.StatusOK)["items"].([]any) {
		out = append(out, f.(map[string]any))
	}
	return out
}

// fieldID è la chiave del campo nelle mappe dei valori attesi.
func fieldID(f map[string]any) string {
	if f["source"] == "custom" {
		return customID(f["key"].(string))
	}
	return f["key"].(string)
}

func appliesTo(f map[string]any, typeKey string) bool {
	types, _ := f["types"].([]any)
	return len(types) == 0 && f["source"] != "custom" || slices.Contains(types, any(typeKey))
}

// pages legge tutte le pagine di una query e fallisce se una riga si ripete.
func (e *offerEnv) pages(q string, limit int) []string {
	e.t.Helper()
	var out []string
	base := "/api/v1/elements?limit=" + itoa(limit) + "&q=" + url.QueryEscape(q)
	for path := base; ; {
		res := e.admin.do("GET", path, nil, http.StatusOK)
		for _, it := range res["items"].([]any) {
			out = append(out, it.(map[string]any)["key"].(string))
		}
		next, _ := res["next"].(string)
		if next == "" || len(out) > 10*offerRows {
			break
		}
		path = base + "&cursor=" + url.QueryEscape(next)
	}
	if sorted := slices.Sorted(slices.Values(out)); len(slices.Compact(sorted)) != len(out) {
		e.t.Errorf("%q a pagine da %d: righe ripetute %v", q, limit, out)
	}
	return out
}

// expected sono le chiavi nell'ordine atteso a gruppi di pari valore; l'ultimo gruppo è «senza valore».
func expected(rows []*offerRow, field string, asc bool) [][]string {
	groups := map[float64][]string{}
	var empty []string
	for _, r := range rows {
		if v, ok := r.vals[field]; ok {
			groups[v] = append(groups[v], r.key)
		} else {
			empty = append(empty, r.key)
		}
	}
	var out [][]string
	for v := range groups {
		out = append(out, []string{fmt.Sprintf("%09.1f", v)})
	}
	slices.SortFunc(out, func(a, b []string) int {
		if asc {
			return cmp.Compare(a[0], b[0])
		}
		return cmp.Compare(b[0], a[0])
	})
	for i := range out {
		for v, keys := range groups {
			if fmt.Sprintf("%09.1f", v) == out[i][0] {
				out[i] = keys
			}
		}
	}
	return append(out, empty)
}

func (e *offerEnv) checkOrder(q string, got []string, want [][]string) {
	e.t.Helper()
	at := 0
	for _, group := range want {
		end := at + len(group)
		if end > len(got) {
			e.t.Errorf("%q: %d righe, attese di più: %v", q, len(got), got)
			return
		}
		a, b := slices.Sorted(slices.Values(got[at:end])), slices.Sorted(slices.Values(group))
		if !slices.Equal(a, b) {
			e.t.Errorf("%q: ordine %v, atteso a gruppi %v", q, got, want)
			return
		}
		at = end
	}
	if at != len(got) {
		e.t.Errorf("%q: %d righe, attese %d", q, len(got), at)
	}
}

func TestOfferedSortsAndFilters(t *testing.T) {
	e := newOfferEnv(t)
	t.Run("every sort", func(t *testing.T) { e.t = t; checkEverySort(t, e) })
	t.Run("every filter", func(t *testing.T) { e.t = t; checkEveryFilter(e) })
	t.Run("unsortable field", func(t *testing.T) { checkUnsortable(t, e) })
	t.Run("queries written in the interface", func(t *testing.T) { e.t = t; checkInterfaceQueries(t, e) })
	t.Run("typed filter values", func(t *testing.T) { e.t = t; checkTypedValues(t, e) })
}

func checkEverySort(t *testing.T, e *offerEnv) {
	checked := map[string]bool{}
	fields, n := e.offered(), 0
	for typeKey, rows := range e.rows {
		for _, f := range fields {
			if f["sortable"] != true || !appliesTo(f, typeKey) {
				continue
			}
			id := fieldID(f)
			checked[id] = true
			n++
			for _, dir := range []string{"asc", "desc"} {
				q := "tipo: " + typeKey + " ordina per: " + f["name"].(string) + " " + dir
				want := expected(rows, id, dir == "asc")
				e.checkOrder(q, e.pages(q, 3), want)
			}
		}
	}
	for _, id := range []string{"deadline", "desired", "next_report", "sla_due", "vuln_due", "revisione", "custom:scadenza", "custom:stato", "custom:prova_ora", "state", "key"} {
		if !checked[id] {
			t.Errorf("%s non risulta ordinabile: l'intestazione non si potrebbe premere", id)
		}
	}
	t.Logf("%d ordinamenti provati su %d tipi", n, len(e.rows))
}

// Le query scritte nel codice dell'interfaccia: l'elenco di partenza di ogni lista e le scelte rapide per le date.
func checkInterfaceQueries(t *testing.T, e *offerEnv) {
	lists := interfaceStrings(t, "lists.ts", `baseQuery: "([^"]+)"`)
	if len(lists) < 9 {
		t.Fatalf("elenchi letti dall'interfaccia: %v", lists)
	}
	for _, q := range lists {
		for typeKey, rows := range e.rows {
			if strings.HasPrefix(q, "tipo: "+typeKey+" ordina") && len(e.pages(q, 3)) != len(rows) {
				t.Errorf("%q non mostra tutti gli elementi del tipo", q)
			}
		}
		e.admin.do("GET", "/api/v1/elements?q="+url.QueryEscape(q), nil, http.StatusOK)
	}
	presets := interfaceStrings(t, "FilterChips.tsx", `\{ value: "([^"]+)", label: "views\.preset`)
	if len(presets) < 9 {
		t.Fatalf("scelte rapide lette dall'interfaccia: %v", presets)
	}
	for _, f := range e.offered() {
		if f["kind"] != "date" || !appliesTo(f, "business_request") {
			continue
		}
		base, name := "tipo: business_request ", f["name"].(string)
		for _, p := range presets {
			if f["nullable"] != true && (p == "vuoto" || p == "presente") {
				continue // l'interfaccia le propone solo dove la data può mancare
			}
			in, out := e.pages(base+name+": "+p, 50), e.pages(base+"-"+name+": "+p, 50)
			if len(in)+len(out) != len(e.rows["business_request"]) {
				t.Errorf("%s: %s: %d righe, con «Escludi» %d", name, p, len(in), len(out))
			}
		}
	}
}

// interfaceStrings estrae da un file delle liste i testi che la pagina manda al server.
func interfaceStrings(t *testing.T, file, pattern string) []string {
	t.Helper()
	b, err := os.ReadFile("../../web/src/views/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(b), -1) {
		out = append(out, m[1])
	}
	return out
}

// Ciò che una persona scrive nel pannello di un filtro, nella forma in cui l'interfaccia lo manda.
func checkTypedValues(t *testing.T, e *offerEnv) {
	all := e.rows["business_request"]
	for _, c := range []struct {
		clause, field string
		want          func(rank float64) bool
	}{
		// La durata della riga vale 15 minuti per il suo posto nell'ordine.
		{"prova_durata: 1h15m", "custom:prova_durata", func(n float64) bool { return n == 5 }},
		{"prova_durata: >1h", "custom:prova_durata", func(n float64) bool { return n > 4 }},
		{"prova_durata: 30m..1h", "custom:prova_durata", func(n float64) bool { return n >= 2 && n <= 4 }},
		{"prova_importo: 30..60", "custom:prova_importo", func(n float64) bool { return n >= 2 && n <= 4 }},
		{"prova_importo: >=75", "custom:prova_importo", func(n float64) bool { return n >= 5 }},
		{"prova_testo: *ENERG*", "custom:prova_testo", func(n float64) bool { return n == 4 }},
		{"prova_testo: *e*", "custom:prova_testo", func(n float64) bool { return slices.Contains([]float64{0, 3, 4, 7}, n) }},
		{"prova_giorno: 2026-03-03..2026-03-05", "custom:prova_giorno", func(n float64) bool { return n >= 2 && n <= 4 }},
	} {
		var want []string
		for _, r := range all {
			if n, ok := r.vals[c.field]; ok && c.want(n) {
				want = append(want, r.key)
			}
		}
		slices.Sort(want)
		got := e.pages("tipo: business_request "+c.clause, 50)
		if slices.Sort(got); len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: %v, attesi %v", c.clause, got, want)
		}
	}
}

// Un campo che non si ordina lo dice con il suo nome e in poche parole, senza elencare chiavi interne.
func checkUnsortable(t *testing.T, e *offerEnv) {
	for _, q := range []string{"ordina per: assegnatario", "ordina per: inventato asc", "ordina per: team desc"} {
		r := e.admin.do("GET", "/api/v1/elements?q="+url.QueryEscape(q), nil, http.StatusUnprocessableEntity)
		detail := r["detail"].(string)
		if r["code"] != "query.unsortable" || len(detail) > 140 || strings.Contains(detail, "_") || strings.Contains(detail, "posizione") {
			t.Errorf("%q: %v", q, r)
		}
	}
}

// Ogni valore che il server propone per un filtro è accettato, e con «Escludi» prende esattamente il resto.
func checkEveryFilter(e *offerEnv) {
	fields, n := e.offered(), 0
	for typeKey, rows := range e.rows {
		for _, f := range fields {
			types, _ := f["types"].([]any)
			// I campi validi per tutti i tipi, fase a parte, si provano una volta sola.
			if !appliesTo(f, typeKey) || f["key"] == "title" || len(types) == 0 && f["key"] != "state" && typeKey != "business_request" {
				continue
			}
			n++
			e.checkFilter(typeKey, rows, f)
		}
	}
	e.t.Logf("%d filtri provati su %d tipi", n, len(e.rows))
}

func (e *offerEnv) checkFilter(typeKey string, rows []*offerRow, f map[string]any) {
	e.t.Helper()
	base, name := "tipo: "+typeKey+" ", f["name"].(string)
	probe := base + name + ": "
	s := e.admin.do("GET", "/api/v1/query/suggest?q="+url.QueryEscape(probe)+"&pos="+itoa(len([]rune(probe))), nil, http.StatusOK)
	if s["context"] != "value" {
		e.t.Errorf("%q: nessuna proposta di valori (%v)", probe, s["context"])
		return
	}
	for _, it := range s["items"].([]any) {
		sg := it.(map[string]any)
		if sg["kind"] == "operator" {
			continue
		}
		value := strings.TrimSpace(sg["insert"].(string))
		in, out := e.pages(base+name+": "+value, 50), e.pages(base+"-"+name+": "+value, 50)
		if len(in)+len(out) != len(rows) {
			e.t.Errorf("%s%s: %s: %d righe, con «Escludi» %d, in tutto %d", base, name, value, len(in), len(out), len(rows))
		}
		if want, ok := expectedFilter(rows, fieldID(f), sg); ok && !slices.Equal(slices.Sorted(slices.Values(in)), want) {
			e.t.Errorf("%s%s: %s: %v, attesi %v", base, name, value, in, want)
		}
	}
}

// expectedFilter: gli elementi con quell'opzione o fase, quelli con e senza valore.
func expectedFilter(rows []*offerRow, field string, sg map[string]any) ([]string, bool) {
	known := false
	want := []string{}
	for _, r := range rows {
		_, has := r.vals[field]
		name, isOption := r.opts[field]
		known = known || has
		switch {
		case sg["kind"] == "keyword" && sg["label"] == "vuoto" && !has,
			sg["kind"] == "keyword" && sg["label"] == "presente" && has,
			sg["kind"] == "value" && isOption && name == sg["label"]:
			want = append(want, r.key)
		}
	}
	slices.Sort(want)
	label := sg["label"]
	return want, known && (sg["kind"] == "value" && hasOptions(rows, field) || label == "vuoto" || label == "presente")
}

func hasOptions(rows []*offerRow, field string) bool {
	return slices.ContainsFunc(rows, func(r *offerRow) bool { return r.opts[field] != "" })
}
