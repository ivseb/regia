package pipeline

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

// ---------------------------------------------------------------------------
// Differenze leggibili tra due versioni

// Change è una differenza tra due definizioni, in italiano.
type Change struct {
	Kind string `json:"kind"` // control | class | mode | condition
	Text string `json:"text"`
	// Stricter: la modifica rende la politica più severa (true) o più morbida (false);
	// nil se non è confrontabile.
	Stricter *bool `json:"stricter,omitempty"`
}

var modeIt = map[string]string{"off": "spento", "warn": "avviso", "block": "bloccante"}

// orSep separa i valori di una condizione.
const orSep = " o "

func condText(c Class) string {
	var parts []string
	if len(c.Criticality) > 0 {
		parts = append(parts, "criticità "+strings.Join(c.Criticality, orSep))
	}
	switch c.CriticalFunction {
	case "yes":
		parts = append(parts, "funzione critica DORA")
	case "no":
		parts = append(parts, "senza funzione critica DORA")
	}
	if len(c.Data) > 0 {
		parts = append(parts, "dati "+strings.Join(c.Data, orSep))
	}
	if len(c.Exposure) > 0 {
		parts = append(parts, "esposizione "+strings.Join(c.Exposure, orSep))
	}
	if len(parts) == 0 {
		return "tutte le applicazioni"
	}
	return strings.Join(parts, ", ")
}

func sameStrings(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func orOff(m string) string {
	if m == "" {
		return "off"
	}
	return m
}

// DiffPolicy elenca le differenze tra due definizioni (from può essere nil: tutto è nuovo).
func DiffPolicy(from, to *PolicyDef) []Change {
	out := []Change{}
	if to == nil {
		return out
	}
	hasFrom := from != nil
	if from == nil {
		from = &PolicyDef{Format: PolicyFormat}
	}
	fromCtl := map[string]Control{}
	for _, c := range from.Controls {
		fromCtl[c.Key] = c
	}
	out = diffControls(out, from, to, fromCtl)
	fromCls := map[string]Class{}
	for _, c := range policyClasses(from) {
		fromCls[c.Key] = c
	}
	toCls := map[string]bool{}
	for _, c := range policyClasses(to) {
		toCls[c.Key] = true
		p, ok := fromCls[c.Key]
		if !ok {
			if hasFrom {
				out = append(out, Change{Kind: "class", Text: "Nuova classe «" + c.Name + "» (" + condText(c) + ")"})
			}
			continue
		}
		out = diffClass(out, p, c, to, fromCtl, hasFrom)
	}
	if hasFrom {
		out = diffClassesRemoved(out, from, to, toCls)
	}
	return out
}

// diffControls aggiunge i controlli nuovi, modificati e tolti.
func diffControls(out []Change, from, to *PolicyDef, fromCtl map[string]Control) []Change {
	toCtl := map[string]bool{}
	for _, c := range to.Controls {
		toCtl[c.Key] = true
		if p, ok := fromCtl[c.Key]; !ok {
			out = append(out, Change{Kind: "control", Text: "Nuovo controllo: " + c.Name})
		} else if p.Name != c.Name || !sameStrings(p.Aliases, c.Aliases) {
			out = append(out, Change{Kind: "control", Text: "Controllo modificato: " + c.Name + " (nome o nomi alternativi)"})
		}
	}
	for _, c := range from.Controls {
		if !toCtl[c.Key] {
			out = append(out, Change{Kind: "control", Text: "Controllo tolto: " + c.Name})
		}
	}
	return out
}

// policyClasses sono le classi di una definizione con quella di ripiego in fondo.
func policyClasses(d *PolicyDef) []Class {
	if len(d.Controls) == 0 && len(d.Classes) == 0 {
		return nil
	}
	return append(slices.Clone(d.Classes), d.Fallback)
}

// diffClass aggiunge le differenze di una classe presente in entrambe le definizioni:
// nome, condizioni e modalità dei controlli.
func diffClass(out []Change, p, c Class, to *PolicyDef, fromCtl map[string]Control, hasFrom bool) []Change {
	ctrlName := func(k string) string {
		for _, c := range to.Controls {
			if c.Key == k {
				return c.Name
			}
		}
		return k
	}
	if p.Name != c.Name {
		out = append(out, Change{Kind: "class", Text: "Classe «" + p.Name + "» rinominata «" + c.Name + "»"})
	}
	if condText(p) != condText(c) {
		out = append(out, Change{Kind: "condition", Text: "Classe «" + c.Name + "»: da " + condText(p) + " a " + condText(c)})
	}
	for _, k := range to.Controls {
		before, after := orOff(p.Modes[k.Key]), orOff(c.Modes[k.Key])
		if _, existed := fromCtl[k.Key]; !existed || before == after {
			if !existed && after != "off" && hasFrom {
				st := true
				out = append(out, Change{Kind: "mode", Stricter: &st, Text: fmt.Sprintf("Classe «%s», %s: %s", c.Name, ctrlName(k.Key), modeIt[after])})
			}
			continue
		}
		st := modeRank[after] > modeRank[before]
		out = append(out, Change{Kind: "mode", Stricter: &st,
			Text: fmt.Sprintf("Classe «%s», %s: da %s a %s", c.Name, ctrlName(k.Key), modeIt[before], modeIt[after])})
	}
	return out
}

// diffClassesRemoved aggiunge le classi tolte, il cambio d'ordine e quello del campo dell'esposizione.
func diffClassesRemoved(out []Change, from, to *PolicyDef, toCls map[string]bool) []Change {
	for _, c := range policyClasses(from) {
		if !toCls[c.Key] {
			out = append(out, Change{Kind: "class", Text: "Classe tolta: «" + c.Name + "»"})
		}
	}
	var order1, order2 []string
	for _, c := range from.Classes {
		if slices.ContainsFunc(to.Classes, func(x Class) bool { return x.Key == c.Key }) {
			order1 = append(order1, c.Key)
		}
	}
	for _, c := range to.Classes {
		if slices.ContainsFunc(from.Classes, func(x Class) bool { return x.Key == c.Key }) {
			order2 = append(order2, c.Key)
		}
	}
	if !slices.Equal(order1, order2) {
		out = append(out, Change{Kind: "class", Text: "L'ordine delle classi è cambiato (decide la prima che corrisponde)"})
	}
	if from.ExposureField != to.ExposureField {
		out = append(out, Change{Kind: "condition", Text: "Campo dell'esposizione: «" + from.ExposureField + "» → «" + to.ExposureField + "»"})
	}
	return out
}

// PolicyDiff confronta due versioni (a = 0: nessuna, tutto è nuovo).
func (s *Service) PolicyDiff(ctx context.Context, tx pgx.Tx, actor engine.Actor, a, b int) ([]Change, error) {
	var from *PolicyDef
	if a > 0 {
		v, err := s.PolicyVersionOf(ctx, tx, actor, a)
		if err != nil {
			return nil, err
		}
		from = v.Def
	}
	v, err := s.PolicyVersionOf(ctx, tx, actor, b)
	if err != nil {
		return nil, err
	}
	return ChangesIn(i18n.Lang(ctx), DiffPolicy(from, v.Def)), nil
}
