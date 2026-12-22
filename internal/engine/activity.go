package engine

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"

	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Activity è una voce della storia di un elemento.
type Activity struct {
	ID        int64     `json:"id"`
	ActorID   *string   `json:"actor_id"`
	ActorName string    `json:"actor_name"`
	Kind      string    `json:"kind"`
	FieldKey  *string   `json:"field_key"`
	Added     any       `json:"added"`
	Removed   any       `json:"removed"`
	CreatedAt time.Time `json:"created_at"`
	// Per i collegamenti: il nome leggibile della relazione nel verso della voce («usa»,
	// «usata da») e l'altro elemento («ARC-3 Backend API clienti»), se chi legge può vederlo.
	RelationLabel string `json:"relation_label,omitempty"`
	Other         string `json:"other,omitempty"`
}

func addActivity(ctx context.Context, tx pgx.Tx, elementID, actorID, kind, field string, added, removed any) error {
	return elementsql.New(tx).InsertActivity(ctx, elementsql.InsertActivityParams{
		ElementID: elementID, ActorID: sqlval.OptionalString(actorID), Kind: kind, FieldKey: sqlval.OptionalString(field),
		Added: jsonBytes(added), Removed: jsonBytes(removed)})
}

// AddActivity è la versione per i moduli (es. decisioni di approvazione nella storia).
func AddActivity(ctx context.Context, tx pgx.Tx, elementID, actorID, kind, field string, added, removed any) error {
	return addActivity(ctx, tx, elementID, actorID, kind, field, added, removed)
}

// jsonBytes prepara un valore per le colonne jsonb della storia. I valori semplici (testi,
// numeri, elenchi dei campi personalizzati) si codificano qui: pgx passerebbe un testo Go
// così com'è, come JSON già scritto.
func jsonBytes(v any) []byte {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return x
	case json.RawMessage:
		return x
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// History restituisce la storia dell'elemento, dalla voce più vecchia; after = ultimo id già letto. Le voci delle ore
// registrate dicono chi ha lavorato e quanto: escono solo quelle delle persone in hoursOf (nil = tutte).
func History(ctx context.Context, tx pgx.Tx, elementID string, after int64, limit int, hoursOf []string) ([]Activity, error) {
	rows, err := elementsql.New(tx).ListActivities(ctx, elementsql.ListActivitiesParams{
		ElementID: elementID, After: after, MaxRows: int32(limit), HoursOf: hoursOf})
	if err != nil {
		return nil, err
	}
	out := make([]Activity, 0, len(rows))
	system := i18n.Tc(ctx, "engine.system")
	for _, r := range rows {
		a := Activity{ID: r.ID, ActorID: r.ActorID, ActorName: r.ActorName, Kind: r.Kind, FieldKey: r.FieldKey, CreatedAt: r.CreatedAt}
		if a.ActorName == "" {
			a.ActorName = system
		}
		if len(r.Added) > 0 {
			_ = json.Unmarshal(r.Added, &a.Added)
		}
		if len(r.Removed) > 0 {
			_ = json.Unmarshal(r.Removed, &a.Removed)
		}
		out = append(out, a)
	}
	return out, nil
}

// Describe arricchisce le voci di collegamento con il nome leggibile della relazione e
// dell'altro elemento: la storia non deve mostrare chiavi interne come «uses_app.inverse».
// L'altro elemento si nomina solo se actor può leggerlo. elementID è l'elemento di cui si legge la
// storia: le voci vecchie dei documenti collegati portano le chiavi dei due lati («DOC-3»,
// «PRJ-1») e non gli identificativi, quindi l'altro lato è quello diverso da lui.
func (s *Service) Describe(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, items []Activity) error {
	names, err := relationNames(ctx, tx)
	if err != nil {
		return err
	}
	d := &relationDescriber{s: s, ctx: ctx, tx: tx, actor: actor, q: elementsql.New(tx), names: names, refs: map[string]string{}}
	for i := range items {
		a := &items[i]
		if a.Kind != "relation" || a.FieldKey == nil {
			continue
		}
		if err := d.describe(a, elementID); err != nil {
			return err
		}
	}
	return nil
}

// relationNames dà, per ogni tipo di relazione, il nome in uscita e quello in entrata, tradotti per le relazioni di sistema.
func relationNames(ctx context.Context, tx pgx.Tx) (map[string][2]string, error) {
	lang := i18n.Lang(ctx)
	names := map[string][2]string{}
	types, err := elementsql.New(tx).ListRelationTypeNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		out, in := t.OutwardName, t.InwardName
		if t.IsSystem { // i nomi delle relazioni di sistema hanno la traduzione; quelli del tenant restano suoi
			out, in = i18n.Name(lang, out), i18n.Name(lang, in)
		}
		names[t.Key] = [2]string{out, in}
	}
	return names, nil
}

// relationDescriber risolve i nomi leggibili delle voci di collegamento, tenendo in memoria le etichette già lette.
type relationDescriber struct {
	s     *Service
	ctx   context.Context
	tx    pgx.Tx
	actor Actor
	q     *elementsql.Queries
	names map[string][2]string
	refs  map[string]string
}

// byKey riporta una chiave o un identificativo all'identificativo; vuoto se l'elemento non esiste.
func (d *relationDescriber) byKey(id string) (string, error) {
	if uuidRe.MatchString(id) {
		return id, nil
	}
	found, err := d.q.ElementRefID(d.ctx, id)
	if err != nil || found == nil {
		return "", err
	}
	return *found, nil
}

// ref dà l'etichetta dell'elemento se l'attore può leggerlo, altrimenti vuoto.
func (d *relationDescriber) ref(id string) (string, error) {
	if v, ok := d.refs[id]; ok {
		return v, nil
	}
	d.refs[id] = ""
	if ok, err := d.s.CanRead(d.ctx, d.tx, d.actor, id); err != nil || !ok {
		return "", err
	}
	v, err := d.q.ElementRefLabel(d.ctx, id)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	d.refs[id] = v
	return v, err
}

// describe compila nome della relazione e altro elemento di una voce di collegamento.
func (d *relationDescriber) describe(a *Activity, elementID string) error {
	key, inverse := *a.FieldKey, false
	if k, ok := strings.CutSuffix(key, ".inverse"); ok {
		key, inverse = k, true
	}
	key = strings.TrimSuffix(key, ".attrs")
	if n, ok := d.names[key]; ok {
		a.RelationLabel = n[0]
		if inverse {
			a.RelationLabel = n[1]
		}
	}
	for _, side := range []any{a.Added, a.Removed} {
		m, _ := side.(map[string]any)
		for _, f := range []string{"target", "source"} {
			if id, _ := m[f].(string); id != "" && a.Other == "" {
				id, err := d.byKey(id)
				if err != nil {
					return err
				}
				if id == "" {
					continue
				}
				if id == elementID {
					if n, ok := d.names[key]; ok && f == "target" {
						a.RelationLabel = n[1]
					}
					continue
				}
				other, err := d.ref(id)
				if err != nil {
					return err
				}
				a.Other = other
			}
		}
	}
	return nil
}
