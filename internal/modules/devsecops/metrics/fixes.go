package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/vulns"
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

// LevelRank ordina i livelli del verdetto di una correzione (verde < giallo < rosso) per sceglierne il
// più grave.
var LevelRank = map[string]int{"green": 0, "yellow": 1, "red": 2}

func maxLevel(a, b string) string {
	if LevelRank[b] > LevelRank[a] {
		return b
	}
	return a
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
		x = core.Clip(x, 300)
		if upper {
			x = strings.ToUpper(x)
		}
		if x != "" && !slices.Contains(out, x) && len(out) < n {
			out = append(out, x)
		}
	}
	return out
}

// FixStatusName dà il nome italiano, da mostrare, di ogni stato di un tentativo di correzione.
var FixStatusName = map[string]string{"proposed": "proposta", "ready": "pronta", "merged": "unita al ramo principale", "released": "rilasciata",
	"failed": "non riuscita", "abandoned": "abbandonata", "withdrawn": "ritirata"}

// PushFixAttempt riceve il resoconto di un tentativo. Idempotente sul ref: lo stesso tentativo
// si aggiorna (stato, versione, controlli) e il verdetto si ricalcola.
func (s *Service) PushFixAttempt(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.FixAttempt) (*vulns.Receipt, error) {
	p, err := parseFixAttempt(in)
	if err != nil {
		return nil, err
	}
	p.s, p.tx = s, tx
	ref2, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/fix/"+ref2.ID); err != nil {
		return nil, err
	}
	p.svc = ref2
	at := in.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	p.at = at.UTC().Truncate(time.Microsecond)
	p.strategy = "none"
	for _, c := range p.changes {
		if classRank[strategyClass(c.strategy)] > classRank[p.strategy] {
			p.strategy = strategyClass(c.strategy)
		}
	}
	p.q = metricssql.New(tx)
	if err := p.openAttempt(ctx); err != nil {
		return nil, err
	}
	if err := p.saveAttempt(ctx); err != nil {
		return nil, err
	}
	if err := p.trackOverrides(ctx); err != nil {
		return nil, err
	}
	return p.finish(ctx, actor)
}

type fixChange struct{ pkg, from, to, strategy, parent, layer string }

type fixCheck struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// fixPush tiene i dati di un resoconto già validato e lo stato della sua scrittura.
type fixPush struct {
	s  *Service
	tx pgx.Tx
	q  *metricssql.Queries
	in contract.FixAttempt

	ref, status          string
	changes              []fixChange
	checks               []fixCheck
	tbi, tai             *int32
	cb, ca               *float64
	codeFiles, codeLines *int32
	overrides            []string
	fixed, remaining     []string

	svc       vulns.SvcRef
	at        time.Time
	strategy  string
	id        string
	number    int
	oldStatus string
	created   bool
}

// parseFixAttempt controlla e normalizza il resoconto, senza toccare il database.
func parseFixAttempt(in contract.FixAttempt) (*fixPush, error) {
	ref := core.Clip(in.Ref, 300)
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
	changes, err := parseFixChanges(in.Changes)
	if err != nil {
		return nil, err
	}
	checks := parseFixChecks(in.Checks)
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
	return &fixPush{in: in, ref: ref, status: status, changes: changes, checks: checks, tbi: tbi, tai: tai, cb: cb, ca: ca,
		codeFiles: codeFiles, codeLines: codeLines, overrides: overrides, fixed: fixed, remaining: remaining}, nil
}

func parseFixChanges(in []contract.FixChange) ([]fixChange, error) {
	var changes []fixChange
	for i, c := range in {
		st := strings.ToLower(strings.TrimSpace(c.Strategy))
		if !slices.Contains(FixStrategies, st) {
			return nil, engine.InvalidParams("validation.devsecops.fix_strategy", "changes", map[string]any{"item": i + 1},
				"libreria %d: strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove)", i+1)
		}
		pkg := core.Clip(c.Package, 300)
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
		changes = append(changes, fixChange{pkg, core.Clip(c.From, 120), core.Clip(c.To, 120), st, core.Clip(c.Parent, 300), layer})
	}
	return changes, nil
}

func fixOutcome(v string) string {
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

func parseFixChecks(in []contract.FixCheck) []fixCheck {
	checks := []fixCheck{}
	for _, c := range in {
		if n := core.Clip(strings.ToLower(c.Name), 60); n != "" && len(checks) < 50 {
			checks = append(checks, fixCheck{n, fixOutcome(c.Before), fixOutcome(c.After)})
		}
	}
	return checks
}

// openAttempt trova il tentativo con lo stesso ref o lo crea con il prossimo numero.
func (p *fixPush) openAttempt(ctx context.Context) error {
	q, tx, ref2, ref, at := p.q, p.tx, p.svc, p.ref, p.at
	cur, err := q.FixAttemptLock(ctx, metricssql.FixAttemptLockParams{ServiceID: ref2.ID, Ref: ref})
	created := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !created {
		return err
	}
	p.id, p.number, p.oldStatus, p.created = cur.ID, int(cur.Number), cur.Status, created
	if p.oldStatus == "withdrawn" {
		// Ritirata da una persona: il CI non la rimette in gioco.
		p.status = "withdrawn"
	}
	if created {
		if err := core.Lock(ctx, tx, "dso/fix-number"); err != nil {
			return err
		}
		n, err := q.FixAttemptNextNumber(ctx)
		if err != nil {
			return err
		}
		p.number = int(n)
		p.id = db.NewID()
		if err := q.FixAttemptCreate(ctx, metricssql.FixAttemptCreateParams{ID: p.id, Number: n, ServiceID: ref2.ID,
			ApplicationElementID: sqlval.OptionalString(ref2.AppID), Ref: ref, Status: p.status, At: at}); err != nil {
			return err
		}
	}
	return nil
}

// saveAttempt scrive i dati del resoconto: testata, librerie mosse, vulnerabilità corrette ed evento.
func (p *fixPush) saveAttempt(ctx context.Context) error {
	q, in, ref2, id, status, at := p.q, p.in, p.svc, p.id, p.status, p.at
	tbi, tai, cb, ca, codeFiles, codeLines := p.tbi, p.tai, p.cb, p.ca, p.codeFiles, p.codeLines
	fixed, remaining, overrides := p.fixed, p.remaining, p.overrides
	checksRaw, _ := json.Marshal(p.checks)
	if err := q.FixAttemptUpdate(ctx, metricssql.FixAttemptUpdateParams{ID: id, ApplicationElementID: sqlval.OptionalString(ref2.AppID),
		BaseVersion: core.Clip(in.BaseVersion, 200), Version: core.Clip(in.Version, 200), Status: status, Engine: core.Clip(in.Engine, 120),
		Url: sqlval.OptionalString(vulns.CleanURL(in.URL)), Branch: core.Clip(in.Branch, 300), Summary: core.Clip(in.Summary, 4000), Strategy: p.strategy,
		Checks: checksRaw, TestsBefore: tbi, TestsAfter: tai, CoverageBefore: cb, CoverageAfter: ca, CodeFiles: codeFiles, CodeLines: codeLines,
		Fixed: fixed, Remaining: remaining, Overrides: overrides, At: at}); err != nil {
		return err
	}
	if err := q.FixAttemptChangesClear(ctx, id); err != nil {
		return err
	}
	for i, c := range p.changes {
		if err := q.FixAttemptChangeAdd(ctx, metricssql.FixAttemptChangeAddParams{AttemptID: id, Position: int32(i), Package: c.pkg,
			FromVersion: c.from, ToVersion: c.to, Strategy: c.strategy, Parent: c.parent, Layer: c.layer}); err != nil {
			return err
		}
	}
	// Le vulnerabilità del servizio che dichiara di correggere.
	if err := q.FixAttemptFindingsLink(ctx, metricssql.FixAttemptFindingsLinkParams{AttemptID: id, ServiceID: &ref2.ID, Fixed: fixed}); err != nil {
		return err
	}
	if p.created || p.oldStatus != status {
		note := fmt.Sprintf("FX-%d: correzione %s", p.number, FixStatusName[status])
		if err := q.FixAttemptEventsAdd(ctx, metricssql.FixAttemptEventsAddParams{AttemptID: id, At: at, Note: note}); err != nil {
			return err
		}
	}
	return nil
}

// trackOverrides apre e chiude il debito degli override dichiarati.
func (p *fixPush) trackOverrides(ctx context.Context) error {
	q, ref2, id, status, at, overrides := p.q, p.svc, p.id, p.status, p.at, p.overrides
	// Debito degli override: si apre quando l'override entra nel ramo principale, si chiude solo
	// quando un resoconto dice che nei file non c'è più.
	if status == "merged" || status == "released" {
		for _, c := range p.changes {
			if c.strategy != "override" {
				continue
			}
			if err := q.FixOverrideOpen(ctx, metricssql.FixOverrideOpenParams{ServiceID: ref2.ID, Package: c.pkg, OpenedBy: &id, OpenedAt: at}); err != nil {
				return err
			}
		}
	}
	if overrides != nil {
		lower := make([]string, len(overrides))
		for i, o := range overrides {
			lower[i] = strings.ToLower(o)
		}
		if err := q.FixOverridesClose(ctx, metricssql.FixOverridesCloseParams{ServiceID: ref2.ID, Kept: lower, ClosedAt: &at, ClosedBy: id}); err != nil {
			return err
		}
	}
	return nil
}

// finish collega il tentativo alle operazioni, ricalcola il verdetto, registra l'audit e compone la ricevuta.
func (p *fixPush) finish(ctx context.Context, actor engine.Actor) (*vulns.Receipt, error) {
	tx, q, ref2, id, status, at, number := p.tx, p.q, p.svc, p.id, p.status, p.at, p.number
	// Operazioni: il tentativo avviato da Regia si collega alla sua richiesta.
	if err := ops.LinkFixAttempt(ctx, tx, ref2.ID, p.ref, p.in.Branch, id, status, at); err != nil {
		return nil, err
	}
	if err := p.s.evaluateFix(ctx, tx, id); err != nil {
		return nil, err
	}
	verdict, err := q.FixAttemptVerdict(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := core.AuditEvent(ctx, tx, actor, "devsecops.fix_attempt", "fix_attempt", id, map[string]any{"number": number, "service": ref2.ID,
		"status": status, "strategy": p.strategy, "verdict": verdict, "changes": len(p.changes)}); err != nil {
		return nil, err
	}
	rc := &vulns.Receipt{Kind: "fix_attempt", ID: id, Service: ref2.Name, ServiceID: ref2.ID, Application: ref2.AppID, Created: p.created, Changed: true}
	rc.Summary = fmt.Sprintf("correzione FX-%d di %s: %s, verdetto %s", number, ref2.Name, FixStatusName[status], VerdictName[verdict])
	return rc, nil
}

// VerdictName dà il nome italiano, da mostrare, di ogni livello del verdetto di una correzione.
var VerdictName = map[string]string{"green": "verde", "yellow": "giallo", "red": "rosso"}

// ---------------------------------------------------------------------------
// Verdetto e ricontrollo

// FixReason è un motivo del verdetto: il livello che impone e il perché, a parole.
type FixReason struct {
	Level string `json:"level"` // green (solo informativo), yellow, red
	Code  string `json:"code"`
	Text  string `json:"text"`
}

// CritName dà il nome italiano, da mostrare, di ogni livello di criticità di un'applicazione.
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
	status := fa.Status
	e := &fixEval{level: "green", reasons: []FixReason{}}
	e.judgeStrategy(pol, fa)
	e.judgeMeasures(pol, fa)

	// Ricontrollo indipendente: la scansione e lo SBOM della nuova versione.
	recheck := "na"
	if fa.Version != "" {
		recheck, err = e.recheck(ctx, tx, q, fa, id)
		if err != nil {
			return err
		}
	}
	reasonsRaw, _ := json.Marshal(e.reasons)
	// Serve una firma se il verdetto supera quello già firmato (e non è stata respinta): la
	// richiesta parte adesso, anche se ne era già stata firmata una a un livello più basso.
	now := s.NowUTC()
	return q.FixAttemptVerdictSave(ctx, metricssql.FixAttemptVerdictSaveParams{ID: id, Verdict: e.level, Reasons: reasonsRaw, Recheck: recheck,
		Active: status != "failed" && status != "abandoned" && status != "withdrawn", Now: &now})
}

// fixEval accumula i motivi del verdetto e il livello più grave raggiunto.
type fixEval struct {
	level   string
	reasons []FixReason
}

func (e *fixEval) add(l, code, text string) {
	e.reasons = append(e.reasons, FixReason{l, code, text})
	e.level = maxLevel(e.level, l)
}

// judgeStrategy giudica la strada scelta in rapporto alla criticità dell'applicazione.
func (e *fixEval) judgeStrategy(pol FixPolicy, fa metricssql.FixAttemptForEvaluationRow) {
	strategy, crit := fa.Strategy, fa.Criticality
	c := "medium"
	if crit != nil && CritName[*crit] != "" {
		c = *crit
	}
	if strategy != "none" {
		l := pol.Matrix[strategy][c]
		e.add(l, "strategy", fmt.Sprintf("Strada: %s, su un'applicazione a criticità %s.", classText[strategy], CritName[c]))
	} else {
		e.add("yellow", "no_changes", "Il resoconto non dice quali librerie ha mosso.")
	}
}

// judgeMeasures giudica i controlli prima e dopo, le prove, la copertura e il codice toccato.
func (e *fixEval) judgeMeasures(pol FixPolicy, fa metricssql.FixAttemptForEvaluationRow) {
	checksRaw := fa.Checks
	tb, ta, lines, cb, ca := fa.TestsBefore, fa.TestsAfter, fa.CodeLines, fa.CoverageBefore, fa.CoverageAfter
	var checks []struct{ Name, Before, After string }
	_ = json.Unmarshal(checksRaw, &checks)
	measuredTests := false
	for _, ch := range checks {
		if ch.Before == "passed" && ch.After == "failed" {
			e.add("red", "regression", fmt.Sprintf("«%s» passava sulla produzione e con la correzione fallisce.", ch.Name))
		}
		if ch.Name == "test" && ch.Before != "" && ch.After != "" {
			measuredTests = true
		}
	}
	if tb != nil && ta != nil {
		measuredTests = true
		if *ta < *tb {
			e.add("red", "tests_fewer", fmt.Sprintf("Girano meno prove: %d sulla produzione, %d con la correzione.", *tb, *ta))
		}
	}
	if !measuredTests && pol.RequireTests {
		e.add("yellow", "no_tests", "Nessuna prova misurata prima e dopo la correzione.")
	}
	if cb != nil && ca != nil && *cb-*ca > pol.MaxCoverageDrop {
		e.add("red", "coverage", fmt.Sprintf("La copertura scende da %.1f%% a %.1f%% (si tollerano %.1f punti).", *cb, *ca, pol.MaxCoverageDrop))
	}
	if lines != nil && int(*lines) > pol.MaxCodeLinesGreen {
		e.add("yellow", "code", fmt.Sprintf("Cambia %d righe di codice dell'applicazione (verde fino a %d).", *lines, pol.MaxCodeLinesGreen))
	}
}

// recheck confronta la scansione e lo SBOM della nuova versione con quanto dichiarato e
// restituisce l'esito del ricontrollo.
func (e *fixEval) recheck(ctx context.Context, tx pgx.Tx, q *metricssql.Queries, fa metricssql.FixAttemptForEvaluationRow, id string) (string, error) {
	svcID, base, version, fixed := fa.ServiceID, fa.BaseVersion, fa.Version, fa.Fixed
	add := e.add
	recheck := "pending"
	reportID, err := q.FixReportLatest(ctx, metricssql.FixReportLatestParams{ServiceID: svcID, Version: version})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		add("green", "recheck_pending", fmt.Sprintf("Ricontrollo in attesa della scansione di %s.", version))
	case err != nil:
		return "", err
	default:
		recheck = "ok"
		still, err := q.FixReportStillPresent(ctx, metricssql.FixReportStillPresentParams{ReportID: reportID, Fixed: fixed})
		if err != nil {
			return "", err
		}
		if len(still) > 0 {
			recheck = "mismatch"
			add("red", "claim_mismatch", fmt.Sprintf("Dichiarate corrette ma ancora presenti nella scansione di %s: %s.", version, joinFew(still)))
		}
		if base != "" {
			intro, err := q.FixReportIntroduced(ctx, metricssql.FixReportIntroducedParams{ReportID: &reportID, ServiceID: &svcID, BaseVersion: &base})
			if err != nil {
				return "", err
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
		if err := e.judgeSbom(ctx, tx, q, svcID, base, version, id); err != nil {
			return "", err
		}
	}
	return recheck, nil
}

// judgeSbom segnala le librerie cambiate nello SBOM che il resoconto non dichiara.
func (e *fixEval) judgeSbom(ctx context.Context, tx pgx.Tx, q *metricssql.Queries, svcID, base, version, id string) error {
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
			e.add("yellow", "undeclared", fmt.Sprintf("Lo SBOM mostra %d librerie cambiate che il resoconto non dichiara: %s.", len(undeclared), joinFew(undeclared)))
		}
	}
	return nil
}
