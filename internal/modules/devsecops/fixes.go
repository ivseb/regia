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
	"regia/internal/modules/devsecops/internal/metricssql"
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
var FixStrategies = []string{"lockfile", "direct", "parent", "base_image", "os_packages", "remove", "major", "override"}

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

var LevelRank = map[string]int{"green": 0, "yellow": 1, "red": 2}

func maxLevel(a, b string) string {
	if LevelRank[b] > LevelRank[a] {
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
			if _, ok := LevelRank[p.Matrix[c][k]]; !ok {
				p.Matrix[c][k] = def.Matrix[c][k]
			}
		}
	}
	if p.Approvers != "security_or_lead" {
		p.Approvers = "security"
	}
}

func LoadFixPolicy(ctx context.Context, tx pgx.Tx) (FixPolicy, bool, error) {
	raw, err := metricssql.New(tx).FixPolicyGet(ctx)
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
	p, def, err := LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &FixPolicyView{Policy: p, Default: def, CanConfigure: CanConfigure(actor), Strategies: FixStrategies, Classes: FixStrategyClasses, Levels: FixCriticalities}, nil
}

// SaveFixPolicy salva la politica e rivaluta i tentativi ancora in corso.
func (s *Service) SaveFixPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in FixPolicy) (*FixPolicyView, int, error) {
	if !CanConfigure(actor) {
		return nil, 0, engine.ErrForbidden
	}
	for _, c := range FixStrategyClasses {
		for _, k := range FixCriticalities {
			if _, ok := LevelRank[in.Matrix[c][k]]; !ok {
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
	if err := metricssql.New(tx).FixPolicySave(ctx, metricssql.FixPolicySaveParams{Policy: raw, UpdatedBy: sqlval.OptionalString(actor.MemberID), UpdatedAt: s.NowUTC()}); err != nil {
		return nil, 0, err
	}
	ids, err := metricssql.New(tx).FixAttemptsOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, id := range ids {
		if err := s.evaluateFix(ctx, tx, id); err != nil {
			return nil, 0, err
		}
	}
	if err := AuditEvent(ctx, tx, actor, "devsecops.fix_policy", "fix_policy", "", map[string]any{"approvers": in.Approvers,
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
		x = Clip(x, 300)
		if upper {
			x = strings.ToUpper(x)
		}
		if x != "" && !slices.Contains(out, x) && len(out) < n {
			out = append(out, x)
		}
	}
	return out
}

var FixStatusName = map[string]string{"proposed": "proposta", "ready": "pronta", "merged": "unita al ramo principale", "released": "rilasciata",
	"failed": "non riuscita", "abandoned": "abbandonata", "withdrawn": "ritirata"}

// PushFixAttempt riceve il resoconto di un tentativo. Idempotente sul ref: lo stesso tentativo
// si aggiorna (stato, versione, controlli) e il verdetto si ricalcola.
func (s *Service) PushFixAttempt(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.FixAttempt) (*Receipt, error) {
	ref := Clip(in.Ref, 300)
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
		if !slices.Contains(FixStrategies, st) {
			return nil, engine.InvalidParams("validation.devsecops.fix_strategy", "changes", map[string]any{"item": i + 1},
				"libreria %d: strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove)", i+1)
		}
		pkg := Clip(c.Package, 300)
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
		changes = append(changes, change{pkg, Clip(c.From, 120), Clip(c.To, 120), st, Clip(c.Parent, 300), layer})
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
		if n := Clip(strings.ToLower(c.Name), 60); n != "" && len(checks) < 50 {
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
	tbi, err := fixMeasureCount(tb)
	if err != nil {
		return nil, err
	}
	tai, err := fixMeasureCount(ta)
	if err != nil {
		return nil, err
	}
	codeFiles, codeLines, err := fixCodeCounts(in.CodeChanged)
	if err != nil {
		return nil, err
	}
	var overrides []string
	if in.Overrides != nil {
		overrides = fixList(*in.Overrides, maxFixList, false)
	}
	fixed, remaining := fixList(in.Fixed, maxFixList, true), fixList(in.Remaining, maxFixList, true)

	ref2, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := Lock(ctx, tx, "dso/fix/"+ref2.ID); err != nil {
		return nil, err
	}
	at := in.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	at = at.UTC().Truncate(time.Microsecond)
	strategy := "none"
	for _, c := range changes {
		if classRank[strategyClass(c.strategy)] > classRank[strategy] {
			strategy = strategyClass(c.strategy)
		}
	}
	checksRaw, _ := json.Marshal(checks)
	q := metricssql.New(tx)
	cur, err := q.FixAttemptLock(ctx, metricssql.FixAttemptLockParams{ServiceID: ref2.ID, Ref: ref})
	created := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !created {
		return nil, err
	}
	id, number, oldStatus := cur.ID, int(cur.Number), cur.Status
	if oldStatus == "withdrawn" {
		// Ritirata da una persona: il CI non la rimette in gioco.
		status = "withdrawn"
	}
	if created {
		if err := Lock(ctx, tx, "dso/fix-number"); err != nil {
			return nil, err
		}
		n, err := q.FixAttemptNextNumber(ctx)
		if err != nil {
			return nil, err
		}
		number = int(n)
		id = db.NewID()
		if err := q.FixAttemptCreate(ctx, metricssql.FixAttemptCreateParams{ID: id, Number: n, ServiceID: ref2.ID,
			ApplicationElementID: sqlval.OptionalString(ref2.AppID), Ref: ref, Status: status, At: at}); err != nil {
			return nil, err
		}
	}
	if err := q.FixAttemptUpdate(ctx, metricssql.FixAttemptUpdateParams{ID: id, ApplicationElementID: sqlval.OptionalString(ref2.AppID),
		BaseVersion: Clip(in.BaseVersion, 200), Version: Clip(in.Version, 200), Status: status, Engine: Clip(in.Engine, 120),
		Url: sqlval.OptionalString(CleanURL(in.URL)), Branch: Clip(in.Branch, 300), Summary: Clip(in.Summary, 4000), Strategy: strategy,
		Checks: checksRaw, TestsBefore: tbi, TestsAfter: tai, CoverageBefore: cb, CoverageAfter: ca, CodeFiles: codeFiles, CodeLines: codeLines,
		Fixed: fixed, Remaining: remaining, Overrides: overrides, At: at}); err != nil {
		return nil, err
	}
	if err := q.FixAttemptChangesClear(ctx, id); err != nil {
		return nil, err
	}
	for i, c := range changes {
		if err := q.FixAttemptChangeAdd(ctx, metricssql.FixAttemptChangeAddParams{AttemptID: id, Position: int32(i), Package: c.pkg,
			FromVersion: c.from, ToVersion: c.to, Strategy: c.strategy, Parent: c.parent, Layer: c.layer}); err != nil {
			return nil, err
		}
	}
	// Le vulnerabilità del servizio che dichiara di correggere.
	if err := q.FixAttemptFindingsLink(ctx, metricssql.FixAttemptFindingsLinkParams{AttemptID: id, ServiceID: &ref2.ID, Fixed: fixed}); err != nil {
		return nil, err
	}
	if created || oldStatus != status {
		note := fmt.Sprintf("FX-%d: correzione %s", number, FixStatusName[status])
		if err := q.FixAttemptEventsAdd(ctx, metricssql.FixAttemptEventsAddParams{AttemptID: id, At: at, Note: note}); err != nil {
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
			if err := q.FixOverrideOpen(ctx, metricssql.FixOverrideOpenParams{ServiceID: ref2.ID, Package: c.pkg, OpenedBy: &id, OpenedAt: at}); err != nil {
				return nil, err
			}
		}
	}
	if overrides != nil {
		lower := make([]string, len(overrides))
		for i, o := range overrides {
			lower[i] = strings.ToLower(o)
		}
		if err := q.FixOverridesClose(ctx, metricssql.FixOverridesCloseParams{ServiceID: ref2.ID, Kept: lower, ClosedAt: &at, ClosedBy: id}); err != nil {
			return nil, err
		}
	}
	// Operazioni: il tentativo avviato da Regia si collega alla sua richiesta.
	if err := LinkFixAttempt(ctx, tx, ref2.ID, ref, in.Branch, id, status, at); err != nil {
		return nil, err
	}
	if err := s.evaluateFix(ctx, tx, id); err != nil {
		return nil, err
	}
	verdict, err := q.FixAttemptVerdict(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := AuditEvent(ctx, tx, actor, "devsecops.fix_attempt", "fix_attempt", id, map[string]any{"number": number, "service": ref2.ID,
		"status": status, "strategy": strategy, "verdict": verdict, "changes": len(changes)}); err != nil {
		return nil, err
	}
	rc := &Receipt{Kind: "fix_attempt", ID: id, Service: ref2.Name, ServiceID: ref2.ID, Application: ref2.AppID, Created: created, Changed: true}
	rc.Summary = fmt.Sprintf("correzione FX-%d di %s: %s, verdetto %s", number, ref2.Name, FixStatusName[status], VerdictName[verdict])
	return rc, nil
}

var VerdictName = map[string]string{"green": "verde", "yellow": "giallo", "red": "rosso"}

// ---------------------------------------------------------------------------
// Verdetto e ricontrollo

// FixReason è un motivo del verdetto: il livello che impone e il perché, a parole.
type FixReason struct {
	Level string `json:"level"` // green (solo informativo), yellow, red
	Code  string `json:"code"`
	Text  string `json:"text"`
}

var CritName = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}
var classText = map[string]string{"update": "aggiornamento delle librerie", "major": "una nuova versione principale (major)",
	"override": "un override che forza una dipendenza indiretta", "none": "nessuna libreria dichiarata"}

// evaluateFix ricalcola verdetto, motivi e ricontrollo di un tentativo, e dice se serve una firma.
func (s *Service) evaluateFix(ctx context.Context, tx pgx.Tx, id string) error {
	pol, _, err := LoadFixPolicy(ctx, tx)
	if err != nil {
		return err
	}
	q := metricssql.New(tx)
	fa, err := q.FixAttemptForEvaluation(ctx, id)
	if err != nil {
		return err
	}
	svcID, base, version, strategy, status, crit, checksRaw, fixed := fa.ServiceID, fa.BaseVersion, fa.Version, fa.Strategy, fa.Status, fa.Criticality, fa.Checks, fa.Fixed
	tb, ta, lines, cb, ca := fa.TestsBefore, fa.TestsAfter, fa.CodeLines, fa.CoverageBefore, fa.CoverageAfter
	level := "green"
	reasons := []FixReason{}
	add := func(l, code, text string) {
		reasons = append(reasons, FixReason{l, code, text})
		level = maxLevel(level, l)
	}
	c := "medium"
	if crit != nil && CritName[*crit] != "" {
		c = *crit
	}
	if strategy != "none" {
		l := pol.Matrix[strategy][c]
		add(l, "strategy", fmt.Sprintf("Strada: %s, su un'applicazione a criticità %s.", classText[strategy], CritName[c]))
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
	if lines != nil && int(*lines) > pol.MaxCodeLinesGreen {
		add("yellow", "code", fmt.Sprintf("Cambia %d righe di codice dell'applicazione (verde fino a %d).", *lines, pol.MaxCodeLinesGreen))
	}

	// Ricontrollo indipendente: la scansione e lo SBOM della nuova versione.
	recheck := "na"
	if version != "" {
		recheck = "pending"
		reportID, err := q.FixReportLatest(ctx, metricssql.FixReportLatestParams{ServiceID: svcID, Version: version})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			add("green", "recheck_pending", fmt.Sprintf("Ricontrollo in attesa della scansione di %s.", version))
		case err != nil:
			return err
		default:
			recheck = "ok"
			still, err := q.FixReportStillPresent(ctx, metricssql.FixReportStillPresentParams{ReportID: reportID, Fixed: fixed})
			if err != nil {
				return err
			}
			if len(still) > 0 {
				recheck = "mismatch"
				add("red", "claim_mismatch", fmt.Sprintf("Dichiarate corrette ma ancora presenti nella scansione di %s: %s.", version, joinFew(still)))
			}
			if base != "" {
				intro, err := q.FixReportIntroduced(ctx, metricssql.FixReportIntroducedParams{ReportID: &reportID, ServiceID: &svcID, BaseVersion: &base})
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
				declared, err := q.FixAttemptDeclaredPackages(ctx, id)
				if err != nil {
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
	now := s.NowUTC()
	return q.FixAttemptVerdictSave(ctx, metricssql.FixAttemptVerdictSaveParams{ID: id, Verdict: level, Reasons: reasonsRaw, Recheck: recheck,
		Active: status != "failed" && status != "abandoned" && status != "withdrawn", Now: &now})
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
	q := metricssql.New(tx)
	load := func(v string) (map[string]string, error) {
		sid, err := q.FixSbomLatest(ctx, metricssql.FixSbomLatestParams{ServiceID: svcID, Version: v})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		rows, err := q.FixSbomComponents(ctx, sid)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, r := range rows {
			k := strings.ToLower(r.Name)
			if out[k] == "" || r.Version > out[k] {
				out[k] = r.Version
			}
		}
		return out, nil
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

// RecheckFixes rivaluta i tentativi di un servizio quando arriva una scansione o uno SBOM.
func (s *Service) RecheckFixes(ctx context.Context, tx pgx.Tx, serviceID, version string) error {
	ids, err := metricssql.New(tx).FixAttemptsToRecheck(ctx, metricssql.FixAttemptsToRecheckParams{ServiceID: serviceID, Version: version})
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

// fixMeasureCount porta un conteggio di prove, arrivato dal correttore come numero decimale,
// in una colonna a 32 bit: un valore fuori intervallo è un errore, come quando lo rifiutava il database.
func fixMeasureCount(v *float64) (*int32, error) {
	if v == nil {
		return nil, nil
	}
	n, err := sqlval.Int32(int(*v))
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// fixCodeCounts porta file e righe di codice cambiate (mai negativi) nelle colonne a 32 bit.
func fixCodeCounts(c *contract.FixCode) (files, lines *int32, err error) {
	if c == nil {
		return nil, nil, nil
	}
	f, err := sqlval.Int32(max(c.Files, 0))
	if err != nil {
		return nil, nil, err
	}
	l, err := sqlval.Int32(max(c.Lines, 0))
	if err != nil {
		return nil, nil, err
	}
	return &f, &l, nil
}
