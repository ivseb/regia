package fields

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
)

// Campi calcolati (docs/fields.md). Il valore non si scrive: si ricava da altri campi dello stesso elemento.
//
//	matrix   tabella a due entrate: due campi elenco (righe e colonne) danno, per ogni coppia di opzioni, un valore
//	         scelto tra le opzioni del campo calcolato (es. tipo di intervento x criticità = classe di sicurezza).
//	         Le celle sono indicate per id dell'opzione, così rinominare un'opzione non rompe la tabella. Una
//	         cella mancante dà il valore vuoto. Il valore salvato è il nome dell'opzione.
//	percent  una percentuale di un campo numerico (of): il tasso è fisso (rate) oppure è un altro campo (rate_field).
//
// Le dipendenze sono campi dell'elemento. La criticità dell'applicazione collegata non è una dipendenza diretta:
// chi la vuole la copia in un campo dell'elemento (una regola o una valutazione), e il calcolo parte da lì.
//
// Il valore si ricalcola in normalize, cioè a ogni creazione e a ogni modifica (anche da regole e valutazioni).
// Scriverlo a mano è rifiutato, salvo la forzatura con motivazione: {"override": true, "value": ..., "reason": ...};
// la forzatura resta in fields._overrides.<chiave> finché non si chiede {"override": false} (torna al calcolo).

// overridesKey è la chiave riservata di elements.fields che tiene le forzature.
const overridesKey = "_overrides"

// Formula è la formula di un campo calcolato (field_defs.settings.formula).
type Formula struct {
	Kind string `json:"kind"`
	// matrix
	Rows    string                       `json:"rows,omitempty"`
	Cols    string                       `json:"cols,omitempty"`
	Cells   map[string]map[string]string `json:"cells,omitempty"`
	Options []string                     `json:"options,omitempty"`
	// percent
	Of        string   `json:"of,omitempty"`
	Rate      *float64 `json:"rate,omitempty"`
	RateField string   `json:"rate_field,omitempty"`
}

// Deps sono le chiavi dei campi da cui il calcolo dipende.
func (f *Formula) Deps() []string {
	if f == nil {
		return nil
	}
	var out []string
	for _, k := range []string{f.Rows, f.Cols, f.Of, f.RateField} {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

// numericOf legge un valore numerico di un campo (numero, durata o importo).
func numericOf(v any) (float64, bool) {
	if m, ok := v.(map[string]any); ok {
		v = m["amount"]
	}
	if v == nil {
		return 0, false
	}
	f, err := Number(v)
	return f, err == nil
}

// compute calcola il valore del campo dai valori dell'elemento; ok = false: valore vuoto.
func (f *Formula) compute(fields map[string]any) (any, bool) {
	switch f.Kind {
	case "matrix":
		r, _ := fields[f.Rows].(string)
		c, _ := fields[f.Cols].(string)
		if r == "" || c == "" {
			return nil, false
		}
		if v := f.Cells[r][c]; v != "" {
			return v, true
		}
	case "percent":
		base, ok := numericOf(fields[f.Of])
		if !ok {
			return nil, false
		}
		rate := 0.0
		if f.RateField != "" {
			if rate, ok = numericOf(fields[f.RateField]); !ok {
				return nil, false
			}
		} else if f.Rate != nil {
			rate = *f.Rate
		}
		return math.Round(base*rate) / 100, true
	}
	return nil, false
}

// OverridesOf legge le forzature salvate in fields (chiave del campo -> {value, reason, at}). Resta una
// mappa perché vive dentro i valori dei campi, che l'utente definisce (elements.fields).
func OverridesOf(fields map[string]any) map[string]any {
	m, _ := fields[overridesKey].(map[string]any)
	return m
}

// computeAll ricalcola i campi calcolati non archiviati e non forzati. Un campo può dipendere da un altro campo
// calcolato (una percentuale di una percentuale): si ripete finché i valori non si assestano (senza cicli, per la
// validazione della formula, bastano pochi giri).
func computeAll(defs []FieldDef, out map[string]any) {
	var comps []FieldDef
	for _, d := range defs {
		if d.DataType == "computed" && !d.Archived && d.Settings.Formula != nil {
			comps = append(comps, d)
		}
	}
	if len(comps) == 0 {
		return
	}
	ov := OverridesOf(out)
	for pass := 0; pass <= len(comps); pass++ {
		changed := false
		for _, d := range comps {
			if _, forced := ov[d.Key]; forced {
				continue
			}
			v, ok := d.Settings.Formula.compute(out)
			switch {
			case !ok:
				if _, had := out[d.Key]; had {
					delete(out, d.Key)
					changed = true
				}
			case !SameValue(out[d.Key], v):
				out[d.Key] = v
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

// computedInput gestisce ciò che arriva per un campo calcolato: solo la forzatura con motivazione o il ritorno al
// calcolo. Lo stesso valore già presente si accetta senza effetto (una scheda che rimanda tutti i campi).
func computedInput(d FieldDef, out map[string]any, v any) error {
	m, ok := v.(map[string]any)
	if _, isBool := m["override"].(bool); !ok || !isBool {
		if SameValue(out[d.Key], v) {
			return nil
		}
		return core.InvalidCode("validation.fields.computed_readonly", d.Key, "il campo «%s» è calcolato: non si scrive a mano (si può forzare con una motivazione)", d.Name)
	}
	ovs := map[string]any{}
	for k, x := range OverridesOf(out) {
		ovs[k] = x
	}
	defer func() {
		if len(ovs) == 0 {
			delete(out, overridesKey)
		} else {
			out[overridesKey] = ovs
		}
	}()
	if on, _ := m["override"].(bool); !on {
		delete(ovs, d.Key) // il valore si rimette da computeAll
		return nil
	}
	reason, _ := m["reason"].(string)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return core.InvalidCode("validation.fields.override_reason_required", d.Key, "per forzare il valore di «%s» serve una motivazione", d.Name)
	}
	if len([]rune(reason)) > 500 {
		return core.TooLong(d.Key, 500, "motivazione troppo lunga (massimo 500 caratteri)")
	}
	f := d.Settings.Formula
	if f == nil {
		return core.Invalid(d.Key, "il campo «%s» non ha una formula", d.Name)
	}
	var val any
	switch f.Kind {
	case "matrix":
		s, _ := m["value"].(string)
		i := slices.IndexFunc(f.Options, func(o string) bool { return strings.EqualFold(o, strings.TrimSpace(s)) })
		if i < 0 {
			return core.InvalidCode("validation.fields.override_value", d.Key, "il valore forzato di «%s» deve essere una delle opzioni del campo", d.Name)
		}
		val = f.Options[i]
	default:
		n, err := Number(m["value"])
		if err != nil {
			return core.InvalidCode("validation.fields.override_value", d.Key, "il valore forzato di «%s» deve essere un numero", d.Name)
		}
		val = n
	}
	ovs[d.Key] = map[string]any{"value": val, "reason": reason, "at": time.Now().UTC().Format(time.RFC3339)}
	out[d.Key] = val
	return nil
}

// OverrideChange è una forzatura messa, cambiata o tolta da una modifica (per storia e audit).
type OverrideChange struct {
	Key    string
	Before map[string]any // nil: non c'era
	After  map[string]any // nil: tolta
}

// OverrideChanges confronta le forzature prima e dopo una modifica.
func OverrideChanges(before, after map[string]any) []OverrideChange {
	b, a := OverridesOf(before), OverridesOf(after)
	var out []OverrideChange
	for k, x := range a {
		nx, _ := x.(map[string]any)
		ox, _ := b[k].(map[string]any)
		if ox == nil || !SameValue(ox["value"], nx["value"]) || ox["reason"] != nx["reason"] {
			out = append(out, OverrideChange{Key: k, Before: ox, After: nx})
		}
	}
	for k, x := range b {
		if _, still := a[k]; !still {
			ox, _ := x.(map[string]any)
			out = append(out, OverrideChange{Key: k, Before: ox})
		}
	}
	slices.SortFunc(out, func(x, y OverrideChange) int { return strings.Compare(x.Key, y.Key) })
	return out
}

// DerivedChanges: i campi calcolati che hanno cambiato valore senza essere stati scritti.
func DerivedChanges(defs []FieldDef, before, after map[string]any, written map[string]any) []string {
	var out []string
	for _, d := range defs {
		if d.DataType != "computed" {
			continue
		}
		if _, w := written[d.Key]; w {
			continue
		}
		if !SameValue(before[d.Key], after[d.Key]) {
			out = append(out, d.Key)
		}
	}
	return out
}

// validateFormula controlla la formula di un campo calcolato (chiave own): campi esistenti, opzioni valide,
// nessun ciclo tra campi calcolati. Restituisce la formula pulita.
func validateFormula(ctx context.Context, tx pgx.Tx, own string, in *Formula) (*Formula, error) {
	if in == nil {
		return nil, core.InvalidCode("validation.fields.formula_required", "settings.formula", "un campo calcolato ha bisogno di una formula")
	}
	out := &Formula{Kind: in.Kind}
	switch in.Kind {
	case "matrix":
		if err := validateMatrixFormula(ctx, tx, own, in, out); err != nil {
			return nil, err
		}
	case "percent":
		if err := validatePercentFormula(ctx, tx, in, out); err != nil {
			return nil, err
		}
	default:
		return nil, core.InvalidCode("validation.fields.formula_kind", "settings.formula.kind", "la formula è una tabella a due entrate (matrix) o una percentuale (percent)")
	}
	if err := checkFormulaCycle(ctx, tx, own, out); err != nil {
		return nil, err
	}
	return out, nil
}

// formulaDep descrive il campo da cui dipende una formula.
type formulaDep struct {
	dataType string
	multi    bool
	setID    *string
	formula  *Formula
}

// loadFormulaDep legge il campo citato da una formula; se manca segnala il campo della formula che lo cita.
func loadFormulaDep(ctx context.Context, tx pgx.Tx, field, key string) (*formulaDep, error) {
	def, err := fieldsql.New(tx).FieldDefByKey(ctx, key)
	if err != nil {
		return nil, core.InvalidCode("validation.fields.formula_field", field, "il campo «%s» della formula non esiste", key)
	}
	var s FieldSettings
	_ = json.Unmarshal(def.Settings, &s)
	return &formulaDep{dataType: def.DataType, multi: def.IsMulti, setID: def.OptionSetID, formula: s.Formula}, nil
}

// matrixOptions pulisce le opzioni del risultato di una tabella a due entrate.
func matrixOptions(in *Formula) ([]string, error) {
	opts := []string{}
	for _, o := range in.Options {
		o = strings.Join(strings.Fields(o), " ")
		if o == "" || slices.ContainsFunc(opts, func(x string) bool { return strings.EqualFold(x, o) }) {
			continue
		}
		if len([]rune(o)) > 100 {
			return nil, core.TooLong("settings.formula.options", 100, "ogni opzione ha un nome di al massimo 100 caratteri")
		}
		opts = append(opts, o)
	}
	if len(opts) == 0 {
		return nil, core.InvalidCode("validation.fields.formula_options", "settings.formula.options", "servono le opzioni del risultato (ad esempio le classi)")
	}
	if len(opts) > 50 {
		return nil, core.Invalid("settings.formula.options", "al massimo 50 opzioni")
	}
	return opts, nil
}

// matrixAxisSets legge le opzioni ammesse per le righe e per le colonne della tabella.
func matrixAxisSets(ctx context.Context, tx pgx.Tx, own string, in *Formula) ([2]map[string]bool, error) {
	sets := [2]map[string]bool{}
	for i, spec := range []struct{ field, key string }{{"settings.formula.rows", in.Rows}, {"settings.formula.cols", in.Cols}} {
		r, err := loadFormulaDep(ctx, tx, spec.field, spec.key)
		if err != nil {
			return sets, err
		}
		if r.dataType != "enum" || r.multi || r.setID == nil {
			return sets, core.InvalidCode("validation.fields.formula_enum", spec.field, "il campo «%s» deve essere un elenco a valore singolo", spec.key)
		}
		if spec.key == own {
			return sets, core.InvalidCode("validation.fields.formula_cycle", spec.field, "un campo non può dipendere da se stesso")
		}
		ids, err := fieldsql.New(tx).OptionIDsOfSet(ctx, *r.setID)
		if err != nil {
			return sets, err
		}
		sets[i] = map[string]bool{}
		for _, id := range ids {
			sets[i][id] = true
		}
	}
	return sets, nil
}

// validateMatrixFormula controlla la tabella a due entrate e ne copia in out le parti valide.
func validateMatrixFormula(ctx context.Context, tx pgx.Tx, own string, in, out *Formula) error {
	opts, err := matrixOptions(in)
	if err != nil {
		return err
	}
	out.Options = opts
	sets, err := matrixAxisSets(ctx, tx, own, in)
	if err != nil {
		return err
	}
	out.Rows, out.Cols = in.Rows, in.Cols
	out.Cells = map[string]map[string]string{}
	for r, cols := range in.Cells {
		if !sets[0][r] {
			return core.InvalidCode("validation.fields.formula_cell", "settings.formula.cells", "la tabella ha una riga che non è un'opzione del campo «%s»", in.Rows)
		}
		for c, v := range cols {
			if v = strings.TrimSpace(v); v == "" {
				continue
			}
			if !sets[1][c] {
				return core.InvalidCode("validation.fields.formula_cell", "settings.formula.cells", "la tabella ha una colonna che non è un'opzione del campo «%s»", in.Cols)
			}
			i := slices.IndexFunc(opts, func(o string) bool { return strings.EqualFold(o, v) })
			if i < 0 {
				return core.InvalidCode("validation.fields.formula_cell_value", "settings.formula.cells", "il valore «%s» di una cella non è tra le opzioni del risultato", v)
			}
			if out.Cells[r] == nil {
				out.Cells[r] = map[string]string{}
			}
			out.Cells[r][c] = opts[i]
		}
	}
	return nil
}

// numericFormulaType dice se un tipo di dato può entrare in una percentuale.
func numericFormulaType(dt string) bool {
	return slices.Contains([]string{"integer", "decimal", "duration", "money", "computed"}, dt)
}

// validatePercentFormula controlla la percentuale di un campo numerico e ne copia in out le parti valide.
func validatePercentFormula(ctx context.Context, tx pgx.Tx, in, out *Formula) error {
	r, err := loadFormulaDep(ctx, tx, "settings.formula.of", in.Of)
	if err != nil {
		return err
	}
	if !numericFormulaType(r.dataType) || (r.dataType == "computed" && (r.formula == nil || r.formula.Kind != "percent")) {
		return core.InvalidCode("validation.fields.formula_numeric", "settings.formula.of", "il campo «%s» non è numerico", in.Of)
	}
	out.Of = in.Of
	switch {
	case in.RateField != "" && in.Rate != nil:
		return core.InvalidCode("validation.fields.formula_rate", "settings.formula.rate", "indica la percentuale o il campo che la contiene, non tutti e due")
	case in.RateField != "":
		rr, err := loadFormulaDep(ctx, tx, "settings.formula.rate_field", in.RateField)
		if err != nil {
			return err
		}
		if !numericFormulaType(rr.dataType) || rr.dataType == "money" {
			return core.InvalidCode("validation.fields.formula_numeric", "settings.formula.rate_field", "il campo «%s» non è numerico", in.RateField)
		}
		out.RateField = in.RateField
	case in.Rate != nil:
		if math.IsNaN(*in.Rate) || *in.Rate < 0 || *in.Rate > 10000 {
			return core.OutOfRange("settings.formula.rate", 0, 10000, "la percentuale è tra 0 e 10000")
		}
		rate := *in.Rate
		out.Rate = &rate
	default:
		return core.InvalidCode("validation.fields.formula_rate", "settings.formula.rate", "indica la percentuale o il campo che la contiene")
	}
	return nil
}

// checkFormulaCycle rifiuta la formula se, seguendo le dipendenze dei campi calcolati, si torna al campo stesso.
func checkFormulaCycle(ctx context.Context, tx pgx.Tx, own string, out *Formula) error {
	computed, err := fieldsql.New(tx).ComputedFieldSettings(ctx)
	if err != nil {
		return err
	}
	graph := map[string][]string{}
	for _, c := range computed {
		var s FieldSettings
		_ = json.Unmarshal(c.Settings, &s)
		graph[c.Key] = s.Formula.Deps()
	}
	graph[own] = out.Deps()
	seen := map[string]bool{}
	var visit func(k string) bool
	visit = func(k string) bool {
		for _, n := range graph[k] {
			if n == own {
				return true
			}
			if !seen[n] {
				seen[n] = true
				if visit(n) {
					return true
				}
			}
		}
		return false
	}
	if visit(own) {
		return core.InvalidCode("validation.fields.formula_cycle", "settings.formula", "la formula crea un giro tra campi calcolati: un campo finirebbe per dipendere da se stesso")
	}
	return nil
}

// AddOverrideActivity scrive nella storia dell'elemento la forzatura di un campo calcolato (con la motivazione)
// o il ritorno al calcolo.
func AddOverrideActivity(ctx context.Context, tx pgx.Tx, elementID, memberID string, o OverrideChange) error {
	if o.After != nil {
		return config.AddActivity(ctx, tx, elementID, memberID, "computed_override", o.Key, o.After, o.Before)
	}
	return config.AddActivity(ctx, tx, elementID, memberID, "computed_revert", o.Key, nil, o.Before)
}
