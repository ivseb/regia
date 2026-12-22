package portal

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

// Catalogo del portale. Ogni voce è una carta che il richiedente sceglie e
// crea un elemento di un tipo con il suo modulo: passi, campi scelti tra quelli del tipo (con etichetta, aiuto,
// obbligo e condizione di visibilità per voce) e regole di instradamento «se… allora assegna…».
// Senza voci salvate il catalogo è quello di prima: una voce per ogni tipo esposto, con il modulo di sempre.
// Il modulo si modifica in una bozza e si pubblica; nome, attivazione, gruppo e ordine valgono subito.

// FormField è un campo del modulo: uno del tipo (key) o un dato della domanda (std). Le parti vuote seguono il campo.
type FormField struct {
	Key         string `json:"key"`
	Std         bool   `json:"std,omitempty"`
	Label       string `json:"label,omitempty"`
	Help        string `json:"help,omitempty"`
	Required    bool   `json:"required,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
}

// FormStep è un passo del wizard. Preset «context» o «details»: il titolo vuoto prende quello di prodotto.
type FormStep struct {
	Preset string      `json:"preset,omitempty"`
	Title  string      `json:"title,omitempty"`
	Intro  string      `json:"intro,omitempty"`
	Fields []FormField `json:"fields"`
}

// Route: «se [when] allora assegna il ruolo a un team (il suo referente) o a un gruppo, con priorità ed etichetta».
type Route struct {
	When     string `json:"when,omitempty"`
	Role     string `json:"role,omitempty"`
	TeamID   string `json:"team_id,omitempty"`
	GroupID  string `json:"group_id,omitempty"`
	Priority string `json:"priority,omitempty"` // low | medium | high
	Label    string `json:"label,omitempty"`
}

// EntryForm è il modulo di una voce del catalogo del portale: introduzione, etichette, passi del wizard con i
// loro campi, regole di instradamento e regola per lo sponsor.
type EntryForm struct {
	Intro      string     `json:"intro,omitempty"`
	TitleLabel string     `json:"title_label,omitempty"`
	DescLabel  string     `json:"desc_label,omitempty"`
	Steps      []FormStep `json:"steps"`
	Routes     []Route    `json:"routes"`
	// Sponsor: chi è lo sponsor delle richieste della voce.
	Sponsor SponsorRule `json:"sponsor"`
}

// SponsorRule dice chi indica lo sponsor: il richiedente nel modulo (requester), il responsabile
// dell'unità richiedente (unit_manager), una persona fissa (member) o, vuoto, il demand manager dopo.
type SponsorRule struct {
	Mode     string `json:"mode,omitempty"`
	MemberID string `json:"member_id,omitempty"`
}

// Entry è una voce del catalogo del portale: quello che il richiedente sceglie per aprire una richiesta, con
// il tipo di richiesta che crea. Form è il modulo pubblicato; Draft la bozza in modifica, nil se non ce n'è.
type Entry struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Icon        string     `json:"icon"`
	Type        string     `json:"type"`
	Position    int        `json:"position"`
	Active      bool       `json:"active"`
	GroupID     string     `json:"group_id"`
	Form        EntryForm  `json:"form"`
	Draft       *EntryForm `json:"draft"`
	PublishedAt *time.Time `json:"published_at"`
	// PublishedBy: il nome di chi ha pubblicato il modulo online; vuoto se non si sa.
	PublishedBy string `json:"published_by"`
	// CanEdit: l'attore può modificare questa voce (portfolio.admin o responsabile della voce).
	CanEdit bool `json:"can_edit"`
}

const maxSteps, maxRoutes = 8, 20

var priorityTags = map[string]string{"low": "Priorità bassa", "medium": "Priorità media", "high": "Priorità alta"}

func normalizeForm(f *EntryForm) {
	if f.Steps == nil {
		f.Steps = []FormStep{}
	}
	for i := range f.Steps {
		if f.Steps[i].Fields == nil {
			f.Steps[i].Fields = []FormField{}
		}
	}
	if f.Routes == nil {
		f.Routes = []Route{}
	}
}

// defaultForm è il modulo di sempre: «Tempi e contesto» con i dati della domanda e «Altri dettagli» con i campi.
func defaultForm(pt PortalType) EntryForm {
	f := EntryForm{Steps: []FormStep{}, Routes: []Route{}}
	if len(pt.Standard) > 0 {
		st := FormStep{Preset: "context", Fields: []FormField{}}
		for _, k := range pt.Standard {
			st.Fields = append(st.Fields, FormField{Key: k, Std: true})
		}
		f.Steps = append(f.Steps, st)
	}
	if len(pt.Fields) > 0 {
		st := FormStep{Preset: "details", Fields: []FormField{}}
		for _, k := range pt.Fields {
			st.Fields = append(st.Fields, FormField{Key: k})
		}
		f.Steps = append(f.Steps, st)
	}
	return f
}

// portalType: i campi e i dati della domanda che il modulo pubblicato chiede.
func (e *Entry) portalType() PortalType {
	pt := PortalType{Type: e.Type, Label: e.Label, Description: e.Description, Fields: []string{}, Standard: []string{}}
	for _, st := range e.Form.Steps {
		for _, f := range st.Fields {
			if f.Std {
				pt.Standard = append(pt.Standard, f.Key)
			} else {
				pt.Fields = append(pt.Fields, f.Key)
			}
		}
	}
	return pt
}

func (s *Service) storedEntries(ctx context.Context, tx pgx.Tx) ([]Entry, bool, error) {
	rows, err := portalsql.New(tx).StoredEntries(ctx)
	if err != nil {
		return nil, false, err
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e, err := storedEntry(r)
		if err != nil {
			return nil, false, err
		}
		out = append(out, e)
	}
	return out, len(out) > 0, nil
}

// storedEntry legge il modulo pubblicato e la bozza (jsonb) di una voce salvata.
func storedEntry(r portalsql.StoredEntriesRow) (Entry, error) {
	e := Entry{ID: r.ID, Key: r.Key, Label: r.Label, Description: r.Description, Category: r.Category, Icon: r.Icon, Type: r.TypeKey,
		Position: r.Position, Active: r.Active, GroupID: sqlval.Deref(r.GroupID), PublishedAt: r.PublishedAt, PublishedBy: sqlval.Deref(r.PublishedBy)}
	if len(r.Form) > 0 {
		if err := json.Unmarshal(r.Form, &e.Form); err != nil {
			return e, err
		}
	}
	normalizeForm(&e.Form)
	if len(r.Draft) > 0 && string(r.Draft) != "null" {
		d := EntryForm{}
		if err := json.Unmarshal(r.Draft, &d); err != nil {
			return e, err
		}
		normalizeForm(&d)
		e.Draft = &d
	}
	return e, nil
}

// loadPortal: la configurazione del portale con i tipi delle voci e il catalogo (salvato, o quello di sempre).
func (s *Service) loadPortal(ctx context.Context, tx pgx.Tx) (*PortalSettings, []Entry, error) {
	ps, err := s.loadPortalSettings(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	entries, stored, err := s.storedEntries(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if !stored {
		for i, t := range ps.Types {
			entries = append(entries, Entry{Key: t.Type, Label: t.Label, Description: t.Description, Icon: "doc", Type: t.Type,
				Position: i, Active: true, Form: defaultForm(t)})
		}
		return ps, entries, nil
	}
	for i := range entries {
		e := &entries[i]
		pt := e.portalType()
		j := slices.IndexFunc(ps.Types, func(t PortalType) bool { return t.Type == e.Type })
		if j < 0 {
			ps.Types = append(ps.Types, pt)
			continue
		}
		for _, k := range pt.Fields {
			if !slices.Contains(ps.Types[j].Fields, k) {
				ps.Types[j].Fields = append(ps.Types[j].Fields, k)
			}
		}
		for _, k := range pt.Standard {
			if !slices.Contains(ps.Types[j].Standard, k) {
				ps.Types[j].Standard = append(ps.Types[j].Standard, k)
			}
		}
	}
	return ps, entries, nil
}

// entryFor trova la voce attiva e visibile alla persona (nil se non c'è).
func (s *Service) entryFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, []Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	for i := range entries {
		e := &entries[i]
		if e.Key != key || !e.Active {
			continue
		}
		if e.GroupID != "" {
			ok, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil || !ok {
				return nil, entries, err
			}
		}
		return e, entries, nil
	}
	return nil, entries, nil
}

func (s *Service) inGroup(ctx context.Context, tx pgx.Tx, actor engine.Actor, groupID string) (bool, error) {
	return portalsql.New(tx).InGroup(ctx, portalsql.InGroupParams{GroupID: groupID, MemberID: actor.MemberID})
}
