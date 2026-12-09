package report

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Indicatori configurabili (C15, piano §4.13). Il catalogo delle misure sta in measures.go; il pacchetto di
// partenza in starter/indicatori.json; il calcolo a tempo (ogni ora) in indicator_compute.go.

var (
	indicatorKeyRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	indicatorAggs     = []string{"ratio", "count", "avg", "max"}
	indicatorUnits    = []string{"percent", "count", "days"}
	indicatorDirs     = []string{"higher_better", "lower_better"}
	indicatorStatuses = []string{"ok", "warn", "alert", "nodata"}
)

//go:embed starter/indicatori.json
var starterIndicators []byte

// MeasureRef è una misura con i suoi parametri.
type MeasureRef struct {
	Measure string         `json:"measure"`
	Params  map[string]any `json:"params"`
}

// Breakdown dice per quale campo si scompone il numeratore.
type Breakdown struct {
	Field string `json:"field"`
}

// Missing è un parametro ancora da completare.
type Missing struct {
	Measure string `json:"measure"`
	Param   string `json:"param"`
}

// Value è un valore calcolato.
type Value struct {
	PeriodStart string         `json:"period_start"`
	PeriodEnd   string         `json:"period_end"`
	Breakdown   *string        `json:"breakdown_value"`
	Numerator   *float64       `json:"numerator"`
	Denominator *float64       `json:"denominator"`
	Value       *float64       `json:"value"`
	Status      string         `json:"status"`
	Note        string         `json:"note"`
	Detail      map[string]any `json:"detail"`
	ComputedAt  time.Time      `json:"computed_at"`
}

// IndicatorView è un indicatore con l'ultimo valore, l'andamento e la scomposizione.
type IndicatorView struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Area        string      `json:"area"`
	Numerator   MeasureRef  `json:"numerator"`
	Denominator *MeasureRef `json:"denominator"`
	Aggregate   string      `json:"aggregate"`
	Unit        string      `json:"unit"`
	Period      string      `json:"period"`
	Target      *float64    `json:"target"`
	Direction   string      `json:"direction"`
	Warn        *float64    `json:"warn"`
	Alert       *float64    `json:"alert"`
	Breakdown   *Breakdown  `json:"breakdown"`
	Source      string      `json:"source"`
	Enabled     bool        `json:"enabled"`
	Starter     bool        `json:"starter"`
	CreatedAt   time.Time   `json:"created_at"`
	// Il valore corrente (null se non è mai stato calcolato), l'andamento (dal più vecchio) e la
	// scomposizione del periodo corrente.
	Current *Value  `json:"current"`
	History []Value `json:"history"`
	Parts   []Value `json:"parts"`
	// Da completare (parametri vuoti) e misure che il catalogo non ha.
	Missing     []Missing `json:"missing"`
	Unavailable []string  `json:"unavailable"`
}

// IndicatorInput è il corpo di creazione e modifica. In modifica i campi assenti restano com'erano;
// Clear* azzerano ciò che altrimenti non si può dire a null.
type IndicatorInput struct {
	Key            *string     `json:"key"`
	Name           *string     `json:"name"`
	Description    *string     `json:"description"`
	Area           *string     `json:"area"`
	Numerator      *MeasureRef `json:"numerator"`
	Denominator    *MeasureRef `json:"denominator"`
	Aggregate      *string     `json:"aggregate"`
	Unit           *string     `json:"unit"`
	Period         *string     `json:"period"`
	Target         *float64    `json:"target"`
	ClearTarget    bool        `json:"clear_target"`
	Direction      *string     `json:"direction"`
	Warn           *float64    `json:"warn"`
	ClearWarn      bool        `json:"clear_warn"`
	Alert          *float64    `json:"alert"`
	ClearAlert     bool        `json:"clear_alert"`
	Breakdown      *Breakdown  `json:"breakdown"`
	ClearBreakdown bool        `json:"clear_breakdown"`
	Source         *string     `json:"source"`
	Enabled        *bool       `json:"enabled"`
}

// CanConfigureIndicators: chi amministra o governa il portafoglio.
func CanConfigureIndicators(a engine.Actor) bool {
	return a.Has(rbac.TenantAdmin) || a.Has(rbac.PortfolioAdmin)
}

// ---------------------------------------------------------------------------
// Stato

// IndicatorStatus dà lo stato di un valore secondo direzione e soglie. Senza valore è «nodata», mai verde.
// Senza soglia di attenzione vale l'obiettivo; senza soglia di allarme non c'è allarme.
func IndicatorStatus(v *float64, direction string, target, warn, alert *float64) string {
	if v == nil || math.IsNaN(*v) {
		return "nodata"
	}
	if warn == nil {
		warn = target
	}
	if direction == "higher_better" {
		switch {
		case alert != nil && *v < *alert:
			return "alert"
		case warn != nil && *v < *warn:
			return "warn"
		}
		return "ok"
	}
	switch {
	case alert != nil && *v > *alert:
		return "alert"
	case warn != nil && *v > *warn:
		return "warn"
	}
	return "ok"
}

// ---------------------------------------------------------------------------
// Lettura

const indicatorCols = `i.id::text, i.key, i.name, i.description, i.area, i.numerator, i.denominator, i.aggregate, i.unit, i.period,
	i.target::float8, i.direction, i.warn::float8, i.alert::float8, i.breakdown, i.source, i.enabled, i.starter, i.created_at`

func scanIndicator(r pgx.Row) (*IndicatorView, error) {
	var in IndicatorView
	var num, den, br []byte
	if err := r.Scan(&in.ID, &in.Key, &in.Name, &in.Description, &in.Area, &num, &den, &in.Aggregate, &in.Unit, &in.Period,
		&in.Target, &in.Direction, &in.Warn, &in.Alert, &br, &in.Source, &in.Enabled, &in.Starter, &in.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(num, &in.Numerator); err != nil {
		return nil, err
	}
	if in.Numerator.Params == nil {
		in.Numerator.Params = map[string]any{}
	}
	if len(den) > 0 && string(den) != "null" {
		in.Denominator = &MeasureRef{}
		if err := json.Unmarshal(den, in.Denominator); err != nil {
			return nil, err
		}
		if in.Denominator.Params == nil {
			in.Denominator.Params = map[string]any{}
		}
	}
	if len(br) > 0 && string(br) != "null" {
		in.Breakdown = &Breakdown{}
		if err := json.Unmarshal(br, in.Breakdown); err != nil {
			return nil, err
		}
	}
	in.History, in.Parts, in.Missing, in.Unavailable = []Value{}, []Value{}, []Missing{}, []string{}
	return &in, nil
}

// translate porta i testi di sistema (nome, descrizione, fonte del pacchetto) nella lingua di chi legge.
func translateIndicator(ctx context.Context, in *IndicatorView) {
	if !in.Starter {
		return
	}
	l := i18n.Lang(ctx)
	in.Name, in.Description, in.Source = i18n.Name(l, in.Name), i18n.Name(l, in.Description), i18n.Name(l, in.Source)
}

// Indicators elenca gli indicatori con valore corrente, andamento (ultimi 6 periodi) e scomposizione.
func (s *Service) Indicators(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]*IndicatorView, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `select `+indicatorCols+` from indicators i order by i.starter desc, i.created_at, i.key`)
	if err != nil {
		return nil, err
	}
	var out []*IndicatorView
	for rows.Next() {
		in, err := scanIndicator(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, in)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachValues(ctx, tx, out, 6); err != nil {
		return nil, err
	}
	for _, in := range out {
		s.annotate(in)
		translateIndicator(ctx, in)
	}
	return out, nil
}

// GetIndicator legge un indicatore, per id o per chiave, con un andamento di 12 periodi.
func (s *Service) GetIndicator(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*IndicatorView, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	in, err := s.loadIndicator(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := s.attachValues(ctx, tx, []*IndicatorView{in}, 12); err != nil {
		return nil, err
	}
	s.annotate(in)
	translateIndicator(ctx, in)
	return in, nil
}

func (s *Service) loadIndicator(ctx context.Context, tx pgx.Tx, ref string) (*IndicatorView, error) {
	in, err := scanIndicator(tx.QueryRow(ctx, `select `+indicatorCols+` from indicators i where i.key = $1 or i.id::text = $1`, ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("indicator", ref, "indicatore inesistente")
	}
	return in, err
}

// annotate dice cosa resta da completare e quali misure mancano dal catalogo.
func (s *Service) annotate(in *IndicatorView) {
	check := func(ref *MeasureRef) {
		if ref == nil {
			return
		}
		m, ok := s.MeasureByName(ref.Measure)
		if !ok {
			if !contains(in.Unavailable, ref.Measure) {
				in.Unavailable = append(in.Unavailable, ref.Measure)
			}
			return
		}
		if m.Missing != nil {
			for _, p := range m.Missing(ref.Params) {
				in.Missing = append(in.Missing, Missing{Measure: ref.Measure, Param: p})
			}
		}
	}
	check(&in.Numerator)
	if in.Aggregate == "ratio" {
		check(in.Denominator)
	}
	if in.Breakdown != nil && strings.TrimSpace(in.Breakdown.Field) == "" {
		in.Missing = append(in.Missing, Missing{Measure: in.Numerator.Measure, Param: "breakdown"})
	}
}

const valueCols = `v.indicator_id::text, v.period_start::text, v.period_end::text, v.breakdown_value, v.numerator::float8, v.denominator::float8,
	v.value::float8, v.status, v.note, v.detail, v.computed_at`

func scanValue(r pgx.Row) (string, Value, error) {
	var id string
	var v Value
	var detail []byte
	if err := r.Scan(&id, &v.PeriodStart, &v.PeriodEnd, &v.Breakdown, &v.Numerator, &v.Denominator, &v.Value, &v.Status, &v.Note, &detail, &v.ComputedAt); err != nil {
		return "", v, err
	}
	v.Detail = map[string]any{}
	_ = json.Unmarshal(detail, &v.Detail)
	return id, v, nil
}

// attachValues riempie Current, History (gli ultimi n totali) e Parts (la scomposizione dell'ultimo periodo).
func (s *Service) attachValues(ctx context.Context, tx pgx.Tx, list []*IndicatorView, n int) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[string]*IndicatorView{}
	ids := make([]string, 0, len(list))
	for _, in := range list {
		byID[in.ID] = in
		ids = append(ids, in.ID)
	}
	rows, err := tx.Query(ctx, `select `+valueCols+` from (
			select *, row_number() over (partition by indicator_id order by period_start desc) rn
			from indicator_values where breakdown_value is null and indicator_id::text = any($1)) v
		where v.rn <= $2 order by v.indicator_id, v.period_start`, ids, n)
	if err != nil {
		return err
	}
	for rows.Next() {
		id, v, err := scanValue(rows)
		if err != nil {
			rows.Close()
			return err
		}
		in := byID[id]
		in.History = append(in.History, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, in := range list {
		if len(in.History) > 0 {
			cur := in.History[len(in.History)-1]
			in.Current = &cur
		}
	}
	rows, err = tx.Query(ctx, `select `+valueCols+` from indicator_values v
		where v.breakdown_value is not null and v.indicator_id::text = any($1)
		  and v.period_start = (select max(t.period_start) from indicator_values t where t.indicator_id = v.indicator_id and t.breakdown_value is null)
		order by v.indicator_id, v.value desc nulls last, v.breakdown_value`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		id, v, err := scanValue(rows)
		if err != nil {
			return err
		}
		byID[id].Parts = append(byID[id].Parts, v)
	}
	return rows.Err()
}

// ---------------------------------------------------------------------------
// Scrittura

func codeErr(code, field, msg string) error { return engine.InvalidCode(code, field, "%s", msg) }

func finite(v *float64) bool { return v == nil || (!math.IsNaN(*v) && !math.IsInf(*v, 0)) }

// cleanRef controlla la misura e tiene solo i parametri dichiarati, con il tipo giusto.
func (s *Service) cleanRef(ctx context.Context, tx pgx.Tx, field string, ref *MeasureRef) (*MeasureRef, error) {
	if ref == nil || strings.TrimSpace(ref.Measure) == "" {
		return nil, codeErr("validation.indicatori.measure_required", field, "scegli la misura")
	}
	m, ok := s.MeasureByName(ref.Measure)
	if !ok {
		return nil, engine.InvalidParams("validation.indicatori.measure_unknown", field, map[string]any{"measure": ref.Measure}, "la misura «%s» non è nel catalogo", ref.Measure)
	}
	out := &MeasureRef{Measure: m.Name, Params: map[string]any{}}
	for _, pd := range m.Params {
		if _, present := ref.Params[pd.Key]; !present {
			continue
		}
		switch pd.Kind {
		case ParamBool:
			out.Params[pd.Key] = pBool(ref.Params, pd.Key)
		case ParamNumber:
			f := pNum(ref.Params, pd.Key, math.NaN())
			if math.IsNaN(f) || math.IsInf(f, 0) {
				continue
			}
			out.Params[pd.Key] = f
		case ParamEnum:
			sv := pStr(ref.Params, pd.Key)
			if sv == "" {
				continue
			}
			if !contains(pd.Options, sv) {
				return nil, engine.InvalidParams("validation.indicatori.param_invalid", field+".params."+pd.Key, map[string]any{"param": pd.Key}, "valore non ammesso per «%s»", pd.Key)
			}
			out.Params[pd.Key] = sv
		case ParamEnumList:
			l := PList(ref.Params, pd.Key)
			for _, x := range l {
				if !contains(pd.Options, x) {
					return nil, engine.InvalidParams("validation.indicatori.param_invalid", field+".params."+pd.Key, map[string]any{"param": pd.Key}, "valore non ammesso per «%s»", pd.Key)
				}
			}
			if len(l) > 0 {
				out.Params[pd.Key] = l
			}
		default:
			sv := pStr(ref.Params, pd.Key)
			if len([]rune(sv)) > 500 {
				return nil, codeErr("validation.too_long", field+".params."+pd.Key, "testo troppo lungo")
			}
			out.Params[pd.Key] = sv
		}
	}
	// La ricerca si prova subito: una query scritta male si dice a chi configura, non al calcolo di domani.
	if m.Name == "elementi" {
		if q := pStr(out.Params, "query"); q != "" {
			sp, err := tx.Begin(ctx)
			if err != nil {
				return nil, err
			}
			_, serr := s.eng.Search(ctx, sp, engine.Actor{Permissions: []string{"*"}}, q, 1, "")
			_ = sp.Rollback(ctx)
			var ve *engine.ValidationError
			var qe *engine.QueryError
			switch {
			case errors.As(serr, &qe):
				return nil, engine.InvalidParams("validation.indicatori.query_invalid", field+".params.query", map[string]any{"detail": qe.Msg}, "la ricerca non è valida: %s", qe.Msg)
			case errors.As(serr, &ve):
				return nil, engine.InvalidParams("validation.indicatori.query_invalid", field+".params.query", map[string]any{"detail": ve.Msg}, "la ricerca non è valida: %s", ve.Msg)
			}
			if serr != nil {
				return nil, serr
			}
		}
	}
	return out, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// CreateIndicator crea un indicatore e lo calcola subito.
func (s *Service) CreateIndicator(ctx context.Context, tx pgx.Tx, actor engine.Actor, in IndicatorInput) (*IndicatorView, error) {
	if !CanConfigureIndicators(actor) {
		return nil, engine.ErrForbidden
	}
	cur := &IndicatorView{Aggregate: "count", Unit: "count", Period: "now", Direction: "lower_better", Enabled: true}
	if err := s.applyInput(ctx, tx, cur, in, true); err != nil {
		return nil, err
	}
	id := db.NewID()
	num, _ := json.Marshal(cur.Numerator)
	var den, br any
	if cur.Denominator != nil {
		b, _ := json.Marshal(cur.Denominator)
		den = b
	}
	if cur.Breakdown != nil {
		b, _ := json.Marshal(cur.Breakdown)
		br = b
	}
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from indicators where key = $1)`, cur.Key).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, engine.InvalidParams("validation.indicatori.key_taken", "key", map[string]any{"key": cur.Key}, "esiste già un indicatore con la chiave «%s»", cur.Key)
	}
	if _, err := tx.Exec(ctx, `insert into indicators (tenant_id, id, key, name, description, area, numerator, denominator, aggregate, unit, period,
		target, direction, warn, alert, breakdown, source, enabled, created_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		id, cur.Key, cur.Name, cur.Description, cur.Area, num, den, cur.Aggregate, cur.Unit, cur.Period,
		cur.Target, cur.Direction, cur.Warn, cur.Alert, br, cur.Source, cur.Enabled, nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "report.indicator.create", EntityType: "indicator", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"key": cur.Key}}); err != nil {
		return nil, err
	}
	if err := s.ComputeByID(ctx, tx, id); err != nil {
		return nil, err
	}
	return s.GetIndicator(ctx, tx, actor, id)
}

// UpdateIndicator modifica un indicatore e lo ricalcola.
func (s *Service) UpdateIndicator(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in IndicatorInput) (*IndicatorView, error) {
	if !CanConfigureIndicators(actor) {
		return nil, engine.ErrForbidden
	}
	cur, err := s.loadIndicator(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if in.Key != nil && *in.Key != cur.Key {
		return nil, codeErr("validation.indicatori.key_fixed", "key", "la chiave non si cambia")
	}
	if err := s.applyInput(ctx, tx, cur, in, false); err != nil {
		return nil, err
	}
	num, _ := json.Marshal(cur.Numerator)
	var den, br any
	if cur.Denominator != nil {
		b, _ := json.Marshal(cur.Denominator)
		den = b
	}
	if cur.Breakdown != nil {
		b, _ := json.Marshal(cur.Breakdown)
		br = b
	}
	if _, err := tx.Exec(ctx, `update indicators set name = $2, description = $3, area = $4, numerator = $5, denominator = $6, aggregate = $7, unit = $8,
		period = $9, target = $10, direction = $11, warn = $12, alert = $13, breakdown = $14, source = $15, enabled = $16, updated_at = now()
		where id::text = $1`,
		cur.ID, cur.Name, cur.Description, cur.Area, num, den, cur.Aggregate, cur.Unit, cur.Period,
		cur.Target, cur.Direction, cur.Warn, cur.Alert, br, cur.Source, cur.Enabled); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "report.indicator.update", EntityType: "indicator", EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"key": cur.Key}}); err != nil {
		return nil, err
	}
	if err := s.ComputeByID(ctx, tx, cur.ID); err != nil {
		return nil, err
	}
	return s.GetIndicator(ctx, tx, actor, cur.ID)
}

// DeleteIndicator toglie un indicatore con i suoi valori.
func (s *Service) DeleteIndicator(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	if !CanConfigureIndicators(actor) {
		return engine.ErrForbidden
	}
	cur, err := s.loadIndicator(ctx, tx, ref)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from indicators where id::text = $1`, cur.ID); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "report.indicator.delete", EntityType: "indicator", EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"key": cur.Key}})
}

// applyInput porta i campi del corpo sull'indicatore, controllandoli.
func (s *Service) applyInput(ctx context.Context, tx pgx.Tx, cur *IndicatorView, in IndicatorInput, create bool) error {
	if create {
		if in.Key == nil || !indicatorKeyRe.MatchString(strings.TrimSpace(*in.Key)) {
			return codeErr("validation.indicatori.key_invalid", "key", "la chiave usa minuscole, cifre e _ e comincia con una lettera")
		}
		cur.Key = strings.TrimSpace(*in.Key)
	}
	if in.Name != nil {
		cur.Name = strings.TrimSpace(*in.Name)
	}
	if cur.Name == "" {
		return engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if len([]rune(cur.Name)) > 160 {
		return engine.InvalidCode("validation.too_long", "name", "il nome è troppo lungo")
	}
	if in.Description != nil {
		cur.Description = strings.TrimSpace(*in.Description)
	}
	if in.Area != nil {
		cur.Area = strings.TrimSpace(*in.Area)
	}
	if in.Source != nil {
		cur.Source = strings.TrimSpace(*in.Source)
	}
	if len([]rune(cur.Description)) > 2000 || len([]rune(cur.Area)) > 60 || len([]rune(cur.Source)) > 300 {
		return engine.InvalidCode("validation.too_long", "description", "un testo è troppo lungo")
	}
	if in.Aggregate != nil {
		cur.Aggregate = *in.Aggregate
	}
	if !contains(indicatorAggs, cur.Aggregate) {
		return codeErr("validation.indicatori.aggregate_invalid", "aggregate", "aggregazione non ammessa")
	}
	if in.Unit != nil {
		cur.Unit = *in.Unit
	}
	if !contains(indicatorUnits, cur.Unit) {
		return codeErr("validation.indicatori.unit_invalid", "unit", "unità non ammessa")
	}
	if in.Period != nil {
		cur.Period = *in.Period
	}
	if !contains(indicatorPeriods, cur.Period) {
		return codeErr("validation.indicatori.period_invalid", "period", "periodo non ammesso")
	}
	if in.Direction != nil {
		cur.Direction = *in.Direction
	}
	if !contains(indicatorDirs, cur.Direction) {
		return codeErr("validation.indicatori.direction_invalid", "direction", "direzione non ammessa")
	}
	if !finite(in.Target) || !finite(in.Warn) || !finite(in.Alert) {
		return engine.InvalidCode("validation.invalid_value", "target", "numero non valido")
	}
	if in.Target != nil || in.ClearTarget {
		cur.Target = in.Target
	}
	if in.Warn != nil || in.ClearWarn {
		cur.Warn = in.Warn
	}
	if in.Alert != nil || in.ClearAlert {
		cur.Alert = in.Alert
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	if in.Numerator != nil || create {
		r, err := s.cleanRef(ctx, tx, "numerator", in.Numerator)
		if err != nil {
			return err
		}
		cur.Numerator = *r
	}
	if cur.Aggregate == "ratio" {
		if in.Denominator != nil {
			r, err := s.cleanRef(ctx, tx, "denominator", in.Denominator)
			if err != nil {
				return err
			}
			cur.Denominator = r
		}
		if cur.Denominator == nil {
			return codeErr("validation.indicatori.denominator_required", "denominator", "un rapporto ha bisogno del denominatore")
		}
	} else {
		cur.Denominator = nil
	}
	if in.ClearBreakdown {
		cur.Breakdown = nil
	}
	if in.Breakdown != nil {
		f := strings.TrimSpace(in.Breakdown.Field)
		if f == "" {
			cur.Breakdown = nil
		} else {
			cur.Breakdown = &Breakdown{Field: f}
		}
	}
	if cur.Breakdown != nil {
		if m, ok := s.MeasureByName(cur.Numerator.Measure); ok && !m.Breakdown {
			return codeErr("validation.indicatori.breakdown_unsupported", "breakdown", "questa misura non si scompone")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Pacchetto di partenza

type starterEntry struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Area        string      `json:"area"`
	Numerator   MeasureRef  `json:"numerator"`
	Denominator *MeasureRef `json:"denominator"`
	Aggregate   string      `json:"aggregate"`
	Unit        string      `json:"unit"`
	Period      string      `json:"period"`
	Target      *float64    `json:"target"`
	Direction   string      `json:"direction"`
	Warn        *float64    `json:"warn"`
	Alert       *float64    `json:"alert"`
	Breakdown   *Breakdown  `json:"breakdown"`
	Source      string      `json:"source"`
}

// StarterKeys sono le chiavi del pacchetto di partenza.
func StarterKeys() []string {
	var es []starterEntry
	_ = json.Unmarshal(starterIndicators, &es)
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Key
	}
	return out
}

// InstallStarter aggiunge gli indicatori del pacchetto che mancano (per chiave): idempotente. Restituisce le
// chiavi aggiunte. Non calcola: lo fa il chiamante o il job.
func InstallStarter(ctx context.Context, tx pgx.Tx, createdBy string) ([]string, error) {
	var es []starterEntry
	if err := json.Unmarshal(starterIndicators, &es); err != nil {
		return nil, err
	}
	var added []string
	for _, e := range es {
		num, _ := json.Marshal(e.Numerator)
		var den, br any
		if e.Denominator != nil {
			b, _ := json.Marshal(e.Denominator)
			den = b
		}
		if e.Breakdown != nil {
			b, _ := json.Marshal(e.Breakdown)
			br = b
		}
		tag, err := tx.Exec(ctx, `insert into indicators (tenant_id, id, key, name, description, area, numerator, denominator, aggregate, unit, period,
			target, direction, warn, alert, breakdown, source, starter, created_by)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, true, $17)
			on conflict (tenant_id, key) do nothing`,
			db.NewID(), e.Key, e.Name, e.Description, e.Area, num, den, e.Aggregate, e.Unit, e.Period,
			e.Target, e.Direction, e.Warn, e.Alert, br, e.Source, nullable(createdBy))
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() > 0 {
			added = append(added, e.Key)
		}
	}
	return added, nil
}

// ProvisionIndicators è il provisioner del pacchetto di partenza per le organizzazioni nuove.
func ProvisionIndicators(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	_, err := InstallStarter(ctx, tx, adminMemberID)
	return err
}

// AddStarter è «Aggiungi il pacchetto di partenza»: aggiunge i mancanti, li calcola e lo scrive nel registro.
func (s *Service) AddStarter(ctx context.Context, tx pgx.Tx, actor engine.Actor) (added []string, err error) {
	if !CanConfigureIndicators(actor) {
		return nil, engine.ErrForbidden
	}
	added, err = InstallStarter(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for _, k := range added {
		if err := s.ComputeByKey(ctx, tx, k); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "report.indicator.starter", EntityType: "indicator",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"added": len(added)}}); err != nil {
		return nil, err
	}
	return added, nil
}
