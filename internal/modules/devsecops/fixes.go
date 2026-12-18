package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Correzioni giudicate.
//
// Il correttore manda il resoconto di un tentativo (contract.FixAttempt). Regia non rifà il suo
// lavoro: applica la politica del tenant (FixPolicy), che trasforma strada, controlli prima e
// dopo, prove e copertura in un verdetto verde, giallo o rosso, e ricontrolla da sé ciò che
// può leggere: la scansione della nuova versione (le CVE dichiarate corrette devono sparire,
// nessuna critica o alta nuova) e lo SBOM (le librerie mosse devono essere quelle dichiarate).
// Il giallo e il rosso si firmano (fixdecide.go); finché manca la firma il cancello di rilascio
// ferma quella versione. Regia non avvia mai il rilascio: la produzione passa dal cancello.

// Strade di correzione, dalla più leggera alla più invasiva.
var fixStrategies = []string{"lockfile", "direct", "parent", "base_image", "os_packages", "remove", "major", "override"}

// strategyClass raggruppa le strade per la politica: aggiornamento, nuova major, override.
func strategyClass(s string) string {
	switch s {
	case "major":
		return "major"
	case "override":
		return "override"
	case "":
		return "none"
	}
	return "update"
}

var classRank = map[string]int{"none": 0, "update": 1, "major": 2, "override": 3}

// FixStrategyClasses e FixCriticalities sono gli assi della tabella della politica.
var (
	FixStrategyClasses = []string{"update", "major", "override"}
	FixCriticalities   = []string{"low", "medium", "high", "critical"}
	fixStatuses        = []string{"proposed", "ready", "merged", "released", "failed", "abandoned"}
)

var levelRank = map[string]int{"green": 0, "yellow": 1, "red": 2}

func maxLevel(a, b string) string {
	if levelRank[b] > levelRank[a] {
		return b
	}
	return a
}

// FixPolicy è la politica del verdetto. Matrix: per classe di strada e criticità
// dell'applicazione, il verdetto minimo (le applicazioni senza criticità valgono «medium»).
type FixPolicy struct {
	Matrix map[string]map[string]string `json:"matrix"`
	// MaxCoverageDrop: punti di copertura che si possono perdere; oltre è rosso.
	MaxCoverageDrop float64 `json:"max_coverage_drop"`
	// MaxCodeLinesGreen: righe di codice dell'applicazione cambiate restando verde; oltre è giallo.
	MaxCodeLinesGreen int `json:"max_code_lines_green"`
	// RequireTests: senza prove misurate prima e dopo, almeno giallo.
	RequireTests bool `json:"require_tests"`
	// Approvers: chi firma il giallo. security (chi fa sicurezza) o security_or_lead (anche il
	// referente del team owner). Il rosso lo firma sempre chi fa sicurezza.
	Approvers string `json:"approvers"`
	// RedTwoPeople: il rosso chiede due firme di persone diverse.
	RedTwoPeople bool `json:"red_two_people"`
}

// DefaultFixPolicy: aggiornare è verde; una nuova major è gialla, tranne sulle applicazioni a
// bassa criticità; un override è giallo, rosso sulle applicazioni alte e critiche.
func DefaultFixPolicy() FixPolicy {
	return FixPolicy{
		Matrix: map[string]map[string]string{
			"update":   {"low": "green", "medium": "green", "high": "green", "critical": "green"},
			"major":    {"low": "green", "medium": "yellow", "high": "yellow", "critical": "yellow"},
			"override": {"low": "yellow", "medium": "yellow", "high": "red", "critical": "red"},
		},
		MaxCoverageDrop: 2, MaxCodeLinesGreen: 50, RequireTests: true, Approvers: "security", RedTwoPeople: false,
	}
}

func (p *FixPolicy) normalize() {
	def := DefaultFixPolicy()
	if p.Matrix == nil {
		p.Matrix = def.Matrix
	}
	for _, c := range FixStrategyClasses {
		if p.Matrix[c] == nil {
			p.Matrix[c] = def.Matrix[c]
		}
		for _, k := range FixCriticalities {
			if _, ok := levelRank[p.Matrix[c][k]]; !ok {
				p.Matrix[c][k] = def.Matrix[c][k]
			}
		}
	}
	if p.Approvers != "security_or_lead" {
		p.Approvers = "security"
	}
}

func loadFixPolicy(ctx context.Context, tx pgx.Tx) (FixPolicy, bool, error) {
	var raw []byte
	err := tx.QueryRow(ctx, "select policy from fix_policy").Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultFixPolicy(), true, nil
	}
	if err != nil {
		return FixPolicy{}, false, err
	}
	var p FixPolicy
	if err := json.Unmarshal(raw, &p); err != nil {
		return FixPolicy{}, false, err
	}
	p.normalize()
	return p, false, nil
}

// FixPolicyView è la politica con chi può cambiarla.
type FixPolicyView struct {
	Policy       FixPolicy `json:"policy"`
	Default      bool      `json:"default"`
	CanConfigure bool      `json:"can_configure"`
	Strategies   []string  `json:"strategies"`
	Classes      []string  `json:"classes"`
	Levels       []string  `json:"criticalities"`
}

// GetFixPolicy legge la politica del verdetto.
func (s *Service) GetFixPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*FixPolicyView, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	p, def, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &FixPolicyView{Policy: p, Default: def, CanConfigure: CanConfigure(actor), Strategies: fixStrategies, Classes: FixStrategyClasses, Levels: FixCriticalities}, nil
}

// SaveFixPolicy salva la politica e rivaluta i tentativi ancora in corso.
func (s *Service) SaveFixPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in FixPolicy) (*FixPolicyView, int, error) {
	if !CanConfigure(actor) {
		return nil, 0, engine.ErrForbidden
	}
	for _, c := range FixStrategyClasses {
		for _, k := range FixCriticalities {
			if _, ok := levelRank[in.Matrix[c][k]]; !ok {
				return nil, 0, engine.InvalidCode("validation.devsecops.fix_matrix", "matrix", "la tabella va compilata tutta: verde, giallo o rosso per ogni strada e criticità")
			}
		}
	}
	if in.MaxCoverageDrop < 0 || in.MaxCoverageDrop > 100 {
		return nil, 0, engine.InvalidValue("max_coverage_drop", "tra 0 e 100 punti")
	}
	if in.MaxCodeLinesGreen < 0 || in.MaxCodeLinesGreen > 100000 {
		return nil, 0, engine.InvalidValue("max_code_lines_green", "tra 0 e 100000 righe")
	}
	if in.Approvers != "security" && in.Approvers != "security_or_lead" {
		return nil, 0, engine.InvalidValue("approvers", "scegli chi firma il giallo")
	}
	in.normalize()
	raw, _ := json.Marshal(in)
	if _, err := tx.Exec(ctx, `insert into fix_policy (tenant_id, policy, updated_by, updated_at) values (app_tenant(), $1, $2, $3)
		on conflict (tenant_id) do update set policy = excluded.policy, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		raw, sqlval.NullableTrim(actor.MemberID), s.now()); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, "select id::text from fix_attempts where status in ('proposed','ready','merged','released')")
	if err != nil {
		return nil, 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, err
	}
	for _, id := range ids {
		if err := s.evaluateFix(ctx, tx, id); err != nil {
			return nil, 0, err
		}
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.fix_policy", "fix_policy", "", map[string]any{"approvers": in.Approvers,
		"red_two_people": in.RedTwoPeople, "reevaluated": len(ids)}); err != nil {
		return nil, 0, err
	}
	v, err := s.GetFixPolicy(ctx, tx, actor)
	return v, len(ids), err
}

// ---------------------------------------------------------------------------
// Ricezione del resoconto

const (
	maxFixChanges = 500
	maxFixList    = 500
)

func fixList(in []string, n int, upper bool) []string {
	out := []string{}
	for _, x := range in {
		x = clip(x, 300)
		if upper {
			x = strings.ToUpper(x)
		}
		if x != "" && !slices.Contains(out, x) && len(out) < n {
			out = append(out, x)
		}
	}
	return out
}

var fixStatusName = map[string]string{"proposed": "proposta", "ready": "pronta", "merged": "unita al ramo principale", "released": "rilasciata",
	"failed": "non riuscita", "abandoned": "abbandonata", "withdrawn": "ritirata"}

// PushFixAttempt riceve il resoconto di un tentativo. Idempotente sul ref: lo stesso tentativo
// si aggiorna (stato, versione, controlli) e il verdetto si ricalcola.
func (s *Service) PushFixAttempt(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.FixAttempt) (*Receipt, error) {
	ref := clip(in.Ref, 300)
	if ref == "" {
		return nil, engine.Required("ref", "serve l'identificativo del tentativo (es. il ramo o la pull request)")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if !slices.Contains(fixStatuses, status) {
		return nil, engine.InvalidValue("status", "stato non valido (proposed, ready, merged, released, failed, abandoned)")
	}
	if len(in.Changes) > maxFixChanges {
		return nil, engine.InvalidParams("validation.devsecops.fix_too_many", "changes", map[string]any{"max": maxFixChanges}, "al massimo %d librerie per tentativo", maxFixChanges)
	}
	type change struct{ pkg, from, to, strategy, parent, layer string }
	var changes []change
	for i, c := range in.Changes {
		st := strings.ToLower(strings.TrimSpace(c.Strategy))
		if !slices.Contains(fixStrategies, st) {
			return nil, engine.InvalidParams("validation.devsecops.fix_strategy", "changes", map[string]any{"item": i + 1},
				"libreria %d: strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove)", i+1)
		}
		pkg := clip(c.Package, 300)
		if pkg == "" {
			return nil, engine.Required("changes", "libreria %d: manca il nome", i+1)
		}
		layer := strings.ToLower(strings.TrimSpace(c.Layer))
		if layer != "image" {
			layer = "app"
			if st == "base_image" || st == "os_packages" {
				layer = "image"
			}
		}
		changes = append(changes, change{pkg, clip(c.From, 120), clip(c.To, 120), st, clip(c.Parent, 300), layer})
	}
	type check struct {
		Name   string `json:"name"`
		Before string `json:"before"`
		After  string `json:"after"`
	}
	checks := []check{}
	outcome := func(v string) string {
		switch v = strings.ToLower(strings.TrimSpace(v)); v {
		case "passed", "failed", "skipped":
			return v
		case "success", "ok":
			return "passed"
		case "failure", "error":
			return "failed"
		}
		return ""
	}
	for _, c := range in.Checks {
		if n := clip(strings.ToLower(c.Name), 60); n != "" && len(checks) < 50 {
			checks = append(checks, check{n, outcome(c.Before), outcome(c.After)})
		}
	}
	measure := func(m *contract.FixMeasure) (b, a *float64) {
		if m == nil {
			return nil, nil
		}
		return m.Before, m.After
	}
	tb, ta := measure(in.Tests)
	cb, ca := measure(in.Coverage)
	var tbi, tai *int
	if tb != nil {
		x := int(*tb)
		tbi = &x
	}
	if ta != nil {
		x := int(*ta)
		tai = &x
	}
	var codeFiles, codeLines *int
	if in.CodeChanged != nil {
		f, l := max(in.CodeChanged.Files, 0), max(in.CodeChanged.Lines, 0)
		codeFiles, codeLines = &f, &l
	}
	var overrides []string
	if in.Overrides != nil {
		overrides = fixList(*in.Overrides, maxFixList, false)
	}
	fixed, remaining := fixList(in.Fixed, maxFixList, true), fixList(in.Remaining, maxFixList, true)

	ref2, err := s.ensureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/fix/"+ref2.ID); err != nil {
		return nil, err
	}
	at := in.At
	if at.IsZero() {
		at = s.now()
	}
	at = at.UTC().Truncate(time.Microsecond)
	strategy := "none"
	for _, c := range changes {
		if classRank[strategyClass(c.strategy)] > classRank[strategy] {
			strategy = strategyClass(c.strategy)
		}
	}
	checksRaw, _ := json.Marshal(checks)
	var id, oldStatus string
	var number int
	err = tx.QueryRow(ctx, "select id::text, number, status from fix_attempts where service_id = $1 and ref = $2 for update", ref2.ID, ref).Scan(&id, &number, &oldStatus)
	created := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !created {
		return nil, err
	}
	if oldStatus == "withdrawn" {
		// Ritirata da una persona: il CI non la rimette in gioco.
		status = "withdrawn"
	}
	if created {
		if err := lock(ctx, tx, "dso/fix-number"); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from fix_attempts").Scan(&number); err != nil {
			return nil, err
		}
		id = db.NewID()
		if _, err := tx.Exec(ctx, `insert into fix_attempts (tenant_id, id, number, service_id, application_element_id, ref, status, first_at, updated_at)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $7)`, id, number, ref2.ID, sqlval.NullableTrim(ref2.AppID), ref, status, at); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update fix_attempts set application_element_id = coalesce($2::uuid, application_element_id),
		base_version = coalesce(nullif($3, ''), base_version), version = coalesce(nullif($4, ''), version), status = $5, engine = $6, url = $7, branch = $8,
		summary = $9, strategy = $10, checks = $11, tests_before = $12, tests_after = $13, coverage_before = $14, coverage_after = $15,
		code_files = $16, code_lines = $17, fixed = $18, remaining = $19, overrides = coalesce($20::text[], overrides),
		updated_at = greatest(updated_at, $21), released_at = case when $5 = 'released' then coalesce(released_at, $21) else released_at end
		where id = $1`,
		id, sqlval.NullableTrim(ref2.AppID), clip(in.BaseVersion, 200), clip(in.Version, 200), status, clip(in.Engine, 120), sqlval.NullableTrim(cleanURL(in.URL)), clip(in.Branch, 300),
		clip(in.Summary, 4000), strategy, checksRaw, tbi, tai, cb, ca, codeFiles, codeLines, fixed, remaining, overrides, at); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "delete from fix_attempt_changes where attempt_id = $1", id); err != nil {
		return nil, err
	}
	for i, c := range changes {
		if _, err := tx.Exec(ctx, `insert into fix_attempt_changes (tenant_id, attempt_id, position, package, from_version, to_version, strategy, parent, layer)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`, id, i, c.pkg, c.from, c.to, c.strategy, c.parent, c.layer); err != nil {
			return nil, err
		}
	}
	// Le vulnerabilità del servizio che dichiara di correggere.
	if _, err := tx.Exec(ctx, `insert into fix_attempt_findings (tenant_id, attempt_id, finding_id)
		select app_tenant(), $1, f.id from findings f where f.service_id = $2 and (f.cve = any($3::text[]) or f.aliases && $3::text[])
		on conflict do nothing`, id, ref2.ID, fixed); err != nil {
		return nil, err
	}
	if created || oldStatus != status {
		note := fmt.Sprintf("FX-%d: correzione %s", number, fixStatusName[status])
		if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
			select app_tenant(), f.id, $2, 'fix_attempt', f.stage, f.stage, $3 from findings f
			where f.id in (select finding_id from fix_attempt_findings where attempt_id = $1)`, id, at, note); err != nil {
			return nil, err
		}
	}
	// Debito degli override: si apre quando l'override entra nel ramo principale, si chiude solo
	// quando un resoconto dice che nei file non c'è più.
	if status == "merged" || status == "released" {
		for _, c := range changes {
			if c.strategy != "override" {
				continue
			}
			if _, err := tx.Exec(ctx, `insert into fix_overrides (tenant_id, service_id, package, opened_by, opened_at)
				values (app_tenant(), $1, $2, $3, $4) on conflict do nothing`, ref2.ID, c.pkg, id, at); err != nil {
				return nil, err
			}
		}
	}
	if overrides != nil {
		lower := make([]string, len(overrides))
		for i, o := range overrides {
			lower[i] = strings.ToLower(o)
		}
		if _, err := tx.Exec(ctx, `update fix_overrides set closed_at = $3, closed_by = $4
			where service_id = $1 and closed_at is null and not (lower(package) = any($2::text[])) and opened_by is distinct from $4::uuid`,
			ref2.ID, lower, at, id); err != nil {
			return nil, err
		}
	}
	// Operazioni: il tentativo avviato da Regia si collega alla sua richiesta.
	if err := linkFixAttempt(ctx, tx, ref2.ID, ref, in.Branch, id, status, at); err != nil {
		return nil, err
	}
	if err := s.evaluateFix(ctx, tx, id); err != nil {
		return nil, err
	}
	var verdict string
	if err := tx.QueryRow(ctx, "select verdict from fix_attempts where id = $1", id).Scan(&verdict); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.fix_attempt", "fix_attempt", id, map[string]any{"number": number, "service": ref2.ID,
		"status": status, "strategy": strategy, "verdict": verdict, "changes": len(changes)}); err != nil {
		return nil, err
	}
	rc := &Receipt{Kind: "fix_attempt", ID: id, Service: ref2.Name, ServiceID: ref2.ID, Application: ref2.AppID, Created: created, Changed: true}
	rc.Summary = fmt.Sprintf("correzione FX-%d di %s: %s, verdetto %s", number, ref2.Name, fixStatusName[status], verdictName[verdict])
	return rc, nil
}

var verdictName = map[string]string{"green": "verde", "yellow": "giallo", "red": "rosso"}

// ---------------------------------------------------------------------------
// Verdetto e ricontrollo

// FixReason è un motivo del verdetto: il livello che impone e il perché, a parole.
type FixReason struct {
	Level string `json:"level"` // green (solo informativo), yellow, red
	Code  string `json:"code"`
	Text  string `json:"text"`
}

var critName = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}
var classText = map[string]string{"update": "aggiornamento delle librerie", "major": "una nuova versione principale (major)",
	"override": "un override che forza una dipendenza indiretta", "none": "nessuna libreria dichiarata"}

// evaluateFix ricalcola verdetto, motivi e ricontrollo di un tentativo, e dice se serve una firma.
func (s *Service) evaluateFix(ctx context.Context, tx pgx.Tx, id string) error {
	pol, _, err := loadFixPolicy(ctx, tx)
	if err != nil {
		return err
	}
	var svcID, base, version, strategy, status string
	var crit *string
	var checksRaw []byte
	var tb, ta, lines *int
	var cb, ca *float64
	var fixed []string
	if err := tx.QueryRow(ctx, `select fa.service_id::text, fa.base_version, fa.version, fa.strategy, fa.status, a.criticality, fa.checks,
		fa.tests_before, fa.tests_after, fa.coverage_before::float8, fa.coverage_after::float8, fa.code_lines, fa.fixed
		from fix_attempts fa left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
		where fa.id = $1`, id).Scan(&svcID, &base, &version, &strategy, &status, &crit, &checksRaw, &tb, &ta, &cb, &ca, &lines, &fixed); err != nil {
		return err
	}
	level := "green"
	reasons := []FixReason{}
	add := func(l, code, text string) {
		reasons = append(reasons, FixReason{l, code, text})
		level = maxLevel(level, l)
	}
	c := "medium"
	if crit != nil && critName[*crit] != "" {
		c = *crit
	}
	if strategy != "none" {
		l := pol.Matrix[strategy][c]
		add(l, "strategy", fmt.Sprintf("Strada: %s, su un'applicazione a criticità %s.", classText[strategy], critName[c]))
	} else {
		add("yellow", "no_changes", "Il resoconto non dice quali librerie ha mosso.")
	}
	var checks []struct{ Name, Before, After string }
	_ = json.Unmarshal(checksRaw, &checks)
	measuredTests := false
	for _, ch := range checks {
		if ch.Before == "passed" && ch.After == "failed" {
			add("red", "regression", fmt.Sprintf("«%s» passava sulla produzione e con la correzione fallisce.", ch.Name))
		}
		if ch.Name == "test" && ch.Before != "" && ch.After != "" {
			measuredTests = true
		}
	}
	if tb != nil && ta != nil {
		measuredTests = true
		if *ta < *tb {
			add("red", "tests_fewer", fmt.Sprintf("Girano meno prove: %d sulla produzione, %d con la correzione.", *tb, *ta))
		}
	}
	if !measuredTests && pol.RequireTests {
		add("yellow", "no_tests", "Nessuna prova misurata prima e dopo la correzione.")
	}
	if cb != nil && ca != nil && *cb-*ca > pol.MaxCoverageDrop {
		add("red", "coverage", fmt.Sprintf("La copertura scende da %.1f%% a %.1f%% (si tollerano %.1f punti).", *cb, *ca, pol.MaxCoverageDrop))
	}
	if lines != nil && *lines > pol.MaxCodeLinesGreen {
		add("yellow", "code", fmt.Sprintf("Cambia %d righe di codice dell'applicazione (verde fino a %d).", *lines, pol.MaxCodeLinesGreen))
	}

	// Ricontrollo indipendente: la scansione e lo SBOM della nuova versione.
	recheck := "na"
	if version != "" {
		recheck = "pending"
		var reportID string
		err := tx.QueryRow(ctx, `select id::text from vuln_reports where service_id = $1 and lower(version) = lower($2) order by scanned_at desc limit 1`,
			svcID, version).Scan(&reportID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			add("green", "recheck_pending", fmt.Sprintf("Ricontrollo in attesa della scansione di %s.", version))
		case err != nil:
			return err
		default:
			recheck = "ok"
			rows, err := tx.Query(ctx, `select distinct f.cve from vuln_report_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
				where l.report_id = $1 and (f.cve = any($2::text[]) or f.aliases && $2::text[]) order by 1`, reportID, fixed)
			if err != nil {
				return err
			}
			still, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			if len(still) > 0 {
				recheck = "mismatch"
				add("red", "claim_mismatch", fmt.Sprintf("Dichiarate corrette ma ancora presenti nella scansione di %s: %s.", version, joinFew(still)))
			}
			if base != "" {
				rows, err := tx.Query(ctx, `
					with nr as (select f.cve, f.package from vuln_report_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
					            where l.report_id = $1 and f.severity in ('critical','high')),
					     br as (select id from vuln_reports where service_id = $2 and lower(version) = lower($3) order by scanned_at desc limit 1),
					     bf as (select f.cve from br join vuln_report_findings l on l.tenant_id = app_tenant() and l.report_id = br.id
					            join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id)
					select distinct nr.cve from nr where exists (select 1 from br) and nr.cve not in (select cve from bf) order by 1`, reportID, svcID, base)
				if err != nil {
					return err
				}
				intro, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					return err
				}
				if len(intro) > 0 {
					recheck = "mismatch"
					add("red", "introduced", fmt.Sprintf("La nuova versione introduce CVE critiche o alte che la produzione non ha: %s.", joinFew(intro)))
				}
			}
			if recheck == "ok" {
				add("green", "recheck_ok", fmt.Sprintf("Ricontrollo: la scansione di %s conferma le CVE corrette.", version))
			}
		}
		if base != "" {
			moved, err := sbomMoves(ctx, tx, svcID, base, version)
			if err != nil {
				return err
			}
			if moved != nil {
				var declared []string
				rows, err := tx.Query(ctx, "select lower(package) from fix_attempt_changes where attempt_id = $1", id)
				if err != nil {
					return err
				}
				if declared, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
					return err
				}
				var undeclared []string
				for _, m := range moved {
					if !slices.Contains(declared, strings.ToLower(m)) {
						undeclared = append(undeclared, m)
					}
				}
				if len(undeclared) > 0 {
					add("yellow", "undeclared", fmt.Sprintf("Lo SBOM mostra %d librerie cambiate che il resoconto non dichiara: %s.", len(undeclared), joinFew(undeclared)))
				}
			}
		}
	}
	reasonsRaw, _ := json.Marshal(reasons)
	// Serve una firma se il verdetto supera quello già firmato (e non è stata respinta): la
	// richiesta parte adesso, anche se ne era già stata firmata una a un livello più basso.
	_, err = tx.Exec(ctx, `update fix_attempts set verdict = $2, reasons = $3, recheck = $4,
		approval_asked_at = case when $5 and not rejected
		      and array_position(array['green','yellow','red'], $2) > array_position(array['green','yellow','red'], approved_level)
		      and (approval_asked_at is null or approval_decided_at is not null) then $6 else approval_asked_at end,
		approval_decided_at = case when $5 and not rejected
		      and array_position(array['green','yellow','red'], $2) > array_position(array['green','yellow','red'], approved_level)
		      then null else approval_decided_at end
		where id = $1`, id, level, reasonsRaw, recheck, status != "failed" && status != "abandoned" && status != "withdrawn", s.now())
	return err
}

func joinFew(xs []string) string {
	if len(xs) > 8 {
		return strings.Join(xs[:8], ", ") + fmt.Sprintf(" e altre %d", len(xs)-8)
	}
	return strings.Join(xs, ", ")
}

// sbomMoves: le librerie con una versione diversa (o aggiunte, o tolte) tra gli SBOM delle due
// versioni del servizio. nil se manca uno dei due SBOM.
func sbomMoves(ctx context.Context, tx pgx.Tx, svcID, base, version string) ([]string, error) {
	load := func(v string) (map[string]string, error) {
		var sid string
		err := tx.QueryRow(ctx, `select id::text from sboms where service_id = $1 and lower(version) = lower($2) order by received_at desc limit 1`, svcID, v).Scan(&sid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select c.name, coalesce(c.version, '') from sbom_components sc join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
			where sc.sbom_id = $1`, sid)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		var n, ver string
		_, err = pgx.ForEachRow(rows, []any{&n, &ver}, func() error {
			k := strings.ToLower(n)
			if out[k] == "" || ver > out[k] {
				out[k] = ver
			}
			return nil
		})
		return out, err
	}
	a, err := load(base)
	if err != nil || a == nil {
		return nil, err
	}
	b, err := load(version)
	if err != nil || b == nil {
		return nil, err
	}
	moved := []string{}
	for k, v := range b {
		if a[k] != v {
			moved = append(moved, k)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			moved = append(moved, k)
		}
	}
	sort.Strings(moved)
	return moved, nil
}

// recheckFixes rivaluta i tentativi di un servizio quando arriva una scansione o uno SBOM.
func (s *Service) recheckFixes(ctx context.Context, tx pgx.Tx, serviceID, version string) error {
	rows, err := tx.Query(ctx, `select id::text from fix_attempts where service_id = $1 and status not in ('failed','abandoned')
		and (lower(version) = lower($2) or lower(base_version) = lower($2))`, serviceID, version)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.evaluateFix(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}
