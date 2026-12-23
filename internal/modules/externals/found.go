package externals

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/externals/internal/externalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
)

// maxFound: quanti indirizzi può mandare una pipeline in una volta.
const maxFound = 300

// Seen è un indirizzo che una pipeline ha trovato in una parte di un'applicazione.
type Seen struct {
	Address string `json:"address"`
	// Name e Way, facoltativi, aiutano chi lo deve riconoscere: come si chiama e se il suo codice gira nelle pagine.
	Name string `json:"name,omitempty"`
	Way  string `json:"way,omitempty"`
}

// Finding sono gli indirizzi trovati in un ambiente, o nella build se Environment è vuoto. Complete: l'elenco è completo, e
// ciò che manca non c'è più.
type Finding struct {
	Environment string `json:"environment,omitempty"`
	Complete    bool   `json:"complete,omitempty"`
	Items       []Seen `json:"items"`
}

// Received dice che cosa ha fatto Regia di un invio.
type Received struct {
	Known   int // già in elenco
	New     int // mai visti prima
	Skipped int // indirizzi nostri o che non stanno su Internet
	Lost    int // non più trovati
	Changed bool
}

// Receive registra ciò che una pipeline ha trovato in una parte (serviceID) di un'applicazione. Ciò che non si riconosce
// diventa un servizio da descrivere.
func (s *Service) Receive(ctx context.Context, tx pgx.Tx, actor engine.Actor, serviceID string, in Finding) (*Received, error) {
	if len(in.Items) == 0 && !in.Complete {
		return nil, engine.Required("items", "serve almeno un indirizzo (o complete, se non ce ne sono)")
	}
	if len(in.Items) > maxFound {
		return nil, engine.InvalidValue("items", "al massimo %d indirizzi per invio", maxFound)
	}
	q := externalsql.New(tx)
	// Due pipeline insieme non devono creare due volte lo stesso servizio.
	if err := q.LockCensus(ctx); err != nil {
		return nil, err
	}
	known, err := loadBook(ctx, q)
	if err != nil {
		return nil, err
	}
	out := &Received{}
	env := clip.TrimmedRunes(in.Environment, 100)
	if env != "" {
		if env, err = q.EnvironmentName(ctx, env); err != nil {
			return nil, err
		}
	}
	at := pgtype.Timestamptz{Time: s.now(), Valid: true}
	found := []string{}
	for _, item := range in.Items {
		id, fresh, err := s.recognize(ctx, tx, q, actor, known, item)
		if err != nil {
			return nil, err
		}
		switch {
		case id == "":
			out.Skipped++
			continue
		case slices.Contains(found, id):
			continue
		case fresh:
			out.New++
		default:
			out.Known++
		}
		found = append(found, id)
		n, err := q.Sight(ctx, externalsql.SightParams{ExternalID: id, ServiceID: serviceID, Environment: env, At: at})
		if err != nil {
			return nil, err
		}
		out.Changed = out.Changed || n > 0
	}
	if in.Complete {
		n, err := q.Lost(ctx, externalsql.LostParams{ServiceID: serviceID, Environment: env, Found: found, At: at})
		if err != nil {
			return nil, err
		}
		out.Lost, out.Changed = int(n), out.Changed || n > 0
	}
	return out, nil
}

func loadBook(ctx context.Context, q *externalsql.Queries) (*book, error) {
	b := &book{owner: map[string]string{}}
	known, err := q.KnownAddresses(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range known {
		if k.Status == "ours" {
			b.ours = append(b.ours, k.Address)
		} else {
			b.owner[k.Address] = k.ID
		}
	}
	own, err := q.OwnAddresses(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range own {
		if h := host(u); h != "" {
			b.ours = append(b.ours, h)
		}
	}
	return b, nil
}

// recognize trova di quale servizio è un indirizzo, o ne crea uno da descrivere (fresh). Vuoto se è nostro o non è pubblico.
func (s *Service) recognize(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, b *book, item Seen) (id string, fresh bool, err error) {
	h := host(item.Address)
	if h == "" {
		return "", false, nil
	}
	if id := b.find(h); id != "" {
		return id, false, nil
	}
	if b.own(h) {
		return "", false, nil
	}
	name := clip.TrimmedRunes(item.Name, 200)
	if name == "" {
		name = h
	}
	way := item.Way
	if way != "page" && way != "call" {
		way = ""
	}
	id, err = q.InsertService(ctx, externalsql.InsertServiceParams{Name: name, Addresses: []string{h}, Way: way})
	if err != nil {
		return "", false, err
	}
	b.owner[h] = id
	return id, true, audit.AppendPayload(ctx, tx, event(actor, "found", id), saved{Name: name})
}
