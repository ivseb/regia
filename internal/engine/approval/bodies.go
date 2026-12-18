package approval

// L'organo che approva (verifica di usabilità, G9). Nelle politiche Approver.Body è l'id di un organo
// preciso oppure, come nelle politiche di prima, il tipo (investment_committee, steering…). Il tipo
// continua a funzionare: decide il primo organo attivo di quel tipo, nell'ordine del nome. Se gli
// organi di quel tipo sono più d'uno la scelta è ambigua: «Chi approva» lo segnala e, al salvataggio,
// chiede di scegliere l'organo preciso.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// bodyByID: Body è l'id di un organo, non un tipo.
func bodyByID(body string) bool { return engine.IsUUID(body) }

// resolveBody trova l'organo attivo indicato da Body (id o tipo); "" se non c'è.
func resolveBody(ctx context.Context, tx pgx.Tx, body string) (string, error) {
	q := `select id::text from governance_bodies where kind = $1 and not archived order by lower(name), id limit 1`
	if bodyByID(body) {
		q = `select id::text from governance_bodies where id::text = $1 and not archived`
	}
	var id string
	err := tx.QueryRow(ctx, q, body).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// bodiesOf conta gli organi attivi indicati da Body: per un id 0 o 1, per un tipo quanti ce ne sono.
func bodiesOf(ctx context.Context, tx pgx.Tx, body string) (int, error) {
	q := `select count(*) from governance_bodies where kind = $1 and not archived`
	if bodyByID(body) {
		q = `select count(*) from governance_bodies where id::text = $1 and not archived`
	}
	var n int
	err := tx.QueryRow(ctx, q, body).Scan(&n)
	return n, err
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
	rows, err := tx.Query(ctx, `select kind, id::text, name from governance_bodies b
		where kind = any($1) and not archived
		  and (select count(*) from governance_bodies o where o.kind = b.kind and not o.archived) > 1
		order by kind, lower(name), id`, kinds)
	if err != nil {
		return nil, err
	}
	var kind, id, name string
	_, err = pgx.ForEachRow(rows, []any{&kind, &id, &name}, func() error {
		out["body:"+kind] = append(out["body:"+kind], Choice{Key: id, Name: name})
		return nil
	})
	return out, err
}

// FirstBody dice quale organo deciderebbe per primo se si aprisse ora la richiesta della politica dello stage
// per quell'elemento (L3: «chi decide e quando» prima ancora di chiedere il cancello). Vuoto se la politica non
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
		if a.Body == "" {
			continue
		}
		if id, err = resolveBody(ctx, tx, a.Body); err != nil || id == "" {
			return "", "", err
		}
		err = tx.QueryRow(ctx, "select name from governance_bodies where id::text = $1", id).Scan(&name)
		return id, name, err
	}
	return "", "", nil
}
