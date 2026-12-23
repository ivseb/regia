package core

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/modules"
)

// Un modulo spento non agisce: le azioni che creerebbero i suoi elementi non fanno nulla e i dati
// che solo lui aggiorna non fermano gli elementi degli altri moduli. Le regole restano scritte nei
// processi e tornano a valere quando il modulo si riaccende.

// ActionModule dice quale modulo deve essere acceso perché le azioni indicate abbiano effetto. Chiamata più
// volte per la stessa azione, ne basta uno.
func (s *Service) ActionModule(module string, kinds ...string) {
	if s.Hooks.ActionModules == nil {
		s.Hooks.ActionModules = map[string][]string{}
	}
	for _, k := range kinds {
		s.Hooks.ActionModules[k] = append(s.Hooks.ActionModules[k], module)
	}
}

// FactModule dice quale modulo alimenta i dati indicati sugli elementi di un altro modulo. Una
// chiave che finisce con «*» vale per tutti i dati che iniziano così.
func (s *Service) FactModule(typeKey, module string, keys ...string) {
	if s.Hooks.FactModules == nil {
		s.Hooks.FactModules = map[string][]FactOwner{}
	}
	for _, k := range keys {
		s.Hooks.FactModules[typeKey] = append(s.Hooks.FactModules[typeKey], FactOwner{Key: strings.ToLower(k), Module: module})
	}
}

// FactOwner è il modulo che alimenta un dato di un elemento non suo.
type FactOwner struct{ Key, Module string }

func (o FactOwner) covers(key string) bool {
	if p, ok := strings.CutSuffix(o.Key, "*"); ok {
		return strings.HasPrefix(key, p)
	}
	return key == o.Key
}

// ModuleOfFact è il modulo esterno che alimenta il dato sull'elemento; vuoto se il dato è del tipo.
func (s *Service) ModuleOfFact(typeKey, key string) string {
	for _, o := range s.Hooks.FactModules[typeKey] {
		if o.covers(strings.ToLower(key)) {
			return o.Module
		}
	}
	return ""
}

// ActionOn dice se l'azione può avere effetto: il suo modulo, se ne ha uno, è acceso.
func (s *Service) ActionOn(ctx context.Context, tx pgx.Tx, a Action) (bool, error) {
	if a.Kind == ActionCreateLinked {
		return modules.TypeOn(ctx, tx, a.Params["type"])
	}
	if len(s.Hooks.ActionModules[a.Kind]) == 0 {
		return true, nil
	}
	off, err := modules.Off(ctx, tx)
	return !s.ActionOff(off, a.Kind), err
}

// ActionOff dice, dato l'elenco dei moduli spenti, se l'azione non farebbe nulla.
func (s *Service) ActionOff(off map[string]bool, kind string) bool {
	need := s.Hooks.ActionModules[kind]
	return len(need) > 0 && !modules.AnyOn(off, need...)
}

// DormantFacts sono, tra i dati citati, quelli che nessuno aggiorna perché il loro modulo è spento.
// Se la condizione usa solo dati del tipo non legge nulla dal database.
func (s *Service) DormantFacts(ctx context.Context, tx pgx.Tx, typeKey string, keys []string) (map[string]bool, error) {
	if !slices.ContainsFunc(keys, func(k string) bool { return s.ModuleOfFact(typeKey, k) != "" }) {
		return nil, nil
	}
	off, err := modules.Off(ctx, tx)
	if err != nil || len(off) == 0 {
		return nil, err
	}
	var out map[string]bool
	for _, k := range keys {
		if off[s.ModuleOfFact(typeKey, k)] {
			if out == nil {
				out = map[string]bool{}
			}
			out[strings.ToLower(k)] = true
		}
	}
	return out, nil
}
