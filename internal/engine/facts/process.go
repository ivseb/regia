package facts

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// Facts registra il fornitore di fatti di un modulo per un tipo di elemento. keys, se indicati, sono i soli fatti
// che fn produce: chi ne chiede altri (WithFactKeys) non lo interroga.
func (s *Service) Facts(typeKey string, fn core.FactsFunc, keys ...string) {
	for i, k := range keys {
		keys[i] = strings.ToLower(k)
	}
	s.Hooks.Facts[typeKey] = append(s.Hooks.Facts[typeKey], core.FactsSource{Keys: keys, Fn: fn})
}

// FactsModule registra il fornitore di fatti per tutti i tipi di un modulo che non ne hanno di
// propri (registrati per chiave con Facts): vale anche per i tipi creati dopo dall'editor.
func (s *Service) FactsModule(module string, fn core.FactsFunc) {
	s.Hooks.ModuleFacts[module] = append(s.Hooks.ModuleFacts[module], core.FactsSource{Fn: fn})
}

// ElementFacts raccoglie i fatti su cui si valutano condizioni, gate e regole:
//   - tipo, stato, categoria, spazio;
//   - i campi personalizzati, per chiave (opzioni, persone e gruppi per nome, elementi per
//     chiave e titolo, importi in unità con la valuta in <chiave>.valuta);
//   - i ruoli sull'elemento: ruolo.<chiave> = nomi dei titolari;
//   - i fatti del modulo del tipo.
//
// In un contesto di WithFactKeys bastano i fatti chiesti: ruoli e moduli che non servono non si leggono.
func (s *Service) ElementFacts(ctx context.Context, tx pgx.Tx, el *core.Element) (core.Facts, error) {
	f := core.Facts{}
	f.Set("type", el.TypeKey, el.TypeName)
	f.Set("state", el.State)
	f.Set("phase", el.State) // stesso fatto, col nome usato nelle condizioni di visibilità dei campi
	f.Set("category", el.StateCategory)
	f.Set("space", el.SpaceKey)
	if len(el.Fields) > 0 {
		defs, err := core.SharedRead(ctx, typeFields{el.TypeID}, func() ([]fields.FieldDef, error) { return fields.LoadTypeFields(ctx, tx, el.TypeID) })
		if err != nil {
			return nil, err
		}
		if err := fieldFacts(ctx, tx, defs, el.Fields, f); err != nil {
			return nil, err
		}
	}
	sources := s.Hooks.Facts[el.TypeKey]
	if len(sources) == 0 && len(s.Hooks.ModuleFacts) > 0 {
		if module, err := processsql.New(tx).ElementTypeModule(ctx, el.TypeID); err == nil {
			sources = s.Hooks.ModuleFacts[module]
		}
	}
	roles, sources := neededFor(ctx, sources)
	if roles {
		if err := roleFacts(ctx, tx, el.ID, f); err != nil {
			return nil, err
		}
	}
	if _, limited := core.FactKeys(ctx); limited {
		// I fatti di altri elementi che un modulo legge per i suoi non hanno questo limite.
		ctx = core.WithFactKeys(ctx, nil)
	}
	for _, src := range sources {
		if err := src.Fn(ctx, tx, el, f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// roleFacts aggiunge i titolari dei ruoli sull'elemento.
func roleFacts(ctx context.Context, tx pgx.Tx, id string, f core.Facts) error {
	holders, err := processsql.New(tx).ElementRoleHolders(ctx, id)
	if err != nil {
		return err
	}
	roles := map[string][]any{}
	for _, h := range holders {
		roles[sqlval.Deref(h.Key)] = append(roles[sqlval.Deref(h.Key)], h.Holder)
	}
	for k, v := range roles {
		f.Set(rolePrefix+k, v...)
	}
	return nil
}

// LazyFacts calcola i fatti solo se servono, una volta.
type LazyFacts struct {
	S  *Service
	El *core.Element
	f  core.Facts
	// defs: campi del tipo, letti una volta (gate implicito dei campi obbligatori).
	defs       []fields.FieldDef
	defsLoaded bool
}

func (l *LazyFacts) fieldDefs(ctx context.Context, tx pgx.Tx) ([]fields.FieldDef, error) {
	if !l.defsLoaded {
		defs, err := fields.LoadTypeFields(ctx, tx, l.El.TypeID)
		if err != nil {
			return nil, err
		}
		l.defs, l.defsLoaded = defs, true
	}
	return l.defs, nil
}

// Get restituisce i fatti dell'elemento, calcolandoli alla prima chiamata.
func (l *LazyFacts) Get(ctx context.Context, tx pgx.Tx) (core.Facts, error) {
	if l.f != nil {
		return l.f, nil
	}
	var err error
	l.f, err = l.S.ElementFacts(ctx, tx, l.El)
	return l.f, err
}

// GateResult è l'esito di un gate per un passaggio.
type GateResult struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message,omitempty"`
	// Remedy: dove si rimedia, se il controllo non è superato (remedy.go).
	Remedy *core.Remedy `json:"remedy,omitempty"`
	// Warning: un controllo di conferma non superato. Passed resta vero (non blocca), Message dice
	// cosa confermare: l'interfaccia chiede «procedi comunque?» prima del passaggio.
	Warning bool `json:"warning,omitempty"`
	// Items: le voci che bloccano il cancello, con chi deve agire (gate_approvers.go).
	Items []core.GateItem `json:"items,omitempty"`
}

// CheckGates valuta i gate di un passaggio (e i controlli "requires" dei workflow semplici).
func (s *Service) CheckGates(ctx context.Context, tx pgx.Tx, el *core.Element, w *core.Workflow, tr core.Transition, lf *LazyFacts) ([]GateResult, error) {
	out := []GateResult{}
	for _, key := range tr.Gates {
		g, ok := w.Gate(key)
		if !ok {
			out = append(out, GateResult{Key: key, Name: key, Message: "gate non definito nel processo"})
			continue
		}
		r, err := s.evalGate(ctx, tx, el, w, g, lf)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	for _, g := range tr.Requires {
		r, err := s.evalRequire(ctx, tx, el, g)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// evalGate valuta un cancello: condizione, controllo di sistema, rimedio e voci che bloccano.
func (s *Service) evalGate(ctx context.Context, tx pgx.Tx, el *core.Element, w *core.Workflow, g core.Gate, lf *LazyFacts) (GateResult, error) {
	r := GateResult{Key: g.Key, Name: g.Name, Passed: true}
	if g.Condition != "" {
		f, err := lf.Get(ctx, tx)
		if err != nil {
			return r, err
		}
		cond := w.Cond(g.Condition)
		// Un controllo su dati che nessuno aggiorna, perché il loro modulo è spento, non si potrebbe mai superare.
		dormant, err := s.DormantFacts(ctx, tx, el.TypeKey, cond.Keys())
		if err != nil {
			return r, err
		}
		r.Passed = cond.Without(dormant).Eval(f)
	}
	if r.Passed && g.Check != "" {
		fn, ok := s.Hooks.Guards[g.Check]
		if !ok {
			r.Passed = false
			r.Message = "controllo " + g.Check + " non disponibile"
		} else if err := fn(ctx, tx, el); err != nil {
			var ve *core.ValidationError
			if !errors.As(err, &ve) {
				return r, err
			}
			r.Passed, r.Message = false, ve.Msg
		}
	}
	if !r.Passed && r.Message == "" {
		r.Message = g.Message
		if r.Message == "" {
			r.Message = "condizione non soddisfatta: " + g.Name
		}
	}
	if !r.Passed {
		if err := s.explainFailedGate(ctx, tx, el, g, &r); err != nil {
			return r, err
		}
	}
	return r, nil
}

// explainFailedGate aggiunge a un cancello non superato rimedio e voci bloccanti; un cancello di conferma passa con avviso.
func (s *Service) explainFailedGate(ctx context.Context, tx pgx.Tx, el *core.Element, g core.Gate, r *GateResult) error {
	r.Remedy = core.GateRemedy(g)
	items, err := s.gateItems(ctx, tx, el, g)
	if err != nil {
		return err
	}
	r.Items = items
	for _, it := range items {
		if it.Head != "" {
			r.Message = it.Head
			break
		}
	}
	if g.Warn {
		r.Passed, r.Warning = true, true
	}
	return nil
}

// evalRequire valuta il controllo "requires" di un passaggio dei processi semplici.
func (s *Service) evalRequire(ctx context.Context, tx pgx.Tx, el *core.Element, g string) (GateResult, error) {
	r := GateResult{Key: g, Name: g, Passed: true}
	fn, ok := s.Hooks.Guards[g]
	if !ok {
		r.Passed, r.Message = false, "controllo "+g+" non disponibile"
	} else if err := fn(ctx, tx, el); err != nil {
		var ve *core.ValidationError
		if !errors.As(err, &ve) {
			return r, err
		}
		r.Passed, r.Message = false, ve.Msg
	}
	if !r.Passed {
		if rm, ok := core.RemedyChecks[g]; ok {
			r.Remedy = &rm
		}
	}
	return r, nil
}
