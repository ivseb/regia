// Package scenarios riempie un'organizzazione d'esempio con le situazioni che il DevSecOps deve far vedere:
// ambienti su versioni diverse, una pull request con vulnerabilità nuove, Renovate con una proposta pronta e una
// bloccata, una correzione urgente mai tornata indietro, un rilascio con tre componenti, una versione approvata e
// non installata, uno store che deve dire di sì, software di terze parti, un ambiente temporaneo dimenticato.
//
// I dati passano dagli stessi eventi delle pipeline. Le date sono contate da adesso: rifacendo il caricamento gli
// esempi tornano freschi. Nomi, aziende e vulnerabilità sono inventati.
package scenarios

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
)

// app è un'applicazione d'esempio con un solo servizio, o un componente di un prodotto con più servizi.
type app struct {
	service, code, name, team, supplier string
	criticality, provider               string
	third                               bool
}

var apps = []app{
	{"web-spedizioni", "SPED", "Spedizioni online", "Team Canali", "", "alta", "github", false},
	{"api-spedizioni", "SPED", "Spedizioni online", "Team Canali", "", "alta", "github", false},
	{"motore-tariffe", "SPED", "Spedizioni online", "Team Canali", "", "alta", "github", false},
	{"portale-partner", "PARTNER", "Portale partner", "Team Canali", "", "alta", "azure_devops", false},
	{"magazzino-core", "MAG", "Magazzino", "Team Logistica", "Fornitore Beta", "alta", "other", false},
	{"app-corrieri", "CORR", "App corrieri", "Team Campo", "Fornitore Alfa", "media", "gitlab", false},
	{"fatturazione", "FATT", "Fatturazione", "Amministrazione", "", "alta", "", true},
}

// quiet sono le applicazioni senza niente da fare: servono a vedere che chi sta bene non occupa spazio.
var quiet = []struct {
	service, code, name, team, supplier, version string
	third                                        bool
}{
	{"contabilita", "CONT", "Contabilità", "Amministrazione", "", "9.2", true},
	{"paghe", "PAGHE", "Paghe", "Risorse umane", "", "2026.4", true},
	{"turni", "TURNI", "Turni", "Risorse umane", "", "3.1.0", false},
	{"flotta", "FLOTTA", "Flotta", "Team Campo", "Fornitore Alfa", "6.0.2", false},
	{"dogana", "DOGANA", "Dogana", "Team Logistica", "Fornitore Beta", "1.14.0", false},
	{"reclami", "RECL", "Reclami", "Team Canali", "", "2.2.5", false},
	{"firma-digitale", "FIRMA", "Firma digitale", "Amministrazione", "", "7.3", true},
	{"pesatura", "PESA", "Pesatura", "Team Logistica", "Fornitore Beta", "4.0.1", false},
	{"intranet", "INTRA", "Intranet", "Risorse umane", "", "12.1.0", false},
	{"listini", "LISTINI", "Listini", "Team Canali", "", "8.4.0", false},
	{"archivio", "ARCH", "Archivio", "Amministrazione", "", "5.5", true},
}

var envs = []struct {
	name    string
	prod    bool
	ordinal int
	kind    string
}{
	{"integrazione", false, 10, "integration"}, {"collaudo", false, 20, "testing"}, {"prova-interna", false, 25, "testing"}, {"preproduzione", false, 30, "preproduction"},
	{"produzione", true, 50, "production"}, {"produzione-estero", true, 51, "production"}, {"store", true, 52, "production"},
}

type loader struct {
	ctx   context.Context
	tx    pgx.Tx
	s     *devsecops.Service
	actor engine.Actor
	now   time.Time
	svc   map[string]contract.Service
	err   error
	n     int
	cve   int
}

// Load svuota i dati DevSecOps dell'organizzazione e carica gli scenari. Rifiuta un'organizzazione che ha servizi
// suoi: gli scenari non si mescolano ai dati veri.
func Load(ctx context.Context, tx pgx.Tx, s *devsecops.Service, arch *architecture.Service, adminID string, now time.Time) (int, error) {
	names := []string{}
	for _, a := range apps {
		names = append(names, a.service)
	}
	for _, q := range quiet {
		names = append(names, q.service)
	}
	var other string
	err := tx.QueryRow(ctx, "select coalesce((select name from services where tenant_id = app_tenant() and not (name = any($1)) order by name limit 1), '')", names).Scan(&other)
	if err != nil {
		return 0, err
	}
	if other != "" {
		return 0, fmt.Errorf("l'organizzazione ha già il servizio %q: gli scenari si caricano solo in un'organizzazione d'esempio", other)
	}
	for _, t := range []string{"release_certifications", "release_plans", "findings", "vuln_statements", "services", "changes", "environments"} {
		if _, err := tx.Exec(ctx, "delete from "+t+" where tenant_id = app_tenant()"); err != nil {
			return 0, fmt.Errorf("svuoto %s: %w", t, err)
		}
	}
	l := &loader{ctx: ctx, tx: tx, s: s, actor: engine.Actor{MemberID: adminID, Permissions: []string{"*"}}, now: now.UTC().Truncate(time.Minute), svc: map[string]contract.Service{}, cve: 61000}
	real := s.Now
	defer func() { s.Now = real }()
	l.catalog(arch)
	l.assets(arch)
	l.spedizioni()
	l.partner()
	l.magazzino()
	l.corrieri()
	l.fatturazione()
	l.quiet()
	l.together()
	l.certify()
	l.addresses()
	return l.n, l.err
}

func (l *loader) catalog(arch *architecture.Service) {
	var b strings.Builder
	b.WriteString("codice;nome;criticita;team;origine\n")
	seen := map[string]bool{}
	row := func(code, name, crit, team string, third bool) {
		if seen[code] {
			return
		}
		seen[code] = true
		origin := "internal"
		if third {
			origin = "third_party"
		}
		fmt.Fprintf(&b, "%s;%s;%s;%s;%s\n", code, name, crit, team, origin)
	}
	for _, a := range apps {
		row(a.code, a.name, a.criticality, a.team, a.third)
		url := ""
		if a.provider != "" {
			url = "https://git.esempio.test/" + a.service
		}
		l.svc[a.service] = contract.Service{Name: a.service, Application: a.code, Repository: "esempio/" + a.service, Provider: a.provider, URL: url}
		if a.third {
			// Di terze parti: il repository è quello che descrive l'installazione, non il codice del prodotto.
			l.svc[a.service] = contract.Service{Name: a.service, Application: a.code, Repository: "esempio/installazioni", Provider: "gitlab"}
		}
	}
	for _, q := range quiet {
		row(q.code, q.name, "bassa", q.team, q.third)
		sv := contract.Service{Name: q.service, Application: q.code}
		if !q.third {
			sv.Provider, sv.Repository, sv.URL = "gitlab", "esempio/"+q.service, "https://git.esempio.test/"+q.service
		}
		l.svc[q.service] = sv
	}
	rep, err := arch.ImportApplications(l.ctx, l.tx, l.actor, b.String(), false)
	if err == nil && rep.Errors > 0 {
		err = fmt.Errorf("catalogo: %+v", rep.Rows)
	}
	l.fail(err)
	for _, e := range envs {
		l.exec("insert into environments (tenant_id, name, is_production, ordinal, kind) values (app_tenant(), $1, $2, $3, $4)", e.name, e.prod, e.ordinal, e.kind)
	}
	assign := func(code, supplier string) {
		if supplier == "" {
			return
		}
		l.exec("insert into org_units (tenant_id, name, kind, visibility) values (app_tenant(), $1, 'supplier', 'restricted') on conflict do nothing", supplier)
		l.exec(`insert into role_assignments (tenant_id, role_id, holder_unit_id, element_id, valid_from, expires_at, origin)
			select app_tenant(), r.id, s.id, a.element_id, current_date - 60, current_date + 300, 'system'
			from org_units s, ext_application a, roles r
			where s.kind = 'supplier' and s.name = $1 and a.code = $2 and r.key = 'supplier'
			  and not exists (select 1 from role_assignments x where x.role_id = r.id and x.holder_unit_id = s.id and x.element_id = a.element_id
			    and x.revoked_at is null and x.expires_at > current_date + 30)`, supplier, code)
	}
	for _, a := range apps {
		assign(a.code, a.supplier)
	}
	for _, q := range quiet {
		assign(q.code, q.supplier)
	}
}

// assets sono i prodotti come li vede chi li usa: ognuno mette insieme più applicazioni.
func (l *loader) assets(arch *architecture.Service) {
	for _, a := range []struct {
		name, note string
		codes      []string
	}{
		{"Spedire un pacco", "Dal preventivo alla prenotazione: sito, partner e listini.", []string{"SPED", "PARTNER", "LISTINI"}},
		{"Consegnare un pacco", "Dal magazzino al destinatario.", []string{"MAG", "CORR", "FLOTTA", "PESA"}},
	} {
		if l.err != nil {
			return
		}
		list, err := arch.Assets(l.ctx, l.tx)
		l.fail(err)
		id := ""
		for _, x := range list {
			if x.Name == a.name {
				id = x.ID
			}
		}
		if id != "" || l.err != nil {
			continue
		}
		id, err = arch.CreateAsset(l.ctx, l.tx, l.actor, architecture.AssetInput{Name: a.name, Description: a.note, Kind: "service"})
		l.fail(err)
		for _, code := range a.codes {
			if l.err != nil {
				return
			}
			var app string
			l.fail(l.tx.QueryRow(l.ctx, "select element_id::text from ext_application where tenant_id = app_tenant() and code = $1", code).Scan(&app))
			if l.err == nil {
				l.fail(arch.AddComponent(l.ctx, l.tx, l.actor, id, app, "composed_of"))
			}
		}
	}
}

// addresses dà un indirizzo alle installazioni: i siti per il pubblico sono esposti su internet, il resto è interno.
func (l *loader) addresses() {
	l.exec(`update installations i set exposure = case when sv.name in ('web-spedizioni', 'portale-partner') and e.is_production then 'internet' else 'internal' end,
			url = 'https://' || sv.name || case when e.name = 'produzione' then '' else '-' || e.name end || '.esempio.test'
		from services sv, environments e where sv.id = i.service_id and e.id = i.environment_id and i.tenant_id = app_tenant() and sv.name <> 'app-corrieri'`)
}

func (l *loader) fail(err error) {
	if l.err == nil && err != nil {
		l.err = err
	}
}

func (l *loader) exec(q string, args ...any) {
	if l.err == nil {
		_, err := l.tx.Exec(l.ctx, q, args...)
		l.fail(err)
	}
}

func (l *loader) sent(what string, err error) {
	if err != nil {
		l.fail(fmt.Errorf("%s: %w", what, err))
	}
	l.n++
}

// ago è una data passata, in giorni (anche frazioni); in una futura.
func (l *loader) ago(days float64) time.Time {
	return l.now.Add(-time.Duration(days * float64(24*time.Hour)))
}
func (l *loader) in(days float64) *time.Time { t := l.ago(-days); return &t }

// sha è un commit finto ma stabile: lo stesso nome dà sempre lo stesso.
func sha(name string) string {
	h := uint64(14695981039346656037)
	out := ""
	for i := range 3 {
		for _, c := range []byte(name + string(rune('a'+i))) {
			h = (h ^ uint64(c)) * 1099511628211
		}
		out += fmt.Sprintf("%016x", h)
	}
	return out[:40]
}

type branch struct {
	ref, title, target, commit, env string
	number                          int
	bot, def, draft                 bool
	state                           string
	ahead, behind                   int
	opened, last                    float64
}

func (l *loader) branches(svc string, bs ...branch) {
	if l.err != nil {
		return
	}
	set := contract.BranchSet{Service: l.svc[svc]}
	for _, b := range bs {
		x := contract.Branch{Ref: b.ref, Kind: "branch", Title: b.title, Target: b.target, State: "open", Origin: "person", Commit: sha(svc + b.commit), Default: b.def,
			Environment: b.env, At: l.ago(b.last), Number: b.number}
		if b.commit == "" {
			x.Commit = sha(svc + b.ref)
		}
		if b.number > 0 {
			x.Kind, x.URL = "pull_request", fmt.Sprintf("https://git.esempio.test/%s/pull/%d", svc, b.number)
		} else {
			x.URL = "https://git.esempio.test/" + svc + "/tree/" + b.ref
		}
		if b.bot {
			x.Origin = "bot"
		}
		if b.draft {
			x.State = "draft"
		}
		if b.state != "" {
			x.State = b.state
		}
		if !b.def {
			ahead, behind := b.ahead, b.behind
			x.Ahead, x.Behind = &ahead, &behind
		}
		if b.opened > 0 {
			at := l.ago(b.opened)
			x.OpenedAt = &at
		}
		set.Items = append(set.Items, x)
	}
	_, err := l.s.PushBranches(l.ctx, l.tx, l.actor, set)
	l.sent("rami di "+svc, err)
}

// pipeline manda un'esecuzione. Le fasi: «Nome» riuscita, «!Nome» fallita, «>Nome» in corso, «-Nome» non ancora.
func (l *loader) pipeline(svc, ref, target string, days float64, stages ...string) {
	if l.err != nil {
		return
	}
	c := contract.CheckRun{Service: l.svc[svc], Commit: sha(svc + ref), Ref: ref, Target: target, RunID: fmt.Sprintf("%s-%s-%.2f", svc, ref, days), Verdict: "passed", At: l.ago(days),
		URL: "https://git.esempio.test/" + svc + "/pipeline"}
	for _, st := range stages {
		out := "passed"
		switch st[0] {
		case '!':
			out, st, c.Verdict = "failed", st[1:], "failed"
		case '>':
			out, st, c.Status = "running", st[1:], "running"
		case '-':
			out, st = "not_run", st[1:]
		}
		c.Checks = append(c.Checks, contract.CheckResult{Name: checkName(st), Stage: st, Mode: "block", Outcome: out})
	}
	_, err := l.s.PushCheckRun(l.ctx, l.tx, l.actor, c)
	l.sent("pipeline di "+svc+" "+ref, err)
}

// checkName dà il nome del controllo che Regia riconosce a una fase col nome scelto dalla squadra.
func checkName(stage string) string {
	switch strings.ToLower(stage) {
	case "prove", "test", "unit", "collaudo automatico":
		return "test"
	case "analisi", "scan":
		return "cves"
	case "qualità", "lint":
		return "quality"
	case "revisione":
		return "review"
	}
	return strings.ToLower(strings.ReplaceAll(stage, " ", "-"))
}

// vuln è una vulnerabilità inventata.
type vuln struct {
	id, pkg, ver, fix, sev, layer, summary string
	kev                                    bool
}

// vs ne crea n uguali per pacchetto, con identificativi diversi.
func (l *loader) vs(n int, sev, layer, pkg, ver, fix string) []vuln {
	out := make([]vuln, n)
	for i := range out {
		l.cve++
		out[i] = vuln{id: fmt.Sprintf("CVE-2026-%d", l.cve), pkg: pkg, ver: ver, fix: fix, sev: sev, layer: layer}
	}
	return out
}

func join(l ...[]vuln) []vuln {
	var out []vuln
	for _, x := range l {
		out = append(out, x...)
	}
	return out
}

// scan manda un'analisi di una versione (ref comincia con «v») o di un ramo.
func (l *loader) scan(svc, version, branch, target string, days float64, list []vuln) {
	if l.err != nil {
		return
	}
	r := contract.VulnReport{Service: l.svc[svc], Version: version, Branch: branch, Target: target, Scanner: "grype", ScannedAt: l.ago(days), Vulnerabilities: []contract.Vulnerability{}}
	if branch != "" {
		r.Commit = sha(svc + branch)
		if version == "" {
			r.Version = r.Commit[:12]
		}
	}
	for _, v := range list {
		eco := "npm"
		if v.layer == "image" {
			eco = "deb/debian"
		}
		r.Vulnerabilities = append(r.Vulnerabilities, contract.Vulnerability{ID: v.id, Package: v.pkg, Version: v.ver, FixedIn: v.fix, Severity: v.sev, Layer: v.layer, Exploited: v.kev,
			PURL: "pkg:" + eco + "/" + v.pkg + "@" + v.ver, Summary: v.summary, URL: "https://vulnerabilita.esempio.test/" + v.id})
	}
	_, err := l.s.PushVulnReport(l.ctx, l.tx, l.actor, r)
	l.sent("analisi di "+svc+" "+version+branch, err)
}

// history manda le analisi settimanali di una versione, da quando è installata (from giorni fa) all'ultima
// (to giorni fa, esclusa). Le vulnerabilità alte escono a poco a poco, come succede a una versione ferma; le
// critiche restano alla sola ultima analisi, così le scadenze dell'esempio non si spostano.
func (l *loader) history(svc, version string, from, to float64, list []vuln) {
	var days []float64
	for d := from; d > to+1; d -= 7 {
		days = append(days, d)
	}
	var high []vuln
	for _, v := range list {
		if v.sev == "high" {
			high = append(high, v)
		}
	}
	for i, d := range days {
		l.scan(svc, version, "", "", d, high[:len(high)*i/len(days)])
	}
}

// before racconta la versione di prima: installata from giorni fa, sostituita to giorni fa, con le sue
// vulnerabilità note dall'inizio.
func (l *loader) before(svc, version, env, source string, from, to float64, list []vuln) {
	l.deploy(svc, env, version, source, from, healthy)
	l.known(svc, version, from, to, list)
}

// known manda le stesse vulnerabilità a ogni analisi settimanale.
func (l *loader) known(svc, version string, from, to float64, list []vuln) {
	for d := from; d > to+1; d -= 7 {
		l.scan(svc, version, "", "", d, list)
	}
}

func passed(names ...string) []contract.CheckResult {
	out := []contract.CheckResult{}
	for _, n := range names {
		c := contract.CheckResult{Name: n, Mode: "block", Outcome: "passed"}
		if n == "test" {
			c.Summary = "412 passed, 0 failed"
		}
		out = append(out, c)
	}
	return out
}

type release struct {
	version, commit, state, change, title string
	provisional                           bool
	days                                  float64
	approved                              float64 // giorni fa; zero: non approvata
	planned                               *time.Time
	checks                                []contract.CheckResult
	pull                                  int
}

func (l *loader) release(svc string, r release) {
	if l.err != nil {
		return
	}
	x := contract.Release{Service: l.svc[svc], Version: r.version, State: r.state, ChangeNumber: r.change, ChangeTitle: r.title, ChangeProvisional: r.provisional,
		PlannedFor: r.planned, Checks: r.checks, At: l.ago(r.days), Commit: sha(svc + r.commit)}
	if r.commit == "" {
		x.Commit = sha(svc + r.version)
	}
	if r.approved > 0 {
		at := l.ago(r.approved)
		x.ApprovedBy, x.ApprovedAt = "Comitato rilasci", &at
	}
	if r.pull > 0 {
		x.PullRequest = fmt.Sprintf("https://git.esempio.test/%s/pull/%d", svc, r.pull)
	}
	_, err := l.s.PushRelease(l.ctx, l.tx, l.actor, x)
	l.sent("rilascio "+svc+" "+r.version, err)
}

// deploy manda un'installazione; mod la completa.
func (l *loader) deploy(svc, env, version, source string, days float64, mod func(*contract.Deployment)) {
	if l.err != nil {
		return
	}
	d := contract.Deployment{Service: l.svc[svc], Environment: env, Version: version, Status: "succeeded", At: l.ago(days), Source: source, ExternalRef: svc + "/" + env + "/" + version}
	if mod != nil {
		mod(&d)
	}
	_, err := l.s.PushDeployment(l.ctx, l.tx, l.actor, d)
	l.sent("installazione "+svc+" "+version+" in "+env, err)
}

func healthy(d *contract.Deployment) { d.Health = "healthy" }

// alive è il segnale di oggi di chi tiene allineato l'ambiente: la stessa versione gira ancora.
func (l *loader) alive(svc, env string, hours float64) {
	l.exec(`update installations i set signal_at = $3, health = 'healthy' from services s, environments e
		where i.tenant_id = app_tenant() and s.tenant_id = i.tenant_id and s.id = i.service_id and e.tenant_id = i.tenant_id and e.id = i.environment_id and s.name = $1 and e.name = $2`,
		svc, env, l.ago(hours/24))
}

func (l *loader) commits(svc string, n int, from float64) {
	if l.err != nil {
		return
	}
	list := []contract.Commit{}
	for i := range n {
		list = append(list, contract.Commit{Service: l.svc[svc], SHA: sha(fmt.Sprintf("%s-c%d", svc, i)), Message: "Lavoro sul ramo principale", At: l.ago(from * float64(i+1) / float64(n+1))})
	}
	_, err := l.s.PushCommits(l.ctx, l.tx, l.actor, l.svc[svc], list)
	l.sent("commit di "+svc, err)
}

type update struct {
	ref, title, typ, pkg, from, to string
	open                           bool
	number                         int
	days                           float64
}

func (l *loader) updates(svc, eng string, us ...update) {
	if l.err != nil {
		return
	}
	in := devsecops.DependencyUpdatesInput{Service: l.svc[svc], Engine: eng, At: l.ago(0.05), Updates: []devsecops.DependencyUpdateInput{}}
	for _, u := range us {
		x := devsecops.DependencyUpdateInput{Ref: u.ref, Title: u.title, UpdateType: u.typ, State: "pending_approval", OpenedAt: l.ago(u.days),
			Packages: []devsecops.DepPackage{{Name: u.pkg, From: u.from, To: u.to}}}
		if u.open {
			x.State = "open"
			x.URL = fmt.Sprintf("https://git.esempio.test/%s/pull/%d", svc, u.number)
		}
		in.Updates = append(in.Updates, x)
	}
	_, err := l.s.PushDependencyUpdates(l.ctx, l.tx, l.actor, in)
	l.sent("aggiornamenti di "+svc, err)
}

func small(prefix string, names ...string) []update {
	out := []update{}
	for i, n := range names {
		out = append(out, update{ref: prefix + "/" + n, title: "Aggiornamento di " + n, typ: "minor", pkg: n, from: fmt.Sprintf("%d.2.0", i+2), to: fmt.Sprintf("%d.3.1", i+2), days: float64(6 + 3*i)})
	}
	return out
}

func (l *loader) findings(svc, category, scanner, branch string, days float64, fs ...contract.CodeFinding) {
	if l.err != nil {
		return
	}
	if fs == nil {
		fs = []contract.CodeFinding{}
	}
	_, err := l.s.PushCodeScan(l.ctx, l.tx, l.actor, contract.CodeScan{Service: l.svc[svc], Category: category, Scanner: scanner, Branch: branch, Commit: sha(svc + branch),
		ScannedAt: l.ago(days), Findings: fs})
	l.sent("rilievi di "+svc, err)
}

func (l *loader) lifecycle(svc string, st ...contract.Stage) {
	if l.err != nil {
		return
	}
	_, err := l.s.PushLifecycle(l.ctx, l.tx, l.actor, contract.Lifecycle{Service: l.svc[svc], Stages: st})
	l.sent("percorso di "+svc, err)
}

// sbom serve al grafo delle dipendenze e alle licenze: pochi componenti bastano.
func (l *loader) sbom(svc, version string, comps ...string) {
	if l.err != nil {
		return
	}
	list := []map[string]any{}
	for _, c := range comps {
		n, v, _ := strings.Cut(c, "@")
		list = append(list, map[string]any{"type": "library", "name": n, "version": v, "purl": "pkg:npm/" + c})
	}
	raw, _ := json.Marshal(map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": list})
	_, err := l.s.PushSBOM(l.ctx, l.tx, l.actor, contract.SBOM{Service: l.svc[svc], Version: version, Format: "cyclonedx", Document: raw})
	l.sent("componenti di "+svc, err)
}
