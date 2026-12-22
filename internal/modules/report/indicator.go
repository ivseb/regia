package report

import (
	"context"
	_ "embed"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

import (
	"encoding/json"
)

// Indicatori configurabili. Il catalogo delle misure sta in measures.go; il pacchetto di
// partenza in starter/indicators.json; il calcolo a tempo (ogni ora) in indicator_compute.go.

var (
	indicatorKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	indicatorAggs  = []string{"ratio", "count", "avg", "max"}
	indicatorUnits = []string{"percent", "count", "days"}
	indicatorDirs  = []string{"higher_better", "lower_better"}
)

//go:embed starter/indicators.json
var starterIndicators []byte

// MeasureRef è una misura con i suoi parametri.
type MeasureRef struct {
	Measure string `json:"measure"`
	// Params resta una mappa: i parametri li dichiara ogni misura e li compila l'utente, la forma non è fissa.
	Params map[string]any `json:"params"`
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
	PeriodStart string   `json:"period_start"`
	PeriodEnd   string   `json:"period_end"`
	Breakdown   *string  `json:"breakdown_value"`
	Numerator   *float64 `json:"numerator"`
	Denominator *float64 `json:"denominator"`
	Value       *float64 `json:"value"`
	Status      string   `json:"status"`
	Note        string   `json:"note"`
	// Detail resta una mappa: il dettaglio dipende dalla misura che ha calcolato il valore.
	Detail     map[string]any `json:"detail"`
	ComputedAt time.Time      `json:"computed_at"`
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
	rows, err := reportsql.New(tx).ListIndicators(ctx)
	if err != nil {
		return nil, err
	}
	var out []*IndicatorView
	for _, r := range rows {
		in, err := indicatorFromRow(indicatorRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, in)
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
	row, err := reportsql.New(tx).IndicatorByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("indicator", ref, "indicatore inesistente")
	}
	if err != nil {
		return nil, err
	}
	return indicatorFromRow(row)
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
	q := reportsql.New(tx)
	history, err := q.IndicatorHistory(ctx, reportsql.IndicatorHistoryParams{Ids: ids, Keep: int32(n)})
	if err != nil {
		return err
	}
	for _, r := range history {
		in := byID[r.IndicatorID]
		in.History = append(in.History, valueFromHistory(r))
	}
	for _, in := range list {
		if len(in.History) > 0 {
			cur := in.History[len(in.History)-1]
			in.Current = &cur
		}
	}
	parts, err := q.IndicatorParts(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range parts {
		byID[r.IndicatorID].Parts = append(byID[r.IndicatorID].Parts, valueOf(r))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Scrittura

func codeErr(code, field, msg string) error { return engine.InvalidCode(code, field, "%s", msg) }

func finite(v *float64) bool { return v == nil || (!math.IsNaN(*v) && !math.IsInf(*v, 0)) }

// cleanRef controlla la misura e tiene solo i parametri dichiarati, con il tipo giusto.
func (s *Service) cleanRef(ctx context.Context, tx pgx.Tx, field string, ref *MeasureRef) (*MeasureRef, error) {
	if ref == nil || strings.TrimSpace(ref.Measure) == "" {
		return nil, codeErr("validation.indicators.measure_required", field, "scegli la misura")
	}
	m, ok := s.MeasureByName(ref.Measure)
	if !ok {
		return nil, engine.InvalidParams("validation.indicators.measure_unknown", field, map[string]any{"measure": ref.Measure}, "la misura «%s» non è nel catalogo", ref.Measure)
	}
	out := &MeasureRef{Measure: m.Name, Params: map[string]any{}}
	for _, pd := range m.Params {
		if _, present := ref.Params[pd.Key]; !present {
			continue
		}
		if err := cleanMeasureParam(field, pd, ref, out); err != nil {
			return nil, err
		}
	}
	// La ricerca si prova subito: una query scritta male si dice a chi configura, non al calcolo di domani.
	if m.Name == "elements" {
		if err := s.checkElementsQuery(ctx, tx, field, out); err != nil {
			return nil, err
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
	num, den, br := indicatorJSON(cur.Numerator, cur.Denominator, cur.Breakdown)
	q := reportsql.New(tx)
	exists, err := q.IndicatorKeyTaken(ctx, cur.Key)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, engine.InvalidParams("validation.indicators.key_taken", "key", map[string]any{"key": cur.Key}, "esiste già un indicatore con la chiave «%s»", cur.Key)
	}
	if err := q.CreateIndicator(ctx, reportsql.CreateIndicatorParams{ID: id, Key: cur.Key, Name: cur.Name, Description: cur.Description,
		Area: cur.Area, Numerator: num, Denominator: den, Aggregate: cur.Aggregate, Unit: cur.Unit, Period: cur.Period, Target: cur.Target,
		Direction: cur.Direction, Warn: cur.Warn, Alert: cur.Alert, Breakdown: br, Source: cur.Source, Enabled: cur.Enabled,
		CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.create", EntityType: "indicator", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, indicatorAudit{Key: cur.Key}); err != nil {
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
		return nil, codeErr("validation.indicators.key_fixed", "key", "la chiave non si cambia")
	}
	if err := s.applyInput(ctx, tx, cur, in, false); err != nil {
		return nil, err
	}
	num, den, br := indicatorJSON(cur.Numerator, cur.Denominator, cur.Breakdown)
	if err := reportsql.New(tx).UpdateIndicator(ctx, reportsql.UpdateIndicatorParams{ID: cur.ID, Name: cur.Name, Description: cur.Description,
		Area: cur.Area, Numerator: num, Denominator: den, Aggregate: cur.Aggregate, Unit: cur.Unit, Period: cur.Period, Target: cur.Target,
		Direction: cur.Direction, Warn: cur.Warn, Alert: cur.Alert, Breakdown: br, Source: cur.Source, Enabled: cur.Enabled}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.update", EntityType: "indicator", EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, indicatorAudit{Key: cur.Key}); err != nil {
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
	if err := reportsql.New(tx).DeleteIndicator(ctx, cur.ID); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.delete", EntityType: "indicator", EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, indicatorAudit{Key: cur.Key})
}

// applyInput porta i campi del corpo sull'indicatore, controllandoli.
func (s *Service) applyInput(ctx context.Context, tx pgx.Tx, cur *IndicatorView, in IndicatorInput, create bool) error {
	if err := applyIndicatorTexts(cur, in, create); err != nil {
		return err
	}
	if err := applyIndicatorEnums(cur, in); err != nil {
		return err
	}
	if err := applyIndicatorThresholds(cur, in); err != nil {
		return err
	}
	return s.applyIndicatorMeasures(ctx, tx, cur, in, create)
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
	q := reportsql.New(tx)
	for _, e := range es {
		num, den, br := indicatorJSON(e.Numerator, e.Denominator, e.Breakdown)
		n, err := q.InstallStarterIndicator(ctx, reportsql.InstallStarterIndicatorParams{ID: db.NewID(), Key: e.Key, Name: e.Name,
			Description: e.Description, Area: e.Area, Numerator: num, Denominator: den, Aggregate: e.Aggregate, Unit: e.Unit,
			Period: e.Period, Target: e.Target, Direction: e.Direction, Warn: e.Warn, Alert: e.Alert, Breakdown: br, Source: e.Source,
			CreatedBy: sqlval.OptionalString(createdBy)})
		if err != nil {
			return nil, err
		}
		if n > 0 {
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.starter", EntityType: "indicator",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, starterAudit{Added: len(added)}); err != nil {
		return nil, err
	}
	return added, nil
}

// cleanMeasureParam controlla un parametro presente e lo copia in out; un valore vuoto o non finito si salta.
func cleanMeasureParam(field string, pd MeasureParam, ref, out *MeasureRef) error {
	switch pd.Kind {
	case ParamBool:
		out.Params[pd.Key] = pBool(ref.Params, pd.Key)
	case ParamNumber:
		f := pNum(ref.Params, pd.Key, math.NaN())
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		out.Params[pd.Key] = f
	case ParamEnum:
		sv := pStr(ref.Params, pd.Key)
		if sv == "" {
			return nil
		}
		if !contains(pd.Options, sv) {
			return engine.InvalidParams("validation.indicators.param_invalid", field+".params."+pd.Key, map[string]any{"param": pd.Key}, "valore non ammesso per «%s»", pd.Key)
		}
		out.Params[pd.Key] = sv
	case ParamEnumList:
		l := PList(ref.Params, pd.Key)
		for _, x := range l {
			if !contains(pd.Options, x) {
				return engine.InvalidParams("validation.indicators.param_invalid", field+".params."+pd.Key, map[string]any{"param": pd.Key}, "valore non ammesso per «%s»", pd.Key)
			}
		}
		if len(l) > 0 {
			out.Params[pd.Key] = l
		}
	default:
		sv := pStr(ref.Params, pd.Key)
		if len([]rune(sv)) > 500 {
			return codeErr("validation.too_long", field+".params."+pd.Key, "testo troppo lungo")
		}
		out.Params[pd.Key] = sv
	}
	return nil
}

// checkElementsQuery prova la ricerca dell'indicatore in una transazione annidata, subito rilasciata.
func (s *Service) checkElementsQuery(ctx context.Context, tx pgx.Tx, field string, out *MeasureRef) error {
	q := pStr(out.Params, "query")
	if q == "" {
		return nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	_, serr := s.eng.Search(ctx, sp, engine.Actor{Permissions: []string{"*"}}, q, 1, "")
	_ = sp.Rollback(ctx)
	var ve *engine.ValidationError
	var qe *engine.QueryError
	switch {
	case errors.As(serr, &qe):
		return engine.InvalidParams("validation.indicators.query_invalid", field+".params.query", map[string]any{"detail": qe.Msg}, "la ricerca non è valida: %s", qe.Msg)
	case errors.As(serr, &ve):
		return engine.InvalidParams("validation.indicators.query_invalid", field+".params.query", map[string]any{"detail": ve.Msg}, "la ricerca non è valida: %s", ve.Msg)
	}
	return serr
}

// applyIndicatorTexts copia chiave, nome e testi descrittivi controllandone la lunghezza.
func applyIndicatorTexts(cur *IndicatorView, in IndicatorInput, create bool) error {
	if create {
		if in.Key == nil || !indicatorKeyRe.MatchString(strings.TrimSpace(*in.Key)) {
			return codeErr("validation.indicators.key_invalid", "key", "la chiave usa minuscole, cifre e _ e comincia con una lettera")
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
	return nil
}

// applyIndicatorEnums copia aggregazione, unità, periodo e direzione, che devono essere tra i valori ammessi.
func applyIndicatorEnums(cur *IndicatorView, in IndicatorInput) error {
	if in.Aggregate != nil {
		cur.Aggregate = *in.Aggregate
	}
	if !contains(indicatorAggs, cur.Aggregate) {
		return codeErr("validation.indicators.aggregate_invalid", "aggregate", "aggregazione non ammessa")
	}
	if in.Unit != nil {
		cur.Unit = *in.Unit
	}
	if !contains(indicatorUnits, cur.Unit) {
		return codeErr("validation.indicators.unit_invalid", "unit", "unità non ammessa")
	}
	if in.Period != nil {
		cur.Period = *in.Period
	}
	if !contains(indicatorPeriods, cur.Period) {
		return codeErr("validation.indicators.period_invalid", "period", "periodo non ammesso")
	}
	if in.Direction != nil {
		cur.Direction = *in.Direction
	}
	if !contains(indicatorDirs, cur.Direction) {
		return codeErr("validation.indicators.direction_invalid", "direction", "direzione non ammessa")
	}
	return nil
}

// applyIndicatorThresholds copia obiettivo, soglie e attivazione.
func applyIndicatorThresholds(cur *IndicatorView, in IndicatorInput) error {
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
	return nil
}

// applyIndicatorMeasures copia numeratore, denominatore e scomposizione, controllando che la misura le ammetta.
func (s *Service) applyIndicatorMeasures(ctx context.Context, tx pgx.Tx, cur *IndicatorView, in IndicatorInput, create bool) error {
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
			return codeErr("validation.indicators.denominator_required", "denominator", "un rapporto ha bisogno del denominatore")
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
			return codeErr("validation.indicators.breakdown_unsupported", "breakdown", "questa misura non si scompone")
		}
	}
	return nil
}
