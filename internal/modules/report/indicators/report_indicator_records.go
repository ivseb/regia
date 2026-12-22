package indicators

import (
	"encoding/json"

	"regia/internal/modules/report/internal/reportsql"
)

// indicatorRow è la riga di un indicatore: le tre query di lettura hanno le stesse colonne.
type indicatorRow = reportsql.IndicatorByRefRow

// indicatorFromRow compone l'indicatore dalla riga; misure e scomposizione stanno in colonne JSON.
func indicatorFromRow(r indicatorRow) (*IndicatorView, error) {
	in := IndicatorView{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, Area: r.Area, Aggregate: r.Aggregate,
		Unit: r.Unit, Period: r.Period, Target: r.Target, Direction: r.Direction, Warn: r.Warn, Alert: r.Alert, Source: r.Source,
		Enabled: r.Enabled, Starter: r.Starter, CreatedAt: r.CreatedAt}
	if err := json.Unmarshal(r.Numerator, &in.Numerator); err != nil {
		return nil, err
	}
	if in.Numerator.Params == nil {
		in.Numerator.Params = map[string]any{}
	}
	if len(r.Denominator) > 0 && string(r.Denominator) != "null" {
		in.Denominator = &MeasureRef{}
		if err := json.Unmarshal(r.Denominator, in.Denominator); err != nil {
			return nil, err
		}
		if in.Denominator.Params == nil {
			in.Denominator.Params = map[string]any{}
		}
	}
	if len(r.Breakdown) > 0 && string(r.Breakdown) != "null" {
		in.Breakdown = &Breakdown{}
		if err := json.Unmarshal(r.Breakdown, in.Breakdown); err != nil {
			return nil, err
		}
	}
	in.History, in.Parts, in.Missing, in.Unavailable = []Value{}, []Value{}, []Missing{}, []string{}
	return &in, nil
}

// indicatorJSON porta misure e scomposizione nelle colonne JSON; il denominatore e la scomposizione assenti
// restano NULL.
func indicatorJSON(num MeasureRef, den *MeasureRef, br *Breakdown) (numerator, denominator, breakdown []byte) {
	numerator, _ = json.Marshal(num)
	if den != nil {
		denominator, _ = json.Marshal(den)
	}
	if br != nil {
		breakdown, _ = json.Marshal(br)
	}
	return numerator, denominator, breakdown
}

// valueFromHistory e valueFromPart compongono un valore calcolato; il dettaglio è libero, dipende dalla misura.
func valueFromHistory(r reportsql.IndicatorHistoryRow) Value {
	return valueOf(reportsql.IndicatorPartsRow(r))
}

func valueOf(r reportsql.IndicatorPartsRow) Value {
	v := Value{PeriodStart: r.PeriodStart, PeriodEnd: r.PeriodEnd, Breakdown: r.BreakdownValue, Numerator: r.Numerator,
		Denominator: r.Denominator, Value: r.Value, Status: r.Status, Note: r.Note, ComputedAt: r.ComputedAt, Detail: map[string]any{}}
	_ = json.Unmarshal(r.Detail, &v.Detail)
	return v
}
