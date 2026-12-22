package portal

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/portalsql"
)

// ---------------------------------------------------------------------------
// Vista del richiedente

// PortalTypeView è un tipo esposto con i campi da compilare.
type PortalTypeView struct {
	Type        string             `json:"type"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Fields      []engine.FieldView `json:"fields"`
	Standard    []NamedField       `json:"standard"`
}

// Draft è una bozza di richiesta del portale così come la legge il richiedente, con gli allegati già caricati,
// che diventano allegati della richiesta all'invio.
type Draft struct {
	ID    string `json:"id"`
	Entry string `json:"entry"` // voce di catalogo (senza catalogo, la chiave del tipo)
	Type  string `json:"type"`
	Title string `json:"title"`
	// Data: i dati del modulo. Resta una mappa perché contiene i campi personalizzati scelti dalla voce di catalogo.
	Data map[string]any `json:"data"`
	Step int            `json:"step"`
	// Files: gli allegati già caricati nel modulo (diventano allegati della richiesta all'invio).
	Files     []DraftFile `json:"files"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// MyRequest è una richiesta nell'elenco «Le mie richieste».
type MyRequest struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	TypeName  string    `json:"type_name"`
	Phase     string    `json:"phase"`
	Category  string    `json:"category"`
	Text      string    `json:"text"` // la fase in parole semplici
	Step      int       `json:"step"` // posizione nel percorso principale (1…), 0 fuori percorso
	Steps     int       `json:"steps"`
	Comments  int       `json:"comments"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Returned: rimandata al richiedente (tornata nella prima fase da un'altra, per mano di qualcun altro):
	// la home del portale la mette in evidenza, non tra le altre.
	Returned bool `json:"returned,omitempty"`
	// Asked: chi la segue ha fatto una domanda a cui il richiedente non ha ancora risposto.
	Asked bool `json:"asked,omitempty"`
	// Role: il ruolo di chi guarda quando non è il richiedente (sponsor, referente di business).
	Role string `json:"role,omitempty"`
}

// Portal è la pagina iniziale del portale del richiedente: benvenuto, tipi e voci di catalogo che la persona
// può usare, unità, bozze e le sue richieste.
type Portal struct {
	Welcome string           `json:"welcome"`
	Types   []PortalTypeView `json:"types"`
	// Entries: le voci del catalogo che la persona può usare, ciascuna con il suo modulo.
	Entries []EntryView  `json:"entries"`
	Units   []NamedField `json:"units"`
	// MyUnit è l'unità di cui la persona fa parte (unit_members): il portale la propone già scelta.
	MyUnit   string      `json:"my_unit"`
	Drafts   []Draft     `json:"drafts"`
	Requests []MyRequest `json:"requests"`
}

// Portal è la pagina del richiedente: benvenuto, tipi, bozze e richieste.
func (s *Service) Portal(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Portal, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	ps, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Portal{Welcome: ps.Welcome, Types: []PortalTypeView{}, Entries: []EntryView{}, Units: []NamedField{}, Drafts: []Draft{}}
	for _, e := range entries {
		if !e.Active {
			continue
		}
		if e.GroupID != "" {
			in, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil {
				return nil, err
			}
			if !in {
				continue
			}
		}
		v, err := s.entryView(ctx, tx, e, e.Form)
		if err != nil {
			return nil, err
		}
		out.Entries = append(out.Entries, *v)
	}
	for _, t := range ps.Types {
		v, err := s.typeView(ctx, tx, t)
		if err != nil {
			return nil, err
		}
		if v != nil {
			out.Types = append(out.Types, *v)
		}
	}
	if out.Units, out.MyUnit, err = s.unitsFor(ctx, tx, actor); err != nil {
		return nil, err
	}
	if out.Drafts, err = s.drafts(ctx, tx, actor); err != nil {
		return nil, err
	}
	out.Requests, err = s.myRequests(ctx, tx, actor, ps)
	return out, err
}

func (s *Service) typeView(ctx context.Context, tx pgx.Tx, t PortalType) (*PortalTypeView, error) {
	views, err := s.Eng.TypeFields(ctx, tx, t.Type)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := &PortalTypeView{Type: t.Type, Label: t.Label, Description: t.Description, Fields: []engine.FieldView{}, Standard: []NamedField{}}
	for _, key := range t.Fields {
		for _, f := range views {
			if f.Key == key && !f.Archived {
				v.Fields = append(v.Fields, f)
			}
		}
	}
	for _, f := range StandardFields {
		if slices.Contains(t.Standard, f.Key) {
			v.Standard = append(v.Standard, NamedField{Key: f.Key, Name: f.Label})
		}
	}
	return v, nil
}

func (s *Service) myRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, ps *PortalSettings) ([]MyRequest, error) {
	rows, err := portalsql.New(tx).MyRequests(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]MyRequest, len(rows))
	typeKeys := map[string]string{}
	for i, r := range rows {
		out[i] = myRequestOf(r)
		typeKeys[r.ID] = r.TypeKey
	}
	paths := map[string][]string{}
	for i := range out {
		tk := typeKeys[out[i].ID]
		if _, ok := paths[tk]; !ok {
			paths[tk] = nil
			if t, err := engine.LoadType(ctx, tx, tk); err == nil {
				for _, st := range t.States {
					if !st.OffPath {
						paths[tk] = append(paths[tk], st.Name)
					}
				}
			}
		}
		out[i].Steps = len(paths[tk])
		out[i].Step = slices.Index(paths[tk], out[i].Phase) + 1
		// Un rientro fuori percorso (es. progetto annullato) è una decisione
		// interna. Solo chi apre la richiesta può completare nuovamente la bozza.
		out[i].Returned = out[i].Returned && out[i].Step == 1 && out[i].Role == ""
		out[i].Asked = out[i].Asked && out[i].Role == ""
		out[i].Text = plainText(ps, out[i].Phase, "")
		if out[i].Role != "" && out[i].Text == defaultPhaseTexts["Bozza"] {
			out[i].Text = draftReadOnly // chi la legge soltanto non la modifica né la invia
		}
	}
	return out, nil
}

func plainText(ps *PortalSettings, phase, processDesc string) string {
	if t := ps.PhaseTexts[phase]; t != "" {
		return t
	}
	if t := defaultPhaseTexts[phase]; t != "" {
		return t
	}
	return processDesc
}
