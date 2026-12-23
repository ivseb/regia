package hosting

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/declared"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/hostingsql"
	"regia/internal/platform/sqlval"
)

// Change è un passaggio che la pipeline dichiara e che una persona deve confermare. Gone: l'indirizzo non c'è più.
type Change struct {
	From string `json:"from"`
	To   string `json:"to"`
	Gone bool   `json:"gone"`
}

// Difference mette insieme le installazioni per cui la pipeline dice la stessa cosa, diversa da ciò che vale.
type Difference struct {
	// Key riconosce la domanda: chi risponde la rimanda, così non si conferma qualcosa che nel frattempo è cambiato.
	Key          string        `json:"key"`
	Changes      []Change      `json:"changes"`
	PlatformFrom string        `json:"platform_from"`
	PlatformTo   string        `json:"platform_to"`
	PlatformNew  bool          `json:"platform_new"` // Regia non conosce ancora quel nome: può essere un altro nome della stessa
	Opens        bool          `json:"opens"`        // la pipeline la dice aperta a Internet
	Items        []Undescribed `json:"items"`
}

// platformBook riconosce una piattaforma da come la chiamano le persone o le pipeline.
type platformBook struct {
	names  map[string]string // id → nome
	ids    map[string]string // nome o altro nome, in minuscolo → id
	guards declared.Guards
}

func newPlatformBook(platforms []hostingsql.PlatformsRow, guards declared.Guards) *platformBook {
	b := &platformBook{names: platformNames(platforms), ids: map[string]string{}, guards: guards}
	for _, p := range platforms {
		for _, a := range p.Aliases {
			b.ids[declared.Fold(a)] = p.ID
		}
	}
	for _, p := range platforms {
		b.ids[declared.Fold(p.Name)] = p.ID
	}
	return b
}

// pending è ciò che di un'installazione aspetta una persona.
type pending struct {
	next     []declared.Address
	steps    []declared.Step
	platform string // il nome detto dalla pipeline, vuoto se non cambia
	from     string
	unknown  bool // nessuna piattaforma si chiama così
	opens    bool
}

func (b *platformBook) pending(addresses, said []byte, platformID, platformSaid string) (pending, error) {
	var out pending
	var cur []declared.Address
	var d declared.Declaration
	if err := json.Unmarshal(addresses, &cur); err != nil {
		return out, err
	}
	if err := json.Unmarshal(said, &d); err != nil {
		return out, err
	}
	now, next := declared.Reconcile(cur, d.Addresses)
	out.next, out.steps = next, declared.Waiting(now, next)
	out.opens = declared.Openest(now) != "internet" && declared.Openest(next) == "internet"
	if to := b.ids[declared.Fold(d.Platform)]; d.Platform != "" && platformID != "" && to != platformID && !b.guards.Move(platformID, to, platformSaid != declared.Pipeline) {
		out.from, out.platform = b.names[platformID], cmp.Or(b.names[to], d.Platform)
		out.unknown = to == ""
	}
	return out, nil
}

func (p pending) any() bool { return len(p.steps) > 0 || p.platform != "" }

// key è uguale per le installazioni a cui si può rispondere insieme.
func (p pending) key() string {
	parts := []string{p.from, p.platform}
	for _, c := range p.changes() {
		parts = append(parts, c.From+">"+c.To)
		if c.Gone {
			parts = append(parts, "-")
		}
	}
	return strings.Join(parts, "|")
}

func (p pending) changes() []Change {
	out := []Change{}
	for _, s := range p.steps {
		if c := (Change{From: s.From, To: s.To, Gone: s.Gone}); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// differences raccoglie ciò che la pipeline dice e che non coincide con ciò che vale. In testa ciò che risulta più esposto.
// Senza everywhere guarda la produzione, più ciò che si apre a Internet ovunque: un collaudo aperto è una porta come le altre.
func differences(all []install, platforms []hostingsql.PlatformsRow, guards declared.Guards, everywhere bool) ([]Difference, error) {
	book := newPlatformBook(platforms, guards)
	out := []Difference{}
	at := map[string]int{}
	for _, i := range all {
		if len(i.Declared) == 0 || i.DeclaredKept {
			continue
		}
		p, err := book.pending(i.AddressList, i.Declared, i.PlatformID, i.PlatformSaid)
		if err != nil {
			return nil, err
		}
		if !p.any() || (!everywhere && !i.IsProduction && !p.opens) {
			continue
		}
		key := p.key()
		n, ok := at[key]
		if !ok {
			n = len(out)
			at[key] = n
			out = append(out, Difference{Key: key, Changes: p.changes(), PlatformFrom: p.from, PlatformTo: p.platform, PlatformNew: p.unknown})
		}
		out[n].Opens = out[n].Opens || p.opens
		out[n].Items = append(out[n].Items, undescribed(i))
	}
	slices.SortStableFunc(out, func(x, y Difference) int {
		if x.Opens != y.Opens {
			return map[bool]int{true: -1, false: 1}[x.Opens]
		}
		return cmp.Compare(len(y.Items), len(x.Items))
	})
	return out, nil
}

// SettleInput risponde a una differenza: Accept prende ciò che dice la pipeline, Same dice che il nome nuovo è della
// piattaforma di adesso, altrimenti resta com'è.
type SettleInput struct {
	Key           string   `json:"key"`
	Installations []string `json:"installations"`
	Accept        bool     `json:"accept"`
	Same          bool     `json:"same,omitempty"`
}

// Settle chiude una differenza per le installazioni scelte e dice quante ne ha chiuse. Quelle per cui nel frattempo la
// pipeline ha detto altro si saltano: chi risponde deve aver visto ciò che conferma.
func (s *Service) Settle(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettleInput) (int, error) {
	if !describes(actor) {
		return 0, engine.ErrForbidden
	}
	if len(in.Installations) == 0 || len(in.Installations) > maxDescribe {
		return 0, engine.InvalidValue("installations", "da 1 a %d installazioni per volta", maxDescribe)
	}
	q := hostingsql.New(tx)
	platforms, err := q.Platforms(ctx)
	if err != nil {
		return 0, err
	}
	guards, err := deploy.LoadGuards(ctx, tx)
	if err != nil {
		return 0, err
	}
	rows, err := q.InstallationsToSettle(ctx, in.Installations)
	if err != nil {
		return 0, err
	}
	book, done := newPlatformBook(platforms, guards), 0
	for _, r := range rows {
		p, err := book.pending(r.Addresses, r.Declared, r.PlatformID, r.PlatformSaid)
		if err != nil {
			return 0, err
		}
		if !p.any() || p.key() != in.Key || (in.Same && !p.unknown) {
			continue
		}
		if err := settleOne(ctx, tx, actor, book, in, r, p); err != nil {
			return 0, err
		}
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.installation.settle", "installation", r.ID, settleAudit{Accepted: in.Accept, Same: in.Same, Steps: p.steps, Platform: p.platform}); err != nil {
			return 0, err
		}
		done++
	}
	if done == 0 || !in.Accept {
		return done, nil
	}
	return done, s.recompute(ctx, tx)
}

func settleOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, book *platformBook, in SettleInput, r hostingsql.InstallationsToSettleRow, p pending) error {
	q := hostingsql.New(tx)
	switch {
	case in.Same:
		// Vale per tutte: dalla seconda in poi il nome c'è già.
		_, err := q.PlatformAlsoCalled(ctx, hostingsql.PlatformAlsoCalledParams{ID: r.PlatformID, Name: p.platform})
		return err
	case in.Accept:
		return accept(ctx, tx, actor, book, r, p)
	}
	return q.InstallationKeep(ctx, r.ID)
}

func accept(ctx context.Context, tx pgx.Tx, actor engine.Actor, book *platformBook, r hostingsql.InstallationsToSettleRow, p pending) error {
	u := hostingsql.InstallationSettleParams{ID: r.ID, Exposure: declared.Openest(p.next), PlatformID: sqlval.OptionalString(r.PlatformID), PlatformSaid: r.PlatformSaid}
	if len(p.next) > 0 {
		u.Url = p.next[0].URL
	}
	var err error
	if u.Addresses, err = json.Marshal(p.next); err != nil {
		return err
	}
	if p.platform != "" {
		name := declared.Fold(p.platform)
		if book.ids[name] == "" {
			if book.ids[name], err = deploy.AddPlatform(ctx, tx, actor, p.platform); err != nil {
				return err
			}
		}
		id := book.ids[name]
		u.PlatformID, u.PlatformSaid = &id, declared.Pipeline
	}
	return hostingsql.New(tx).InstallationSettle(ctx, u)
}
