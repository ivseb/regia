package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Tipi di ciclo (migrazione 0330). L'elenco è fisso nel codice: i nomi si traducono, non si configurano.
const (
	KindSystem      = "system"
	KindIntegration = "integration"
	KindAcceptance  = "acceptance"
	KindRegression  = "regression"
	KindPerformance = "performance"
	KindSecurity    = "security"
)

// CycleKinds sono i tipi ammessi, nell'ordine in cui si mostrano.
var CycleKinds = []string{KindSystem, KindIntegration, KindAcceptance, KindRegression, KindPerformance, KindSecurity}

func validKind(k string) bool { return slices.Contains(CycleKinds, k) }

// DefectLimits: quanti difetti aperti per gravità sono tollerati (nullo = la gravità non conta).
type DefectLimits struct {
	Critical *int `json:"critical,omitempty"`
	High     *int `json:"high,omitempty"`
	Medium   *int `json:"medium,omitempty"`
}

// ExitCriteria sono i criteri di uscita di un ciclo. I campi assenti seguono i predefiniti del tipo.
type ExitCriteria struct {
	MinExecutedPct      *int          `json:"min_executed_pct,omitempty"`
	MaxFailed           *int          `json:"max_failed,omitempty"`
	MaxBlocked          *int          `json:"max_blocked,omitempty"`
	MaxOpenDefects      *DefectLimits `json:"max_open_defects,omitempty"`
	RequirementsCovered *bool         `json:"requirements_covered,omitempty"`
}

func intp(n int) *int { return &n }

func (c *ExitCriteria) validate() error {
	bad := func(field string) error {
		return engine.InvalidCode("validation.testing.exit_criteria", field, "criteri di uscita non validi: i numeri vanno da 0 a 100000 e la percentuale da 0 a 100")
	}
	if c.MinExecutedPct != nil && (*c.MinExecutedPct < 0 || *c.MinExecutedPct > 100) {
		return bad("min_executed_pct")
	}
	for _, n := range []*int{c.MaxFailed, c.MaxBlocked} {
		if n != nil && (*n < 0 || *n > 100000) {
			return bad("exit_criteria")
		}
	}
	if d := c.MaxOpenDefects; d != nil {
		for _, n := range []*int{d.Critical, d.High, d.Medium} {
			if n != nil && (*n < 0 || *n > 100000) {
				return bad("max_open_defects")
			}
		}
	}
	return nil
}

// over sovrappone i campi presenti di o a c.
func (c ExitCriteria) over(o *ExitCriteria) ExitCriteria {
	if o == nil {
		return c
	}
	if o.MinExecutedPct != nil {
		c.MinExecutedPct = o.MinExecutedPct
	}
	if o.MaxFailed != nil {
		c.MaxFailed = o.MaxFailed
	}
	if o.MaxBlocked != nil {
		c.MaxBlocked = o.MaxBlocked
	}
	if o.RequirementsCovered != nil {
		c.RequirementsCovered = o.RequirementsCovered
	}
	if o.MaxOpenDefects != nil {
		d := DefectLimits{}
		if c.MaxOpenDefects != nil {
			d = *c.MaxOpenDefects
		}
		if o.MaxOpenDefects.Critical != nil {
			d.Critical = o.MaxOpenDefects.Critical
		}
		if o.MaxOpenDefects.High != nil {
			d.High = o.MaxOpenDefects.High
		}
		if o.MaxOpenDefects.Medium != nil {
			d.Medium = o.MaxOpenDefects.Medium
		}
		c.MaxOpenDefects = &d
	}
	return c
}

// DefaultExit sono i criteri predefiniti del tipo. Per l'accettazione: tutto eseguito, niente
// fallito o bloccato, nessun difetto bloccante o alto aperto, ogni requisito provato da un caso.
func DefaultExit(kind string) ExitCriteria {
	c := ExitCriteria{MinExecutedPct: intp(100), MaxFailed: intp(0), MaxBlocked: intp(0),
		MaxOpenDefects: &DefectLimits{Critical: intp(0), High: intp(0)}}
	if kind == KindAcceptance {
		t := true
		c.RequirementsCovered = &t
	}
	return c
}

// ExitLine è una riga dei criteri di uscita con il suo esito.
type ExitLine struct {
	Key   string   `json:"key"` // executed, failed, blocked, defects_critical, defects_high, defects_medium, requirements
	Want  int      `json:"want"`
	Got   int      `json:"got"`
	Total int      `json:"total"`
	Ok    bool     `json:"ok"`
	Items []string `json:"items"` // casi o elementi che spiegano la riga (al massimo 6)
	Text  string   `json:"text"`  // la frase per chi non è tecnico, nella lingua di chi chiede
}

// ExitResult è l'esito dei criteri di uscita di un ciclo.
type ExitResult struct {
	Met      bool         `json:"met"`
	Kind     string       `json:"kind"`
	Criteria ExitCriteria `json:"criteria"` // quelli in vigore: predefiniti del tipo, dell'organizzazione e del ciclo
	Lines    []ExitLine   `json:"lines"`
}

// effectiveCriteria compone predefiniti del tipo, predefiniti dell'organizzazione e criteri del ciclo.
func effectiveCriteria(ctx context.Context, tx pgx.Tx, kind string, own *ExitCriteria) (ExitCriteria, error) {
	c := DefaultExit(kind)
	var raw []byte
	err := tx.QueryRow(ctx, `select exit_defaults -> $1::text from testing_settings`, kind).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	if len(raw) > 0 && string(raw) != "null" {
		var d ExitCriteria
		if json.Unmarshal(raw, &d) == nil {
			c = c.over(&d)
		}
	}
	return c.over(own), nil
}

// CycleExit valuta i criteri di uscita del ciclo sullo stato di adesso.
func (s *Service) CycleExit(ctx context.Context, tx pgx.Tx, cycleID string) (*ExitResult, error) {
	var kind *string
	var rawOwn []byte
	var origin string
	err := tx.QueryRow(ctx, `select cycle_kind, exit_criteria, origin from test_sets where id::text = $1`, cycleID).Scan(&kind, &rawOwn, &origin)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	}
	if err != nil {
		return nil, err
	}
	var own *ExitCriteria
	if len(rawOwn) > 0 {
		own = &ExitCriteria{}
		if err := json.Unmarshal(rawOwn, own); err != nil {
			return nil, err
		}
	}
	k := sqlval.Deref(kind)
	crit, err := effectiveCriteria(ctx, tx, k, own)
	if err != nil {
		return nil, err
	}
	res := &ExitResult{Kind: k, Criteria: crit, Lines: []ExitLine{}, Met: true}
	add := func(l ExitLine) {
		if l.Items == nil {
			l.Items = []string{}
		}
		l.Text = exitText(ctx, l)
		res.Lines = append(res.Lines, l)
		if !l.Ok {
			res.Met = false
		}
	}
	// Casi del ciclo per stato, con le chiavi di quelli che non vanno.
	rows, err := tx.Query(ctx, `select coalesce(c.ref, i.test_key) || case when i.variant='' then '' else ' · '||i.variant end, i.status from test_set_items i
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id
		where i.test_set_id::text = $1 order by i.position, i.test_key`, cycleID)
	if err != nil {
		return nil, err
	}
	var planned, na, passed, failed, blocked, executed int
	var failedKeys, blockedKeys, missingKeys []string
	var key, status string
	if _, err := pgx.ForEachRow(rows, []any{&key, &status}, func() error {
		planned++
		switch status {
		case "na":
			na++
		case "passed":
			passed++
			executed++
		case "failed":
			failed++
			executed++
			failedKeys = append(failedKeys, key)
		case "blocked":
			blocked++
			missingKeys = append(missingKeys, key)
			blockedKeys = append(blockedKeys, key)
		default:
			missingKeys = append(missingKeys, key)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	base := planned - na
	if crit.MinExecutedPct != nil {
		need := (*crit.MinExecutedPct*base + 99) / 100
		ok := base > 0 && executed >= need
		add(ExitLine{Key: "executed", Want: *crit.MinExecutedPct, Got: executed, Total: base, Ok: ok, Items: first(missingKeys, 6)})
	}
	if crit.MaxFailed != nil {
		add(ExitLine{Key: "failed", Want: *crit.MaxFailed, Got: failed, Total: base, Ok: failed <= *crit.MaxFailed, Items: first(failedKeys, 6)})
	}
	if crit.MaxBlocked != nil {
		add(ExitLine{Key: "blocked", Want: *crit.MaxBlocked, Got: blocked, Total: base, Ok: blocked <= *crit.MaxBlocked, Items: first(blockedKeys, 6)})
	}
	if d := crit.MaxOpenDefects; d != nil {
		for _, x := range []struct {
			sev  string
			want *int
		}{{"critical", d.Critical}, {"high", d.High}, {"medium", d.Medium}} {
			if x.want == nil {
				continue
			}
			rows, err := tx.Query(ctx, `select coalesce(e.ref, d.external_id) from test_defects d
				left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
				where d.open and d.severity = $2 and $1::uuid = any(d.test_set_ids) order by d.first_seen_at`, cycleID, x.sev)
			if err != nil {
				return nil, err
			}
			keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return nil, err
			}
			add(ExitLine{Key: "defects_" + x.sev, Want: *x.want, Got: len(keys), Ok: len(keys) <= *x.want, Items: first(keys, 6)})
		}
	}
	if crit.RequirementsCovered != nil && *crit.RequirementsCovered {
		// Ogni elemento verificato dai casi del ciclo ha almeno un caso eseguito con esito.
		rows, err := tx.Query(ctx, `select t.ref, bool_or(i.status in ('passed', 'failed')) as proved
			from test_set_items i
			join relations r on r.tenant_id = i.tenant_id and r.source_id = i.test_case_id
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
			join elements t on t.tenant_id = r.tenant_id and t.id = r.target_id and t.deleted_at is null
			where i.test_set_id::text = $1 and i.status <> 'na'
			group by t.id, t.ref, t.number order by t.number`, cycleID, RelVerifies)
		if err != nil {
			return nil, err
		}
		var total int
		var missing []string
		var ref string
		var proved bool
		if _, err := pgx.ForEachRow(rows, []any{&ref, &proved}, func() error {
			total++
			if !proved {
				missing = append(missing, ref)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		add(ExitLine{Key: "requirements", Want: 1, Got: total - len(missing), Total: total, Ok: total > 0 && len(missing) == 0, Items: first(missing, 6)})
	}
	return res, nil
}

func first(l []string, n int) []string {
	if len(l) > n {
		return l[:n]
	}
	return l
}

// UnmetText elenca le righe non soddisfatte in una frase sola (per l'errore della richiesta).
func (r *ExitResult) UnmetText() string {
	var parts []string
	for _, l := range r.Lines {
		if !l.Ok {
			parts = append(parts, l.Text)
		}
	}
	return strings.Join(parts, "; ")
}

func exitText(ctx context.Context, l ExitLine) string {
	items := strings.Join(l.Items, ", ")
	p := i18n.P{"want": itoa(l.Want), "got": itoa(l.Got), "total": itoa(l.Total), "items": items}
	suffix := ""
	if items != "" && !l.Ok {
		suffix = i18n.Tc(ctx, "testing.exit.items", p)
	}
	key := "testing.exit." + l.Key
	if l.Total == 0 && (l.Key == "executed" || l.Key == "requirements") {
		return i18n.Tc(ctx, key+".empty", p)
	}
	if l.Ok {
		key += ".ok"
	} else {
		key += ".no"
	}
	if l.Key == "executed" && !l.Ok {
		need := (l.Want*l.Total + 99) / 100
		p["missing"] = itoa(max(need-l.Got, 0))
	}
	if !i18n.Has(key) {
		return l.Key
	}
	return i18n.Tc(ctx, key, p) + suffix
}
