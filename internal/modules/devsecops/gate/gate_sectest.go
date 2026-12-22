package gate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
)

// Regola del gate «security_test» (Test di sicurezza fatto): l'applicazione del rilascio ha un test concluso del
// tipo richiesto (di solito il pentest), non «non superato», non più vecchio del limite, e senza rilievi aperti
// delle gravità che bloccano. I rilievi dei test sono vulnerabilità inserite a mano, senza servizio né versione: la
// regola «vulnerabilities» (che conta le CVE dei report di ogni servizio) non li vede, li conta questa.

// RuleSectest è il tipo di regola.
const RuleSectest = "security_test"

type sectestParams struct {
	Kinds []string `json:"kinds"` // pentest | dast | code_review | audit; predefinito pentest
	// When: condizione sui fatti dell'applicazione, della richiesta e del progetto della richiesta (per esempio
	// pentest_richiesto: true); vuota = sempre.
	When string `json:"when"`
	// MaxAgeDays: età massima del test; 0 = la cadenza configurata per la criticità dell'applicazione (se non c'è, nessun limite).
	MaxAgeDays int `json:"max_age_days"`
	// BlockOn: le gravità dei rilievi aperti che bloccano; predefinito critical e high.
	BlockOn []string `json:"block_on"`
}

var sectestKinds = []string{"pentest", "dast", "code_review", "audit"}

// normSectestParams controlla e normalizza i parametri; msg non vuoto = errore da mostrare.
func normSectestParams(raw []byte) (p sectestParams, msg string) {
	if err := StrictDecode(raw, &p); err != nil {
		return p, "parametri non validi"
	}
	if len(p.Kinds) == 0 {
		p.Kinds = []string{"pentest"}
	}
	for _, k := range p.Kinds {
		if !slices.Contains(sectestKinds, k) {
			return p, "il tipo di test è pentest, dast, code_review o audit"
		}
	}
	p.Kinds = slices.Compact(slices.Sorted(slices.Values(p.Kinds)))
	if len(p.BlockOn) == 0 {
		p.BlockOn = []string{"critical", "high"}
	}
	for _, sv := range p.BlockOn {
		if !slices.Contains([]string{"critical", "high", "medium", "low"}, sv) {
			return p, "le gravità che bloccano sono critical, high, medium o low"
		}
	}
	p.BlockOn = slices.Compact(slices.Sorted(slices.Values(p.BlockOn)))
	if p.MaxAgeDays < 0 || p.MaxAgeDays > 3650 {
		return p, "l'età massima del test va da 0 (la cadenza dell'applicazione) a 3650 giorni"
	}
	p.When = strings.TrimSpace(p.When)
	if _, err := engine.ParseCondition(p.When); err != nil {
		return p, fmt.Sprintf("condizione non valida: %v", err)
	}
	return p, ""
}

// sectestKindText: l'inizio delle frasi per tipo di test (articolo e nome).
var sectestKindText = map[string][3]string{
	// «Nessun … concluso», «Il … », nome senza articolo
	"pentest":     {"Nessun pentest concluso", "Il pentest", "pentest"},
	"dast":        {"Nessun DAST concluso", "Il DAST", "DAST"},
	"code_review": {"Nessuna revisione del codice conclusa", "La revisione del codice", "revisione del codice"},
	"audit":       {"Nessun audit di sicurezza concluso", "L'audit di sicurezza", "audit di sicurezza"},
}

var sectestSeverityText = map[string][3]string{
	// singolare, plurale, ordine
	"critical": {"1 rilievo critico aperto", "{n} rilievi critici aperti", "0"},
	"high":     {"1 rilievo alto aperto", "{n} rilievi alti aperti", "1"},
	"medium":   {"1 rilievo medio aperto", "{n} rilievi medi aperti", "2"},
	"low":      {"1 rilievo basso aperto", "{n} rilievi bassi aperti", "3"},
}

func (s *Service) ruleSectest(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	p, msg := normSectestParams(r.Params)
	if msg != "" {
		return nil, engine.Invalid("params", "%s", msg)
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if p.When != "" {
		reasons, skipped, err := s.sectestWhen(ctx, tx, g, r, p, link)
		if err != nil {
			return nil, err
		}
		if skipped {
			return reasons, nil
		}
	}
	q := gatesql.New(tx)
	crit, err := q.ApplicationCriticality(ctx, g.AppID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	run := sectestRun{s: s, ctx: ctx, tx: tx, g: g, r: r, p: p, q: q, link: link, crit: crit}
	var out []GateReason
	for _, kind := range p.Kinds {
		reason, err := run.kind(kind)
		if err != nil {
			return nil, err
		}
		out = append(out, reason)
	}
	return out, nil
}

// sectestWhen valuta la condizione della regola; skipped = la condizione non è vera e la regola passa senza altro.
func (s *Service) sectestWhen(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule, p sectestParams, link string) (reasons []GateReason, skipped bool, err error) {
	cond, err := engine.ParseCondition(p.When)
	if err != nil {
		return nil, false, err
	}
	facts, err := s.sectestFacts(ctx, tx, g)
	if err != nil {
		return nil, false, err
	}
	if !cond.Eval(facts) {
		return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il test di sicurezza non è richiesto: la condizione «%s» non è vera.", p.When), link)}, true, nil
	}
	return nil, false, nil
}

// sectestRun tiene i valori condivisi dai passi di valutazione di un tipo di test.
type sectestRun struct {
	s    *Service
	ctx  context.Context
	tx   pgx.Tx
	g    *GateCtx
	r    GateRule
	p    sectestParams
	q    *gatesql.Queries
	link string
	crit *string
}

// limit calcola il limite di età del test e la sua descrizione (unità e numero).
func (u sectestRun) limit(kind string) (limit time.Time, unit string, n int, err error) {
	g, p := u.g, u.p
	months := 0
	if u.crit != nil {
		m, err := u.q.SecurityTestCadenceMonths(u.ctx, gatesql.SecurityTestCadenceMonthsParams{Kind: kind, Criticality: *u.crit})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, "", 0, err
		}
		months = int(m)
	}
	limit, unit, n = time.Time{}, "", 0
	switch {
	case p.MaxAgeDays > 0:
		limit, unit, n = g.now.AddDate(0, 0, -p.MaxAgeDays), "giorni", p.MaxAgeDays
	case months > 0:
		limit, unit, n = g.now.AddDate(0, -months, 0), "mesi", months
	}
	return limit, unit, n, nil
}

// kind valuta l'ultimo test concluso di un tipo e produce il motivo del gate.
func (u sectestRun) kind(kind string) (GateReason, error) {
	g, r, link := u.g, u.r, u.link
	txt := sectestKindText[kind]
	test, testErr := u.q.LatestConcludedSecurityTest(u.ctx, gatesql.LatestConcludedSecurityTestParams{Kind: kind, AppID: g.AppID})
	limit, unit, n, err := u.limit(kind)
	if err != nil {
		return GateReason{}, err
	}
	if errors.Is(testErr, pgx.ErrNoRows) {
		m := fmt.Sprintf("%s per %s.", txt[0], g.app.Key)
		if n > 0 {
			m = fmt.Sprintf("%s per %s negli ultimi %d %s.", txt[0], g.app.Key, n, unit)
		}
		return g.Reason(r, "fail", m, link), nil
	}
	if testErr != nil {
		return GateReason{}, testErr
	}
	if test.ConcludedAt == nil {
		return GateReason{}, errors.New("test di sicurezza concluso senza data di conclusione")
	}
	key, outcome, concluded := test.Ref, test.Outcome, *test.ConcludedAt
	testLink := u.s.elementLinkOf("security_test", key, "")
	day := concluded.In(time.UTC).Format(time.DateOnly)
	if outcome == "failed" {
		return g.Reason(r, "fail", fmt.Sprintf("%s %s non è superato.", txt[1], key), testLink), nil
	}
	if !limit.IsZero() && concluded.Before(limit) {
		return g.Reason(r, "fail", fmt.Sprintf("%s %s è scaduto: concluso il %s, più vecchio di %d %s.", txt[1], key, day, n, unit), testLink), nil
	}
	counts, err := sectestOpenCounts(u.ctx, u.tx, test.ID, g.AppID, u.p.BlockOn)
	if err != nil {
		return GateReason{}, err
	}
	if len(counts) > 0 {
		var parts []string
		for _, sv := range []string{"critical", "high", "medium", "low"} {
			if c := counts[sv]; c == 1 {
				parts = append(parts, sectestSeverityText[sv][0])
			} else if c > 1 {
				parts = append(parts, strings.ReplaceAll(sectestSeverityText[sv][1], "{n}", fmt.Sprint(c)))
			}
		}
		return g.Reason(r, "fail", fmt.Sprintf("%s %s ha %s.", txt[1], key, strings.Join(parts, ", ")), testLink), nil
	}
	return g.Reason(r, "pass", fmt.Sprintf("%s %s è in regola: concluso il %s, esito %s, nessun rilievo bloccante aperto.", txt[1], key, day, sectestOutcomeText[outcome]), testLink), nil
}

// sectestOpenCounts conta i rilievi aperti del test, per gravità fra quelle che bloccano. Testuale perché
// openStages è una lista di fasi condivisa col resto del modulo, inserita come testo: sqlc non la può esprimere.
func sectestOpenCounts(ctx context.Context, tx pgx.Tx, testID, appID string, blockOn []string) (map[string]int, error) {
	rows, err := tx.Query(ctx, `select f.severity, count(*) from findings f where f.security_test_element_id = $1 and f.application_element_id = $2
			and f.stage in `+vulns.OpenStages+` and f.severity = any($3) group by 1`, testID, appID, blockOn)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	var sev string
	var c int
	if _, err := pgx.ForEachRow(rows, []any{&sev, &c}, func() error { counts[sev] = c; return nil }); err != nil {
		return nil, err
	}
	return counts, nil
}

var sectestOutcomeText = map[string]string{"passed": "passed", "passed_with_findings": "superato con rilievi"}

// sectestFacts uniscono i fatti dell'applicazione, della richiesta e dei progetti della richiesta (i più specifici vincono).
func (s *Service) sectestFacts(ctx context.Context, tx pgx.Tx, g *GateCtx) (engine.Facts, error) {
	facts, err := s.Eng.ElementFacts(ctx, tx, g.appEl)
	if err != nil {
		return nil, err
	}
	merge := func(el *engine.Element) error {
		f, err := s.Eng.ElementFacts(ctx, tx, el)
		if err != nil {
			return err
		}
		for k, v := range f {
			facts[k] = v
		}
		return nil
	}
	// I fatti del change del rilascio (classe, tipo di intervento): una regola può dire «non per le emergenze».
	// Vengono prima della richiesta e del progetto, che sul tipo di intervento hanno l'ultima parola.
	if g.in.Change != "" {
		ca, err := plan.ChangeAuthorization(ctx, tx, g.in.Change)
		if err != nil {
			return nil, err
		}
		if ca != nil && ca.ElementID != nil {
			if ce, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, *ca.ElementID); err == nil {
				if err := merge(ce); err != nil {
					return nil, err
				}
			}
		}
	}
	if g.reqEl != nil {
		if err := merge(g.reqEl); err != nil {
			return nil, err
		}
		projectID, err := gatesql.New(tx).RequestProject(ctx, g.reqEl.ID)
		if err == nil {
			if pe, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID); err == nil {
				if err := merge(pe); err != nil {
					return nil, err
				}
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return facts, nil
}

func init() {
	pairs := [][2]string{
		{"Test di sicurezza fatto", "Security test done"},
		{"Il test di sicurezza non è richiesto: la condizione «{x}» non è vera.", "The security test is not required: the condition “{x}” is not true."},
		{"superato", "passed"},
		{"superato con rilievi", "passed with findings"},
	}
	for _, k := range sectestKinds {
		t := sectestKindText[k]
		en := map[string][2]string{
			"pentest":     {"No penetration test concluded", "The penetration test"},
			"dast":        {"No DAST concluded", "The DAST"},
			"code_review": {"No code review concluded", "The code review"},
			"audit":       {"No security audit concluded", "The security audit"},
		}[k]
		pairs = append(pairs,
			[2]string{t[0] + " per {a}.", en[0] + " for {a}."},
			[2]string{t[0] + " per {a} negli ultimi {n} giorni.", en[0] + " for {a} in the last {n} days."},
			[2]string{t[0] + " per {a} negli ultimi {n} mesi.", en[0] + " for {a} in the last {n} months."},
			[2]string{t[1] + " {t} non è superato.", en[1] + " {t} did not pass."},
			[2]string{t[1] + " {t} è scaduto: concluso il {d}, più vecchio di {n} giorni.", en[1] + " {t} has expired: concluded on {d}, older than {n} days."},
			[2]string{t[1] + " {t} è scaduto: concluso il {d}, più vecchio di {n} mesi.", en[1] + " {t} has expired: concluded on {d}, older than {n} months."},
			[2]string{t[1] + " {t} ha {x}.", en[1] + " {t} has {x}."},
			[2]string{t[1] + " {t} è in regola: concluso il {d}, esito {o}, nessun rilievo bloccante aperto.", en[1] + " {t} is in order: concluded on {d}, outcome {o}, no blocking finding open."},
		)
	}
	for _, sv := range []string{"critical", "high", "medium", "low"} {
		t := sectestSeverityText[sv]
		en := map[string][2]string{
			"critical": {"1 critical finding open", "{n} critical findings open"},
			"high":     {"1 high finding open", "{n} high findings open"},
			"medium":   {"1 medium finding open", "{n} medium findings open"},
			"low":      {"1 low finding open", "{n} low findings open"},
		}[sv]
		pairs = append(pairs, [2]string{t[0], en[0]}, [2]string{t[1], en[1]})
	}
	i18n.RegisterPhrases(pairs)
}
