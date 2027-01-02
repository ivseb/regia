package core

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/modules"
	"regia/internal/platform/sqlval"
)

// Tipi di legame tra elementi.
const (
	LinkCreate = "create" // quando il primo entra in una fase nasce il secondo
	LinkMove   = "move"   // quando il primo entra in una fase il secondo cambia fase
	LinkWait   = "wait"   // il primo entra in una fase solo se il secondo è arrivato alla sua
)

// ElementLink è un legame che il codice sa eseguire tra due tipi di elemento. L'organizzazione
// decide se è acceso e, volendo, in quali fasi; il resto lo fa il modulo che lo registra.
type ElementLink struct {
	Key  string `json:"-"` // la scrive LinkSetting: due campi con lo stesso nome si annullerebbero nel JSON
	Kind string `json:"kind"`
	From string `json:"from"` // tipo dell'elemento che fa scattare il legame
	To   string `json:"to"`   // tipo dell'elemento che nasce, si muove o si aspetta
	// Default: acceso finché nessuno sceglie.
	Default bool `json:"-"`
	// Fixed: fa parte del funzionamento del prodotto, si vede ma non si spegne.
	Fixed bool `json:"fixed"`
	// FromMeaning e ToMeaning descrivono la fase che vale quando non ne è scelta una.
	FromMeaning string `json:"from_meaning"`
	ToMeaning   string `json:"to_meaning"`
}

// LinkSetting è ciò che l'organizzazione ha scelto per un legame. Una fase vuota è quella che il
// modulo riconosce da sé.
type LinkSetting struct {
	Key       string `json:"key"`
	Enabled   bool   `json:"enabled"`
	FromPhase string `json:"from_phase"`
	ToPhase   string `json:"to_phase"`
}

// LinkState è un legame con le scelte dell'organizzazione.
type LinkState struct {
	ElementLink
	LinkSetting
	// FromDefault e ToDefault sono le fasi che valgono oggi se nessuna è scelta: chi configura legge
	// un nome, non «la fase di esecuzione».
	FromDefault string `json:"from_default"`
	ToDefault   string `json:"to_default"`
}

// Link registra un legame nel catalogo.
func (s *Service) Link(l ElementLink) { s.Hooks.ElementLinks = append(s.Hooks.ElementLinks, l) }

// LinkByKey cerca un legame nel catalogo.
func (s *Service) LinkByKey(key string) (ElementLink, bool) {
	i := slices.IndexFunc(s.Hooks.ElementLinks, func(l ElementLink) bool { return l.Key == key })
	if i < 0 {
		return ElementLink{}, false
	}
	return s.Hooks.ElementLinks[i], true
}

// Links elenca i legami tra elementi di moduli accesi.
func (s *Service) Links(ctx context.Context, tx pgx.Tx) ([]LinkState, error) {
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := controlsql.New(tx).ElementLinkSettings(ctx)
	if err != nil {
		return nil, err
	}
	chosen := map[string]LinkSetting{}
	for _, r := range rows {
		chosen[r.Key] = LinkSetting(r)
	}
	out := []LinkState{}
	for _, l := range s.Hooks.ElementLinks {
		if off[modules.OfType(l.From)] || off[modules.OfType(l.To)] {
			continue
		}
		set, ok := chosen[l.Key]
		if !ok || l.Fixed {
			set = LinkSetting{Key: l.Key, Enabled: l.Default || l.Fixed}
		}
		st := LinkState{ElementLink: l, LinkSetting: set}
		for _, side := range []struct {
			typeKey, meaning string
			to               *string
		}{{l.From, l.FromMeaning, &st.FromDefault}, {l.To, l.ToMeaning, &st.ToDefault}} {
			t, err := LoadType(ctx, tx, side.typeKey)
			if err != nil {
				return nil, err
			}
			*side.to = defaultPhase(t.States, side.meaning)
			if l.Kind == LinkCreate && side.to == &st.ToDefault {
				if *side.to, err = birthPhase(ctx, tx, t); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// defaultPhase è la fase del percorso che corrisponde a un significato; senza significato è la prima.
func defaultPhase(states []State, meaning string) string {
	if st, ok := StateByMeaning(states, meaning); ok && meaning != "" {
		return st.Name
	}
	for _, st := range states {
		switch {
		case st.OffPath:
		case meaning == "", meaning == "done" && st.Category == "done", meaning == MeaningExecution && st.Category == "in_progress":
			return st.Name
		}
	}
	return ""
}

// birthPhase è la fase in cui nasce un elemento del tipo: quella iniziale del suo processo, che non è
// sempre la prima dell'elenco. Un tipo senza processo parte dalla prima.
func birthPhase(ctx context.Context, tx pgx.Tx, t *TypeInfo) (string, error) {
	initial, err := controlsql.New(tx).BirthPhase(ctx, t.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if st, ok := FindState(t.States, initial); ok {
		return st.Name, nil
	}
	return defaultPhase(t.States, ""), nil
}

// LinkOf è la scelta che vale adesso per un legame: spento se uno dei due moduli lo è.
func (s *Service) LinkOf(ctx context.Context, tx pgx.Tx, key string) (LinkSetting, error) {
	l, ok := s.LinkByKey(key)
	if !ok {
		return LinkSetting{Key: key}, nil
	}
	off, err := modules.Off(ctx, tx)
	if err != nil || off[modules.OfType(l.From)] || off[modules.OfType(l.To)] {
		return LinkSetting{Key: key}, err
	}
	return s.LinkChoice(ctx, tx, key)
}

// LinkChoice è la scelta salvata, senza guardare i moduli: serve a chi configura.
func (s *Service) LinkChoice(ctx context.Context, tx pgx.Tx, key string) (LinkSetting, error) {
	l, _ := s.LinkByKey(key)
	out := LinkSetting{Key: key, Enabled: l.Default || l.Fixed}
	row, err := controlsql.New(tx).ElementLinkSetting(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) || l.Fixed {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Enabled, out.FromPhase, out.ToPhase = row.Enabled, row.FromPhase, row.ToPhase
	return out, nil
}

// CheckLink controlla che il legame si possa configurare e che un legame «nasce» non chieda una
// fase d'arrivo: chi nasce parte sempre dalla prima fase del suo processo.
func (s *Service) CheckLink(in LinkSetting) error {
	l, ok := s.LinkByKey(in.Key)
	switch {
	case !ok:
		return InvalidCode("validation.element_link.unknown", "links", "legame «%s» inesistente", in.Key)
	case l.Fixed:
		return InvalidCode("validation.element_link.fixed", "links", "questo legame fa parte del funzionamento e non si cambia")
	case l.Kind == LinkCreate && in.ToPhase != "":
		return InvalidCode("validation.element_link.birth_phase", "links", "chi nasce parte dalla prima fase del suo processo")
	}
	return nil
}

// SaveLink salva la scelta e la registra. Chi chiama ha già controllato i permessi e le fasi.
func (s *Service) SaveLink(ctx context.Context, tx pgx.Tx, actor Actor, in LinkSetting) error {
	if err := s.CheckLink(in); err != nil {
		return err
	}
	before, err := s.LinkChoice(ctx, tx, in.Key)
	if err != nil || before == in {
		return err
	}
	if err := controlsql.New(tx).SaveElementLink(ctx, controlsql.SaveElementLinkParams{Key: in.Key, Enabled: in.Enabled,
		FromPhase: in.FromPhase, ToPhase: in.ToPhase, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "element_link.save", EntityType: "element_link",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Before LinkSetting `json:"before"`
			After  LinkSetting `json:"after"`
		}{before, in})
}

// PathIndex è la posizione di una fase nel percorso principale; -1 se è fuori percorso o non c'è.
func PathIndex(states []State, name string) int {
	at := 0
	for _, st := range states {
		if st.OffPath {
			continue
		}
		if strings.EqualFold(st.Name, name) {
			return at
		}
		at++
	}
	return -1
}
