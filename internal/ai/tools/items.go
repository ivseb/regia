package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"regia/internal/engine"
)

// MaxItems è quanti elementi si possono portare in una conversazione.
const MaxItems = 8

// ItemsRules dice al modello come si ragiona sugli elementi scelti dalla persona.
const ItemsRules = `Quando la domanda arriva con elementi scelti dalla persona (li trovi già letti insieme alla domanda):
- Si parla di quelli: «questo», «questi», «il primo» e le frasi vaghe si riferiscono a loro. Non rileggerli con gli strumenti: usa gli strumenti solo per ciò che manca.
- Ragiona insieme alla persona: di' che cosa noti (contraddizioni, buchi, legami fra gli elementi), proponi al massimo tre strade con il pro e il contro di ognuna e di' quale sceglieresti. Chiudi con una sola domanda, se serve per andare avanti.
- Finché state ragionando non preparare modifiche. Quando la persona dice che è deciso o chiede di tirare le somme, riassumi in poche righe che cosa avete deciso e prepara le proposte per gli elementi interessati, solo con ciò che la persona ha detto o accettato.`

// ReadItems legge gli elementi scelti da chi chiede, con i suoi permessi: i riferimenti, senza
// doppioni, e il testo per il modello. Si leggono a ogni domanda: fra un messaggio e l'altro
// l'elemento può essere cambiato, anche per una proposta confermata nella stessa conversazione. Un
// elemento che non c'è più, o che chi chiede non può vedere, si dichiara mancante senza fermare
// la conversazione.
func (s *Services) ReadItems(ctx context.Context, env Env, items []string) ([]Ref, string, error) {
	if s == nil || len(items) == 0 {
		return nil, "", nil
	}
	seen := map[string]bool{}
	var refs []Ref
	var parts []string
	missing := false
	for _, item := range items {
		input, _ := json.Marshal(readIn{Element: item})
		res, err := s.Prepare(ctx, env, ToolRead, input)
		var bad *InputError
		if errors.As(err, &bad) || errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			missing = true
			continue
		}
		if err != nil {
			return nil, "", err
		}
		// Il primo riferimento è l'elemento letto; gli altri sono i suoi legami.
		if len(res.Refs) == 0 || seen[res.Refs[0].ID] {
			continue
		}
		seen[res.Refs[0].ID] = true
		refs = append(refs, res.Refs[0])
		parts = append(parts, res.Text)
	}
	text := ""
	if len(parts) > 0 {
		text = "Gli elementi di cui stiamo parlando, letti adesso:\n" + strings.Join(parts, "\n")
	}
	if missing {
		text = strings.TrimSpace(text + "\n(Uno o più elementi scelti non ci sono più, o la persona non li può vedere: dillo.)")
	}
	return refs, text, nil
}
