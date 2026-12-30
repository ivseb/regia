package indicators

import (
	"context"
	_ "embed"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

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
		if cur.Area != "" && !contains(rbac.MenuAreas, cur.Area) {
			return codeErr("validation.indicators.area_invalid", "area", "area non ammessa")
		}
	}
	if in.Source != nil {
		cur.Source = strings.TrimSpace(*in.Source)
	}
	if len([]rune(cur.Description)) > 2000 || len([]rune(cur.Source)) > 300 {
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
