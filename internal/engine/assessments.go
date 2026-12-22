package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Punti di ingresso per il modulo delle valutazioni: scrivere i campi di un elemento a nome di
// una valutazione conclusa e far scattare le regole «review:<tipo>» del suo processo.

type OriginKey struct{}

// OriginOf è l'origine di una scrittura di sistema (es. «valutazione VAL-12»), se c'è.
func OriginOf(ctx context.Context) string {
	s, _ := ctx.Value(OriginKey{}).(string)
	return s
}

// SetFieldsBySystem scrive dei campi su un elemento con l'autorità del processo (come l'azione
// «imposta un campo»): senza i controlli di scrittura di chi ha causato l'evento. Passa da
// update, quindi i valori sono normalizzati e validati, i campi calcolati si ricalcolano, la
// storia registra le modifiche e scattano le regole «change:<campo>». L'audit porta l'origine
// (origin, es. «valutazione VAL-12»). Restituisce le chiavi dei campi che hanno cambiato valore.
func (s *Service) SetFieldsBySystem(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, values map[string]any, origin string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	before, err := s.Get(ctx, tx, SystemReader, elementID)
	if err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, OriginKey{}, origin)
	after, err := s.ApplyUpdate(ctx, tx, actor, elementID, UpdateInput{Fields: values}, true)
	if err != nil {
		return nil, err
	}
	var changed []string
	for k := range values {
		if !SameValue(before.Fields[k], after.Fields[k]) {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// RunEvent esegue sull'elemento le regole del suo processo che hanno uno degli eventi indicati
// (es. «review:dimensione»), aggiungendo ai fatti dell'elemento quelli dell'evento (extra).
// I fatti dell'elemento sono letti ora: vedono i campi appena scritti.
func (s *Service) RunEvent(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, events []string, extra Facts) error {
	if !rulesAllowed(ctx) {
		return nil
	}
	el, err := s.Get(ctx, tx, SystemReader, elementID)
	if err != nil {
		return err
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return err
	}
	has := false
	for _, r := range fl.W.Rules {
		for _, ev := range events {
			if strings.EqualFold(r.On, ev) {
				has = true
			}
		}
	}
	if !has {
		return nil
	}
	facts, err := s.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	for k, v := range extra {
		facts[k] = v
	}
	for _, ev := range events {
		if err := s.runRulesWith(ctx, tx, actor, el, fl.W, ev, nil, &RuleRun{Event: ev, Facts: facts}); err != nil {
			return err
		}
	}
	return nil
}

// FieldChoice è un campo di un tipo d'elemento con le sue opzioni (nomi), per chi deve
// controllare che un valore sia ammesso senza scriverlo.
type FieldChoice struct {
	Key      string
	Name     string
	DataType string
	Multi    bool
	Options  []string // solo per i campi a scelta, senza le archiviate
}

// FieldChoices elenca i campi non archiviati del tipo d'elemento, per chiave.
func (s *Service) FieldChoices(ctx context.Context, tx pgx.Tx, typeKey string) (map[string]FieldChoice, error) {
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	defs, err := LoadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	var sets []string
	for _, d := range defs {
		if d.OptionSetID != nil {
			sets = append(sets, *d.OptionSetID)
		}
	}
	opts, err := OptionsOf(ctx, tx, sets)
	if err != nil {
		return nil, err
	}
	out := map[string]FieldChoice{}
	for _, d := range defs {
		if d.Archived {
			continue
		}
		c := FieldChoice{Key: d.Key, Name: d.Name, DataType: d.DataType, Multi: d.Multi}
		if d.OptionSetID != nil {
			for _, o := range opts[*d.OptionSetID] {
				if !o.Archived {
					c.Options = append(c.Options, o.Name)
				}
			}
		}
		out[d.Key] = c
	}
	return out, nil
}
