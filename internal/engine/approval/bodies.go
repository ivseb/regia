package approval

// L'organo che approva. Nelle politiche Approver.Body è l'id di un organo
// preciso oppure, come nelle politiche di prima, il tipo (investment_committee, steering…). Il tipo
// continua a funzionare: decide il primo organo attivo di quel tipo, nell'ordine del nome. Se gli
// organi di quel tipo sono più d'uno la scelta è ambigua: «Chi approva» lo segnala e, al salvataggio,
// chiede di scegliere l'organo preciso.

import (
	"context"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
)

// bodyByID: Body è l'id di un organo, non un tipo.
func bodyByID(body string) bool { return engine.IsUUID(body) }

// resolveBody trova l'organo attivo indicato da Body (id o tipo); "" se non c'è.
func resolveBody(ctx context.Context, tx pgx.Tx, body string) (string, error) {
	q := approvalsql.New(tx)
	find := q.ResolveBodyByKind
	if bodyByID(body) {
		find = q.ResolveBodyByID
	}
	id, err := find(ctx, body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// bodiesOf conta gli organi attivi indicati da Body: per un id 0 o 1, per un tipo quanti ce ne sono.
func bodiesOf(ctx context.Context, tx pgx.Tx, body string) (int, error) {
	q := approvalsql.New(tx)
	count := q.CountBodiesByKind
	if bodyByID(body) {
		count = q.CountBodiesByID
	}
	n, err := count(ctx, body)
	return int(n), err
}

// ambiguousBodies: per ogni tipo di organo citato dalle regole con più organi attivi, quali sono
// («body:<tipo>» → organi). La vista li propone per scegliere quello preciso.
func ambiguousBodies(ctx context.Context, tx pgx.Tx, rules ...[]Rule) (map[string][]Choice, error) {
	var kinds []string
	for _, rs := range rules {
		for _, r := range rs {
			for _, st := range r.Steps {
				for _, a := range st.Approvers {
					if a.Role == "" && a.Body != "" && !bodyByID(a.Body) {
						kinds = append(kinds, a.Body)
					}
				}
			}
		}
	}
	out := map[string][]Choice{}
	if len(kinds) == 0 {
		return out, nil
	}
	rows, err := approvalsql.New(tx).AmbiguousBodies(ctx, kinds)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out["body:"+r.Kind] = append(out["body:"+r.Kind], Choice{Key: r.ID, Name: r.Name})
	}
	return out, nil
}

// FirstBody dice quale organo deciderebbe per primo se si aprisse ora la richiesta della politica dello stage
// per quell'elemento («chi decide e quando» prima ancora di chiedere il cancello). Vuoto se la politica non
// c'è, se la prima regola che vale non passa da un organo o se l'organo non esiste più. Non scrive niente.
func (s *Service) FirstBody(ctx context.Context, tx pgx.Tx, el *engine.Element, stage string) (id, name string, err error) {
	_, p, err := policyFor(ctx, tx, stage, el.TypeID)
	if err != nil || p == nil {
		return "", "", err
	}
	zero := int64(0)
	rule, ok, err := s.match(ctx, tx, el, p.Rules, Facts{AmountCents: &zero})
	if err != nil || !ok || len(rule.Steps) == 0 {
		return "", "", err
	}
	for _, a := range rule.Steps[0].Approvers {
		if a, err = deciding(ctx, tx, a); err != nil {
			return "", "", err
		}
		if a.Body == "" {
			continue
		}
		if id, err = resolveBody(ctx, tx, a.Body); err != nil || id == "" {
			return "", "", err
		}
		name, err = approvalsql.New(tx).BodyName(ctx, id)
		return id, name, err
	}
	return "", "", nil
}

// Chi decide al posto di un organo che l'organizzazione non ha.
//
// Le regole di partenza citano un organo per tipo, ma non tutti hanno quell'organo: senza un sostituto la
// richiesta verrebbe rifiutata e nessuno potrebbe decidere. Il modulo che porta la regola dice, in ordine, chi
// decide in quel caso. Vale solo per il tipo: un organo scelto per nome e poi archiviato resta un errore da
// correggere in «Chi approva», e dove l'organo c'è decide sempre lui.

var (
	standInsMu sync.RWMutex
	standIns   = map[string][]Approver{}
)

// RegisterBodyStandIns dice chi decide, in ordine, quando nessun organo attivo è del tipo kind. Un organo (per tipo)
// vale se c'è; un ruolo, un gruppo o una persona valgono sempre e chiudono l'elenco.
func RegisterBodyStandIns(kind string, who ...Approver) {
	standInsMu.Lock()
	defer standInsMu.Unlock()
	standIns[kind] = who
}

// deciding è l'approvatore che decide davvero: a stesso, o il suo sostituto se a è un tipo di organo che manca.
func deciding(ctx context.Context, tx pgx.Tx, a Approver) (Approver, error) {
	if a.Body == "" || bodyByID(a.Body) {
		return a, nil
	}
	standInsMu.RLock()
	who := standIns[a.Body]
	standInsMu.RUnlock()
	if len(who) == 0 {
		return a, nil
	}
	if id, err := resolveBody(ctx, tx, a.Body); err != nil || id != "" {
		return a, err
	}
	for _, s := range who {
		if s.Body == "" {
			return s, nil
		}
		if id, err := resolveBody(ctx, tx, s.Body); err != nil {
			return a, err
		} else if id != "" {
			return Approver{Body: id}, nil
		}
	}
	return a, nil
}

// standInNames: per ogni tipo di organo citato che non c'è, il nome di chi decide al suo posto. Così «Chi approva»
// mostra chi decide davvero e non un organo «non trovato».
func standInNames(ctx context.Context, tx pgx.Tx, kinds []string, names map[string]string) error {
	for _, k := range kinds {
		if names["body:"+k] != "" {
			continue
		}
		who, err := deciding(ctx, tx, Approver{Body: k})
		if err != nil {
			return err
		}
		var name string
		switch {
		case who.Body == k:
			continue
		case who.Body != "":
			name, err = approvalsql.New(tx).BodyName(ctx, who.Body)
		case who.Role != "":
			name, err = roleDisplayName(ctx, tx, who.Role)
		}
		if err != nil {
			return err
		}
		if name != "" {
			names["body:"+k] = name
		}
	}
	return nil
}
