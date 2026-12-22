package providers

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Entità del registro delle informazioni DORA (migrazione 0154): l'entità che tiene il registro e
// le entità finanziarie del gruppo nel perimetro, con LEI, paese, tipo, autorità competente, date
// di inclusione ed esclusione ed entità madre; e quali entità usano ciascun accordo contrattuale
// con i fornitori ICT. Le entità non sono elementi: sono anagrafica del modulo, come i contratti.
// Leggono tutti (element.read), modifica chi amministra il rischio ICT (risk.admin).

// Entity è un'entità del registro.
type Entity struct {
	ID                 string  `json:"id"`
	LEI                string  `json:"lei"`
	Name               string  `json:"name"`
	Country            *string `json:"country"`
	EntityType         string  `json:"entity_type"`
	CompetentAuthority string  `json:"competent_authority"`
	RegisterHolder     bool    `json:"is_register_holder"`
	ParentLEI          *string `json:"parent_lei"`
	ParentName         string  `json:"parent_name"`
	IncludedOn         *string `json:"included_on"`
	ExcludedOn         *string `json:"excluded_on"`
	Notes              string  `json:"notes"`
	// InScope: inclusa e non ancora esclusa alla data di oggi.
	InScope bool `json:"in_scope"`
	// Contracts: gli accordi contrattuali che l'entità usa.
	Contracts []EntityContract `json:"contracts"`
}

// EntityContract è un accordo usato da un'entità.
type EntityContract struct {
	ID          string `json:"id"`
	Reference   string `json:"reference"`
	ProviderKey string `json:"provider_key"`
	Provider    string `json:"provider"`
}

// EntityRef è un'entità come compare nel contratto.
type EntityRef struct {
	ID   string `json:"id"`
	LEI  string `json:"lei"`
	Name string `json:"name"`
}

// EntityTypes sono i tipi di entità finanziaria proposti nell'interfaccia (categorie dell'art. 2,
// par. 1, del Reg. (UE) 2022/2554, riassunte da noi: da verificare). Il campo resta libero.
var EntityTypes = []string{
	"ente creditizio", "istituto di pagamento", "istituto di moneta elettronica", "impresa di investimento",
	"fornitore di servizi per le cripto-attività", "depositario centrale di titoli", "controparte centrale",
	"sede di negoziazione", "repertorio di dati sulle negoziazioni", "gestore di fondi di investimento alternativi",
	"società di gestione (OICVM)", "fornitore di servizi di comunicazione dati", "impresa di assicurazione",
	"impresa di riassicurazione", "intermediario assicurativo", "ente pensionistico aziendale o professionale",
	"agenzia di rating del credito", "amministratore di indici di riferimento critici",
	"fornitore di servizi di crowdfunding", "repertorio di dati sulle cartolarizzazioni",
}

// EntityInput crea o modifica un'entità. Nella modifica solo i campi valorizzati cambiano.
type EntityInput struct {
	LEI                *string `json:"lei"`
	Name               *string `json:"name"`
	Country            *string `json:"country"`
	EntityType         *string `json:"entity_type"`
	CompetentAuthority *string `json:"competent_authority"`
	RegisterHolder     *bool   `json:"is_register_holder"`
	ParentLEI          *string `json:"parent_lei"`
	ParentName         *string `json:"parent_name"`
	IncludedOn         *string `json:"included_on"`
	ExcludedOn         *string `json:"excluded_on"`
	Notes              *string `json:"notes"`
}

// normLEI controlla il formato del codice LEI come per i fornitori (providers.go).
func normLEI(field string, p *string) error {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.TrimSpace(*p))
	if v != "" && !leiRe.MatchString(v) {
		return engine.InvalidValue(field, "codice LEI non valido (20 caratteri: lettere maiuscole e cifre)")
	}
	*p = v
	return nil
}

func (in *EntityInput) validate(create bool) error {
	if err := normLEI("lei", in.LEI); err != nil {
		return err
	}
	if err := normLEI("parent_lei", in.ParentLEI); err != nil {
		return err
	}
	if create && (in.LEI == nil || *in.LEI == "") {
		return engine.Required("lei", "il codice LEI dell'entità è obbligatorio")
	}
	if in.LEI != nil && *in.LEI == "" {
		return engine.Required("lei", "il codice LEI dell'entità è obbligatorio")
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
	}
	if (create && (in.Name == nil || *in.Name == "")) || (in.Name != nil && *in.Name == "") {
		return engine.Required("name", "il nome dell'entità è obbligatorio")
	}
	return in.validateTexts()
}

// validateTexts normalizza e limita paese, campi di testo e note.
func (in *EntityInput) validateTexts() error {
	if in.Country != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.Country))
		if v != "" && !countryRe.MatchString(v) {
			return engine.InvalidCode("validation.risk.country_code", "country", "paese: codice ISO di due lettere (es. IT)")
		}
		in.Country = &v
	}
	for f, p := range map[string]*string{"name": in.Name, "entity_type": in.EntityType, "competent_authority": in.CompetentAuthority, "parent_name": in.ParentName} {
		if p != nil {
			*p = strings.TrimSpace(*p)
			if len(*p) > 300 {
				return engine.TooLong(f, 300, "testo troppo lungo (massimo 300 caratteri)")
			}
		}
	}
	if in.Notes != nil {
		*in.Notes = strings.TrimSpace(*in.Notes)
		if len(*in.Notes) > 5000 {
			return engine.TooLong("notes", 5000, "testo troppo lungo (massimo 5000 caratteri)")
		}
	}
	return nil
}

// entities legge le entità (tutte, o quella indicata per id o LEI, o chi tiene il registro) con la
// madre risolta e i contratti collegati.
func (s *Service) entities(ctx context.Context, tx pgx.Tx, arg risksql.EntitiesParams) ([]Entity, error) {
	q := risksql.New(tx)
	rows, err := q.Entities(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]Entity, 0, len(rows))
	today := s.Today()
	for _, r := range rows {
		out = append(out, Entity{ID: r.ID, LEI: r.Lei, Name: r.Name, Country: r.Country, EntityType: r.EntityType,
			CompetentAuthority: r.CompetentAuthority, RegisterHolder: r.IsRegisterHolder, ParentLEI: r.ParentLei,
			ParentName: r.ParentName, IncludedOn: core.DateStr(r.IncludedOn), ExcludedOn: core.DateStr(r.ExcludedOn), Notes: r.Notes,
			InScope:   (r.IncludedOn == nil || !r.IncludedOn.After(today)) && (r.ExcludedOn == nil || r.ExcludedOn.After(today)),
			Contracts: []EntityContract{}})
	}
	if len(out) == 0 {
		return out, nil
	}
	if err := fillParentNames(ctx, q, out); err != nil {
		return nil, err
	}
	return out, attachEntityContracts(ctx, q, out)
}

// fillParentNames scrive il nome della madre se è un'entità del registro e non è stato scritto a mano.
func fillParentNames(ctx context.Context, q *risksql.Queries, out []Entity) error {
	names, err := q.EntityNames(ctx)
	if err != nil {
		return err
	}
	byLEI := make(map[string]string, len(names))
	for _, n := range names {
		byLEI[n.Lei] = n.Name
	}
	for i := range out {
		if out[i].ParentName == "" && out[i].ParentLEI != nil {
			out[i].ParentName = byLEI[*out[i].ParentLEI]
		}
	}
	return nil
}

func attachEntityContracts(ctx context.Context, q *risksql.Queries, out []Entity) error {
	idx := make(map[string]int, len(out))
	ids := make([]string, 0, len(out))
	for i := range out {
		idx[out[i].ID] = i
		ids = append(ids, out[i].ID)
	}
	rows, err := q.EntityContracts(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if i, ok := idx[r.EntityID]; ok {
			out[i].Contracts = append(out[i].Contracts, EntityContract{ID: r.ID, Reference: r.Reference, ProviderKey: r.ProviderKey, Provider: r.Provider})
		}
	}
	return nil
}

// Entities elenca le entità del registro (provider.read): prima chi tiene il registro, poi per nome.
func (s *Service) Entities(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Entity, error) {
	if err := core.RequireType(actor, core.ProviderType); err != nil {
		return nil, err
	}
	return s.entities(ctx, tx, risksql.EntitiesParams{})
}

func (s *Service) entity(ctx context.Context, tx pgx.Tx, id string) (*Entity, error) {
	ref := strings.TrimSpace(id)
	list, err := s.entities(ctx, tx, risksql.EntitiesParams{Ref: &ref})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// RegisterHolder restituisce l'entità che tiene il registro (nil se non è indicata).
func (s *Service) RegisterHolder(ctx context.Context, tx pgx.Tx) (*Entity, error) {
	list, err := s.entities(ctx, tx, risksql.EntitiesParams{HolderOnly: true})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// SaveEntity crea (id vuoto) o modifica un'entità (risk.admin). Indicare un'altra entità come
// quella che tiene il registro toglie il segno alla precedente.
func (s *Service) SaveEntity(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in EntityInput) (*Entity, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	if err := in.validate(id == ""); err != nil {
		return nil, err
	}
	inc, err := core.ParseDate("included_on", sqlval.Deref(in.IncludedOn))
	if err != nil {
		return nil, err
	}
	exc, err := core.ParseDate("excluded_on", sqlval.Deref(in.ExcludedOn))
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = db.NewID()
		if err := risksql.New(tx).InsertEntity(ctx, risksql.InsertEntityParams{ID: id, Lei: *in.LEI, Name: *in.Name,
			CreatedBy: core.OptionalTrim(actor.MemberID)}); err != nil {
			if strings.Contains(err.Error(), "ict_entities_lei_uq") {
				return nil, engine.Duplicate("lei", "c'è già un'entità con questo LEI")
			}
			return nil, err
		}
	} else {
		cur, err := s.entity(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		id = cur.ID
	}
	if in.RegisterHolder != nil && *in.RegisterHolder {
		if err := risksql.New(tx).ClearRegisterHolder(ctx, id); err != nil {
			return nil, err
		}
	}
	err = risksql.New(tx).UpdateEntity(ctx, risksql.UpdateEntityParams{ID: id, Lei: sqlval.Deref(in.LEI), Name: sqlval.Deref(in.Name),
		Country: in.Country, EntityType: in.EntityType, CompetentAuthority: in.CompetentAuthority, IsRegisterHolder: in.RegisterHolder,
		ParentLei: in.ParentLEI, ParentName: in.ParentName, SetIncluded: in.IncludedOn != nil, IncludedOn: inc,
		SetExcluded: in.ExcludedOn != nil, ExcludedOn: exc, Notes: in.Notes})
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "ict_entities_dates"):
			return nil, engine.InvalidCode("validation.risk.entity_excluded_before_included", "excluded_on", "l'esclusione è prima dell'inclusione")
		case strings.Contains(err.Error(), "ict_entities_lei_uq"):
			return nil, engine.Duplicate("lei", "c'è già un'entità con questo LEI")
		}
		return nil, err
	}
	self, err := risksql.New(tx).EntityParent(ctx, id)
	if err != nil {
		return nil, err
	}
	lei := self.Lei
	if lei == self.Parent {
		return nil, engine.InvalidCode("validation.risk.entity_parent_self", "parent_lei", "un'entità non può essere madre di sé stessa")
	}
	if err := core.AuditedValue(ctx, tx, actor, "ict_entity.save", "ict_entity", id, core.EntityLEI{LEI: lei}); err != nil {
		return nil, err
	}
	return s.entity(ctx, tx, id)
}

// DeleteEntity cancella un'entità (risk.admin) e i suoi collegamenti ai contratti. Un'entità uscita
// dal perimetro di solito non si cancella: si registra la data di esclusione.
func (s *Service) DeleteEntity(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := core.RequireAdmin(actor); err != nil {
		return err
	}
	gone, err := risksql.New(tx).DeleteEntity(ctx, strings.TrimSpace(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return core.AuditedValue(ctx, tx, actor, "ict_entity.delete", "ict_entity", gone.ID, core.EntityLEI{LEI: gone.Lei})
}

// setContractEntities sostituisce le entità che usano un contratto (per id o per LEI).
func (s *Service) setContractEntities(ctx context.Context, tx pgx.Tx, contractID string, refs []string) error {
	q := risksql.New(tx)
	if err := q.ClearContractEntities(ctx, contractID); err != nil {
		return err
	}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		e, err := s.entity(ctx, tx, ref)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("entities", "", "entità %q inesistente", ref)
		}
		if err != nil {
			return err
		}
		if err := q.AddContractEntity(ctx, risksql.AddContractEntityParams{ContractID: contractID, EntityID: e.ID}); err != nil {
			return err
		}
	}
	return nil
}

// contractEntities legge le entità di un contratto.
func contractEntities(ctx context.Context, tx pgx.Tx, contractID string) ([]EntityRef, error) {
	rows, err := risksql.New(tx).ContractEntities(ctx, contractID)
	out := make([]EntityRef, len(rows))
	for i, r := range rows {
		out[i] = EntityRef{ID: r.ID, LEI: r.Lei, Name: r.Name}
	}
	return out, err
}
